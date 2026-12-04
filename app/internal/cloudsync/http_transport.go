package cloudsync

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/resources"
)

const (
	maxGatewayJSONResponseBytes  = 32 << 20  // 32 MiB (supports large 3-way merge previews)
	maxGatewayErrorResponseBytes = 64 << 10  // 64 KiB
	maxGatewayVListsBytes        = 128 << 20 // 128 MiB uncompressed VLists.db
	maxGatewaySubsetSQLiteBytes  = 1 << 30   // 1 GiB safety cap for uncompressed BECMaster subset .db
)

// GatewayHTTPError represents a structured error response returned by /api/cloud/v1/*.
type GatewayHTTPError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *GatewayHTTPError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	return fmt.Sprintf("Cloud sync server returned HTTP %d", e.StatusCode)
}

type gatewayErrorEnvelope struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// HTTPGatewayTransport executes Desktop Cloud BECMaster Sync operations over HTTPS
// against /api/cloud/v1/* authenticated by a VPro Account Bearer JWT.
type HTTPGatewayTransport struct {
	baseURL  string
	provider CloudTokenProvider
	client   *http.Client
}

var defaultGatewayHTTPClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 180 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// NewHTTPGatewayTransport constructs an HTTPS gateway transport for /api/cloud/v1/*.
func NewHTTPGatewayTransport(baseURL string, provider CloudTokenProvider, client *http.Client) *HTTPGatewayTransport {
	if client == nil {
		client = defaultGatewayHTTPClient
	}
	return &HTTPGatewayTransport{
		baseURL:  strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		provider: provider,
		client:   client,
	}
}

func validateGatewayBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return "", errors.New("VPro cloud sync server URL is not configured")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New("invalid VPro cloud sync server URL")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "https":
		return trimmed, nil
	case "http":
		if !isLoopbackPGHost(parsed.Hostname()) {
			return "", errors.New("HTTPS is required for remote VPro cloud sync servers")
		}
		return trimmed, nil
	default:
		return "", fmt.Errorf("unsupported VPro cloud sync URL scheme %q", parsed.Scheme)
	}
}

type gatewayBodyFactory func() (body io.ReadCloser, contentType string, contentLength int64, err error)

func jsonBodyFactory(payload any) (gatewayBodyFactory, error) {
	if payload == nil {
		return nil, nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode cloud sync JSON request: %w", err)
	}
	return func() (io.ReadCloser, string, int64, error) {
		return io.NopCloser(bytes.NewReader(raw)), "application/json; charset=utf-8", int64(len(raw)), nil
	}, nil
}

type multipartFilePart struct {
	FieldName string
	FileName  string
	FilePath  string
}

// stageMultipartFile builds a replayable multipart/form-data payload on disk so large
// gzipped SQLite uploads never buffer entirely in RAM and can cleanly retry on 401.
func stageMultipartFile(meta any, files []multipartFilePart) (factory gatewayBodyFactory, cleanup func(), err error) {
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, nil, fmt.Errorf("encode multipart metadata: %w", err)
	}
	tmp, err := os.CreateTemp("", "vpro-cloud-multipart-*.bin")
	if err != nil {
		return nil, nil, fmt.Errorf("create multipart staging file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanupFn := func() { _ = os.Remove(tmpPath) }
	fail := func(cause error) (gatewayBodyFactory, func(), error) {
		_ = tmp.Close()
		cleanupFn()
		return nil, nil, cause
	}

	mw := multipart.NewWriter(tmp)
	contentType := mw.FormDataContentType()

	if err := mw.WriteField("meta", string(metaBytes)); err != nil {
		return fail(fmt.Errorf("write multipart meta field: %w", err))
	}
	for _, fp := range files {
		if strings.TrimSpace(fp.FilePath) == "" {
			continue
		}
		in, openErr := os.Open(fp.FilePath)
		if openErr != nil {
			return fail(fmt.Errorf("open %s for upload: %w", fp.FieldName, openErr))
		}
		part, partErr := mw.CreateFormFile(fp.FieldName, fp.FileName)
		if partErr != nil {
			_ = in.Close()
			return fail(fmt.Errorf("create multipart part %s: %w", fp.FieldName, partErr))
		}
		_, copyErr := io.Copy(part, in)
		closeErr := in.Close()
		if copyErr != nil {
			return fail(fmt.Errorf("stream %s into upload body: %w", fp.FieldName, copyErr))
		}
		if closeErr != nil {
			return fail(fmt.Errorf("close %s after upload staging: %w", fp.FieldName, closeErr))
		}
	}
	if err := mw.Close(); err != nil {
		return fail(fmt.Errorf("finalize multipart upload body: %w", err))
	}
	stat, err := tmp.Stat()
	if err != nil {
		return fail(err)
	}
	totalLen := stat.Size()
	if err := tmp.Close(); err != nil {
		cleanupFn()
		return nil, nil, err
	}

	return func() (io.ReadCloser, string, int64, error) {
		f, openErr := os.Open(tmpPath)
		if openErr != nil {
			return nil, "", 0, openErr
		}
		return f, contentType, totalLen, nil
	}, cleanupFn, nil
}

func compressFileToTempGzip(srcPath string) (gzPath string, cleanup func(), err error) {
	in, err := os.Open(srcPath)
	if err != nil {
		return "", nil, err
	}
	defer in.Close()

	out, err := os.CreateTemp("", "vpro-cloud-upload-*.db.gz")
	if err != nil {
		return "", nil, err
	}
	outPath := out.Name()
	cleanupFn := func() { _ = os.Remove(outPath) }

	gw, err := gzip.NewWriterLevel(out, gzip.BestSpeed)
	if err != nil {
		_ = out.Close()
		cleanupFn()
		return "", nil, err
	}
	if _, err := io.Copy(gw, in); err != nil {
		_ = gw.Close()
		_ = out.Close()
		cleanupFn()
		return "", nil, err
	}
	if err := gw.Close(); err != nil {
		_ = out.Close()
		cleanupFn()
		return "", nil, err
	}
	if err := out.Close(); err != nil {
		cleanupFn()
		return "", nil, err
	}
	return outPath, cleanupFn, nil
}

func (t *HTTPGatewayTransport) doRequest(
	ctx context.Context,
	method string,
	endpointPath string,
	extraHeaders map[string]string,
	bodyFactory gatewayBodyFactory,
) (*http.Response, string, error) {
	if t == nil || t.provider == nil {
		return nil, "", errors.New("VPro cloud sync transport is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	base, err := validateGatewayBaseURL(t.baseURL)
	if err != nil {
		return nil, "", err
	}
	baseParsed, err := url.Parse(base)
	if err != nil {
		return nil, "", errors.New("invalid VPro cloud sync server URL")
	}
	fullURL := base + endpointPath

	// Shallow copy t.client to enforce same-origin + HTTPS redirect rejection so a 307/308
	// or downgrade redirect can never forward Authorization: Bearer <JWT> off-origin or in plaintext.
	var client http.Client
	if t.client != nil {
		client = *t.client
	} else {
		client = *defaultGatewayHTTPClient
	}
	client.CheckRedirect = func(nextReq *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		if _, err := validateGatewayBaseURL(nextReq.URL.String()); err != nil {
			return err
		}
		if !strings.EqualFold(nextReq.URL.Scheme, baseParsed.Scheme) || !strings.EqualFold(nextReq.URL.Host, baseParsed.Host) {
			return errors.New("refusing cross-origin redirect from VPro cloud sync server")
		}
		return nil
	}

	var lastToken string
	for attempt := 0; attempt < 2; attempt++ {
		token, tokErr := t.provider.AccessToken(ctx, attempt > 0)
		if tokErr != nil {
			return nil, lastToken, errors.New(RedactSecrets(tokErr.Error(), nil, lastToken, token))
		}
		lastToken = token

		var body io.ReadCloser
		var contentType string
		var contentLen int64
		if bodyFactory != nil {
			body, contentType, contentLen, err = bodyFactory()
			if err != nil {
				return nil, lastToken, errors.New(RedactSecrets(err.Error(), nil, lastToken))
			}
		}

		req, reqErr := http.NewRequestWithContext(ctx, method, fullURL, body)
		if reqErr != nil {
			if body != nil {
				_ = body.Close()
			}
			return nil, lastToken, errors.New(RedactSecrets(reqErr.Error(), nil, lastToken))
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if contentLen > 0 {
			req.ContentLength = contentLen
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json, application/gzip")
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}

		resp, doErr := client.Do(req)
		if doErr != nil {
			return nil, lastToken, fmt.Errorf("reach VPro cloud sync server: %s", RedactSecrets(doErr.Error(), nil, lastToken))
		}

		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxGatewayErrorResponseBytes))
			_ = resp.Body.Close()
			continue
		}
		return resp, lastToken, nil
	}

	return nil, lastToken, errors.New("your VPro sign-in session has expired; please sign in again")
}

func decodeGatewayError(resp *http.Response, token string) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxGatewayErrorResponseBytes))
	var env gatewayErrorEnvelope
	if json.Unmarshal(raw, &env) == nil && (strings.TrimSpace(env.Error) != "" || strings.TrimSpace(env.Code) != "") {
		msg := strings.TrimSpace(RedactSecrets(env.Error, nil, token))
		code := strings.TrimSpace(env.Code)
		if msg == "" {
			msg = fmt.Sprintf("Cloud sync server returned HTTP %d (%s)", resp.StatusCode, code)
		}
		return &GatewayHTTPError{
			StatusCode: resp.StatusCode,
			Code:       code,
			Message:    msg,
		}
	}
	fallback := strings.TrimSpace(RedactSecrets(string(raw), nil, token))
	if fallback == "" {
		fallback = fmt.Sprintf("Cloud sync server returned HTTP %d", resp.StatusCode)
	}
	return &GatewayHTTPError{
		StatusCode: resp.StatusCode,
		Message:    fallback,
	}
}

func (t *HTTPGatewayTransport) doJSON(
	ctx context.Context,
	method string,
	endpointPath string,
	reqPayload any,
	respOut any,
) error {
	factory, err := jsonBodyFactory(reqPayload)
	if err != nil {
		return err
	}
	resp, token, err := t.doRequest(ctx, method, endpointPath, nil, factory)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeGatewayError(resp, token)
	}
	if respOut == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGatewayJSONResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read cloud sync response: %s", RedactSecrets(err.Error(), nil, token))
	}
	if int64(len(body)) > maxGatewayJSONResponseBytes {
		return errors.New("cloud sync response exceeded maximum allowed JSON size")
	}
	if err := json.Unmarshal(body, respOut); err != nil {
		return fmt.Errorf("decode cloud sync response: %s", RedactSecrets(err.Error(), nil, token))
	}
	return nil
}

func (t *HTTPGatewayTransport) doMultipartJSON(
	ctx context.Context,
	endpointPath string,
	meta any,
	files []multipartFilePart,
	respOut any,
) error {
	factory, cleanup, err := stageMultipartFile(meta, files)
	if err != nil {
		return err
	}
	defer cleanup()

	resp, token, err := t.doRequest(ctx, http.MethodPost, endpointPath, nil, factory)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeGatewayError(resp, token)
	}
	if respOut == nil {
		return nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGatewayJSONResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read cloud sync upload response: %s", RedactSecrets(err.Error(), nil, token))
	}
	if int64(len(body)) > maxGatewayJSONResponseBytes {
		return errors.New("cloud sync upload response exceeded maximum allowed JSON size")
	}
	if err := json.Unmarshal(body, respOut); err != nil {
		return fmt.Errorf("decode cloud sync upload response: %s", RedactSecrets(err.Error(), nil, token))
	}
	return nil
}

// TestCloudConnection probes GET /api/cloud/v1/status.
func (t *HTTPGatewayTransport) TestCloudConnection(ctx context.Context) (CloudConnectionReport, error) {
	var report CloudConnectionReport
	if err := t.doJSON(ctx, http.MethodGet, "/api/cloud/v1/status", nil, &report); err != nil {
		return CloudConnectionReport{}, err
	}
	if report.ConfigSource == "" {
		report.ConfigSource = TransportModeVProAccount
	}
	return report, nil
}

type gatewayStandardsCurrentResponse struct {
	ReleaseID       string `json:"releaseId"`
	BECVersion      string `json:"becVersion"`
	TaxonomyVersion string `json:"taxonomyVersion"`
	VListsSHA256    string `json:"vlistsSha256"`
	BECDBSHA256     string `json:"becDbSha256,omitempty"`
	VMetaDataSHA256 string `json:"vmetadataSha256,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	VListsGzipBytes int64  `json:"vlistsGzipBytes,omitempty"`
}

// PullCloudStandards fetches current provincial standards metadata and downloads vlists.db.gz when newer.
func (t *HTTPGatewayTransport) PullCloudStandards(ctx context.Context, s *vprocore.ContextService, contextID string) (PullStandardsResult, error) {
	if s == nil {
		return PullStandardsResult{}, errors.New("project context service is unavailable")
	}
	var localVListsPath string
	if _, err := vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		localVListsPath = plots.Projects.SupportPaths["VLists"]
		if localVListsPath == "" && plots.Projects.Sqlite != nil {
			localVListsPath = plots.Projects.Sqlite.Attachments["VLists"]
		}
		return struct{}{}, nil
	}); err != nil {
		return PullStandardsResult{}, err
	}
	if strings.TrimSpace(localVListsPath) == "" {
		return PullStandardsResult{}, errors.New("active context has no attached VLists.db path")
	}

	localSHA, err := streamFileSHA256Hex(localVListsPath)
	if err != nil {
		return PullStandardsResult{}, fmt.Errorf("read local VLists.db: %w", err)
	}

	metaResp, token, err := t.doRequest(ctx, http.MethodGet, "/api/cloud/v1/standards/current", map[string]string{
		"If-None-Match": `"` + localSHA + `"`,
	}, nil)
	if err != nil {
		return PullStandardsResult{}, err
	}
	defer metaResp.Body.Close()

	if metaResp.StatusCode == http.StatusNotModified {
		return PullStandardsResult{
			Updated:         false,
			AlreadyCurrent:  true,
			ReleaseID:       strings.TrimSpace(metaResp.Header.Get("X-VPro-Release-Id")),
			BECVersion:      strings.TrimSpace(metaResp.Header.Get("X-VPro-BEC-Version")),
			TaxonomyVersion: strings.TrimSpace(metaResp.Header.Get("X-VPro-Taxonomy-Version")),
			LocalSHA256:     localSHA,
			CloudSHA256:     localSHA,
		}, nil
	}
	if metaResp.StatusCode < 200 || metaResp.StatusCode >= 300 {
		return PullStandardsResult{}, decodeGatewayError(metaResp, token)
	}

	var meta gatewayStandardsCurrentResponse
	metaBytes, err := io.ReadAll(io.LimitReader(metaResp.Body, maxGatewayJSONResponseBytes))
	if err != nil {
		return PullStandardsResult{}, fmt.Errorf("read standards metadata: %s", RedactSecrets(err.Error(), nil, token))
	}
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return PullStandardsResult{}, fmt.Errorf("decode standards metadata: %s", RedactSecrets(err.Error(), nil, token))
	}

	if strings.EqualFold(localSHA, meta.VListsSHA256) {
		return PullStandardsResult{
			Updated:         false,
			AlreadyCurrent:  true,
			ReleaseID:       meta.ReleaseID,
			BECVersion:      meta.BECVersion,
			TaxonomyVersion: meta.TaxonomyVersion,
			LocalSHA256:     localSHA,
			CloudSHA256:     meta.VListsSHA256,
			PublishedAt:     meta.PublishedAt,
		}, nil
	}

	dlResp, dlToken, err := t.doRequest(ctx, http.MethodGet, "/api/cloud/v1/standards/current/vlists.db.gz", map[string]string{
		"If-None-Match": `"` + localSHA + `"`,
	}, nil)
	if err != nil {
		return PullStandardsResult{}, err
	}
	defer dlResp.Body.Close()

	if dlResp.StatusCode == http.StatusNotModified {
		return PullStandardsResult{
			Updated:         false,
			AlreadyCurrent:  true,
			ReleaseID:       meta.ReleaseID,
			BECVersion:      meta.BECVersion,
			TaxonomyVersion: meta.TaxonomyVersion,
			LocalSHA256:     localSHA,
			CloudSHA256:     meta.VListsSHA256,
			PublishedAt:     meta.PublishedAt,
		}, nil
	}
	if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
		return PullStandardsResult{}, decodeGatewayError(dlResp, dlToken)
	}

	gr, err := gzip.NewReader(dlResp.Body)
	if err != nil {
		return PullStandardsResult{}, fmt.Errorf("decompress cloud VLists snapshot: %w", err)
	}
	defer gr.Close()

	decompressed, err := io.ReadAll(io.LimitReader(gr, maxGatewayVListsBytes+1))
	if err != nil {
		return PullStandardsResult{}, fmt.Errorf("read cloud VLists snapshot: %w", err)
	}
	if int64(len(decompressed)) > maxGatewayVListsBytes {
		return PullStandardsResult{}, errors.New("cloud VLists snapshot exceeded maximum allowed size")
	}

	gotSum := sha256.Sum256(decompressed)
	gotSHA := hex.EncodeToString(gotSum[:])
	expectedSHA := strings.TrimSpace(dlResp.Header.Get("X-VPro-SHA256"))
	if expectedSHA == "" {
		expectedSHA = strings.TrimSpace(meta.VListsSHA256)
	}
	if expectedSHA != "" && !strings.EqualFold(gotSHA, expectedSHA) {
		return PullStandardsResult{}, fmt.Errorf("cloud VLists SHA-256 mismatch (expected %s, got %s)", expectedSHA, gotSHA)
	}

	newState, err := vprocore.ReplaceActiveVListsCatalogue(ctx, s, contextID, decompressed)
	if err != nil {
		return PullStandardsResult{}, err
	}

	releaseID := meta.ReleaseID
	if hdr := strings.TrimSpace(dlResp.Header.Get("X-VPro-Release-Id")); hdr != "" {
		releaseID = hdr
	}
	becVer := meta.BECVersion
	if hdr := strings.TrimSpace(dlResp.Header.Get("X-VPro-BEC-Version")); hdr != "" {
		becVer = hdr
	}
	taxVer := meta.TaxonomyVersion
	if hdr := strings.TrimSpace(dlResp.Header.Get("X-VPro-Taxonomy-Version")); hdr != "" {
		taxVer = hdr
	}

	return PullStandardsResult{
		Updated:         true,
		AlreadyCurrent:  false,
		ReleaseID:       releaseID,
		BECVersion:      becVer,
		TaxonomyVersion: taxVer,
		LocalSHA256:     gotSHA,
		CloudSHA256:     expectedSHA,
		PublishedAt:     meta.PublishedAt,
		State:           &newState,
	}, nil
}

// PublishStandardsToCloud uploads local VLists.db + bec.db + VMetaData.db to POST /api/cloud/v1/standards/releases.
func (t *HTTPGatewayTransport) PublishStandardsToCloud(ctx context.Context, s *vprocore.ContextService, contextID string, req PublishStandardsRequest) (PublishStandardsResult, error) {
	defaultBECVer, defaultTaxVer := readBundledStandardsVersions()
	becVer := strings.TrimSpace(req.BECVersion)
	if becVer == "" {
		becVer = defaultBECVer
	}
	taxVer := strings.TrimSpace(req.TaxonomyVersion)
	if taxVer == "" {
		taxVer = defaultTaxVer
	}

	vlistsExplicit := strings.TrimSpace(req.VListsPath)
	vmetaExplicit := strings.TrimSpace(req.VMetaDataPath)
	if s != nil && contextID != "" {
		_, _ = vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
			if vlistsExplicit == "" {
				vlistsExplicit = plots.Projects.SupportPaths["VLists"]
			}
			if vmetaExplicit == "" {
				vmetaExplicit = plots.Projects.SupportPaths["VMetaData"]
			}
			return struct{}{}, nil
		})
	}

	var bundledVLists, bundledVMeta []byte
	if vlistsExplicit == "" {
		bundledVLists, _ = resources.DatabaseFamilyFS.ReadFile("resources/database-family/VLists.db")
	}
	if vmetaExplicit == "" {
		bundledVMeta, _ = resources.DatabaseFamilyFS.ReadFile("resources/database-family/VMetaData.db")
	}

	vlistsPath, _, _, cleanVLists, err := materializeTempSQLiteIfNeeded(ctx, vlistsExplicit, bundledVLists, "VLists")
	if err != nil {
		return PublishStandardsResult{}, err
	}
	defer cleanVLists()

	becPath, _, _, cleanBEC, err := materializeTempSQLiteIfNeeded(ctx, req.BECDBPath, resources.BECDB, "BEC")
	if err != nil {
		return PublishStandardsResult{}, err
	}
	defer cleanBEC()

	vmetaPath, _, _, cleanVMeta, err := materializeTempSQLiteIfNeeded(ctx, vmetaExplicit, bundledVMeta, "VMetaData")
	if err != nil {
		return PublishStandardsResult{}, err
	}
	defer cleanVMeta()

	vlistsGZ, cleanVListsGZ, err := compressFileToTempGzip(vlistsPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("compress VLists.db for upload: %w", err)
	}
	defer cleanVListsGZ()

	becGZ, cleanBECGZ, err := compressFileToTempGzip(becPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("compress bec.db for upload: %w", err)
	}
	defer cleanBECGZ()

	vmetaGZ, cleanVMetaGZ, err := compressFileToTempGzip(vmetaPath)
	if err != nil {
		return PublishStandardsResult{}, fmt.Errorf("compress VMetaData.db for upload: %w", err)
	}
	defer cleanVMetaGZ()

	meta := map[string]any{
		"releaseId":       strings.TrimSpace(req.ReleaseID),
		"becVersion":      becVer,
		"taxonomyVersion": taxVer,
		"notes":           strings.TrimSpace(req.Notes),
	}
	files := []multipartFilePart{
		{FieldName: "vlists", FileName: "VLists.db.gz", FilePath: vlistsGZ},
		{FieldName: "becdb", FileName: "bec.db.gz", FilePath: becGZ},
		{FieldName: "vmetadata", FileName: "VMetaData.db.gz", FilePath: vmetaGZ},
	}

	var res PublishStandardsResult
	if err := t.doMultipartJSON(ctx, "/api/cloud/v1/standards/releases", meta, files, &res); err != nil {
		return PublishStandardsResult{}, err
	}
	return res, nil
}

// PreviewBECMasterSubset posts SubsetFilter to POST /api/cloud/v1/subset/preview.
func (t *HTTPGatewayTransport) PreviewBECMasterSubset(ctx context.Context, filter SubsetFilter) (SubsetPreview, error) {
	var preview SubsetPreview
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/subset/preview", filter, &preview); err != nil {
		return SubsetPreview{}, err
	}
	if preview.SamplePlots == nil {
		preview.SamplePlots = []string{}
	}
	if preview.ZoneBreakdown == nil {
		preview.ZoneBreakdown = map[string]int{}
	}
	return preview, nil
}

func parseHeaderInt(h http.Header, key string) int {
	v, err := strconv.Atoi(strings.TrimSpace(h.Get(key)))
	if err != nil {
		return 0
	}
	return v
}

func parseHeaderInt64(h http.Header, key string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(h.Get(key)), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func (t *HTTPGatewayTransport) pullSubsetToFile(
	ctx context.Context,
	filter SubsetFilter,
	targetProject string,
	resolvedDest string,
	parentInfo os.FileInfo,
	maskSensitive bool,
	logDownload bool,
) (PullSubsetResult, error) {
	payload := map[string]any{
		"filter":                   filter,
		"targetProject":            targetProject,
		"maskSensitiveCoordinates": maskSensitive,
		"logDownload":              logDownload,
	}
	factory, err := jsonBodyFactory(payload)
	if err != nil {
		return PullSubsetResult{}, err
	}

	resp, token, err := t.doRequest(ctx, http.MethodPost, "/api/cloud/v1/subset/pull", nil, factory)
	if err != nil {
		return PullSubsetResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PullSubsetResult{}, decodeGatewayError(resp, token)
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(resolvedDest), "."+targetProject+"-cloud-pull-*.db.tmp")
	if err != nil {
		return PullSubsetResult{}, fmt.Errorf("create staged subset file: %w", err)
	}
	tmpPath := tmpFile.Name()
	published := false
	defer func() {
		if !published {
			_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)
		}
	}()

	gr, err := gzip.NewReader(resp.Body)
	if err != nil {
		_ = tmpFile.Close()
		return PullSubsetResult{}, fmt.Errorf("open gzip stream for BECMaster subset: %w", err)
	}
	defer gr.Close()

	hasher := sha256.New()
	limited := io.LimitReader(gr, maxGatewaySubsetSQLiteBytes+1)
	written, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), limited)
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return PullSubsetResult{}, fmt.Errorf("stream BECMaster subset database: %s", RedactSecrets(copyErr.Error(), nil, token))
	}
	if closeErr != nil {
		return PullSubsetResult{}, fmt.Errorf("close staged BECMaster subset database: %w", closeErr)
	}
	if written > maxGatewaySubsetSQLiteBytes {
		return PullSubsetResult{}, errors.New("downloaded BECMaster subset exceeded maximum allowed size")
	}

	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	if expectedSHA := strings.TrimSpace(resp.Header.Get("X-VPro-SHA256")); expectedSHA != "" && !strings.EqualFold(gotSHA, expectedSHA) {
		return PullSubsetResult{}, fmt.Errorf("BECMaster subset SHA-256 mismatch (expected %s, got %s)", expectedSHA, gotSHA)
	}

	if err := verifyStagedSubsetCompatibility(ctx, tmpPath, targetProject); err != nil {
		return PullSubsetResult{}, err
	}

	curParent, err := os.Stat(filepath.Dir(resolvedDest))
	if err != nil || !os.SameFile(parentInfo, curParent) {
		return PullSubsetResult{}, errors.New("destination parent directory changed during subset pull")
	}
	if err := sqlutil.LinkOrCreateExclusive(tmpPath, resolvedDest); err != nil {
		return PullSubsetResult{}, err
	}
	published = true
	_ = sqlutil.RemoveSQLiteWithSidecars(tmpPath)

	if err := vprocore.InitializeSQLiteWAL(ctx, resolvedDest); err != nil {
		_ = sqlutil.RemoveSQLiteWithSidecars(resolvedDest)
		return PullSubsetResult{}, err
	}
	finalSHA, err := streamFileSHA256Hex(resolvedDest)
	if err != nil {
		return PullSubsetResult{}, err
	}

	respProject := strings.TrimSpace(resp.Header.Get("X-VPro-Target-Project"))
	if respProject == "" {
		respProject = targetProject
	}

	return PullSubsetResult{
		TargetProject:        respProject,
		DestinationPath:      resolvedDest,
		DestinationSHA:       finalSHA,
		PlotCount:            parseHeaderInt(resp.Header, "X-VPro-Plot-Count"),
		VegCount:             parseHeaderInt(resp.Header, "X-VPro-Veg-Count"),
		HumusCount:           parseHeaderInt(resp.Header, "X-VPro-Humus-Count"),
		MineralCount:         parseHeaderInt(resp.Header, "X-VPro-Mineral-Count"),
		OtherCount:           parseHeaderInt(resp.Header, "X-VPro-Other-Count"),
		MetadataCount:        parseHeaderInt(resp.Header, "X-VPro-Metadata-Count"),
		MaskedSensitivePlots: parseHeaderInt(resp.Header, "X-VPro-Masked-Sensitive-Plots"),
		DownloadLogID:        parseHeaderInt64(resp.Header, "X-VPro-Download-Log-Id"),
	}, nil
}

// PullBECMasterSubset streams a filtered VP08 SQLite .db.gz from POST /api/cloud/v1/subset/pull.
func (t *HTTPGatewayTransport) PullBECMasterSubset(ctx context.Context, s *vprocore.ContextService, contextID string, req PullSubsetRequest) (PullSubsetResult, error) {
	if s == nil {
		return PullSubsetResult{}, errors.New("project context service is unavailable")
	}
	targetProject, err := validateSplinterProjectName(req.TargetProject)
	if err != nil {
		return PullSubsetResult{}, err
	}

	var projectsDir string
	if _, err := vprocore.WithContextPlotRequest(ctx, s, contextID, func(plots *vprocore.PlotService) (struct{}, error) {
		projectsDir = filepath.Join(plots.Projects.Root, "projects")
		return struct{}{}, nil
	}); err != nil {
		return PullSubsetResult{}, err
	}

	destReq := strings.TrimSpace(req.DestinationPath)
	if destReq == "" {
		destReq = filepath.Join(projectsDir, targetProject+".db")
	} else if !strings.EqualFold(filepath.Ext(destReq), ".db") {
		destReq += ".db"
	}
	resolvedDest, parentInfo, err := vprocore.FreshSQLiteDestination(destReq, "Project")
	if err != nil {
		return PullSubsetResult{}, err
	}

	res, err := t.pullSubsetToFile(ctx, req.Filter, targetProject, resolvedDest, parentInfo, req.MaskSensitiveCoordinates, true)
	if err != nil {
		return PullSubsetResult{}, err
	}

	if req.ActivateOnSuccess {
		st, swErr := s.SwitchContext(contextID, vprocore.ContextSelection{
			Project:     targetProject,
			ProjectPath: resolvedDest,
			SU:          "None",
			Hierarchy:   "None",
		})
		if swErr == nil {
			_ = s.Projects.EnsureActiveProjectWAL(ctx)
			res.Activated = true
			res.State = &st
		}
	}

	return res, nil
}

// SubmitProjectToStaging runs local compliance validation, captures a WAL-consistent SQLite snapshot,
// and uploads it via multipart POST /api/cloud/v1/staging/submissions.
func (t *HTTPGatewayTransport) SubmitProjectToStaging(
	ctx context.Context,
	s *vprocore.ContextService,
	contextID string,
	req SubmitStagingRequest,
	validator ComplianceValidatorFunc,
) (SubmitStagingResult, error) {
	if s == nil {
		return SubmitStagingResult{}, errors.New("project context service is unavailable")
	}
	if validator == nil {
		validator = func(ctx context.Context, s *vprocore.ContextService, cid string, _ bool) (ComplianceGateResult, error) {
			return runLayer1ComplianceFallback(ctx, s, cid)
		}
	}
	comp, err := validator(ctx, s, contextID, req.UseActiveSU)
	if err != nil {
		return SubmitStagingResult{}, err
	}

	isCustodian := strings.EqualFold(strings.TrimSpace(t.provider.SessionRole()), RoleModeCustodian)
	if !comp.Passed {
		if !(req.CustodianOverride && isCustodian) {
			return SubmitStagingResult{}, fmt.Errorf(
				"staging upload blocked by pre-flight compliance gate (%d blocking violation(s)); fix errors in Compliance Validator before submitting",
				comp.BlockingCount,
			)
		}
	}

	projName, projPath, projID, actor, _, _, suScopePlots, _, _, userManifest, lumpRows, suRows, err := extractActiveProjectSubmissionArtifacts(ctx, s, contextID, req.UseActiveSU)
	if err != nil {
		return SubmitStagingResult{}, err
	}
	if strings.EqualFold(projName, "Sample") {
		return SubmitStagingResult{}, errors.New("built-in Sample project cannot be submitted to provincial BECMaster staging")
	}
	if subBy := strings.TrimSpace(req.SubmittedBy); subBy != "" {
		actor = subBy
	}

	snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, projPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("snapshot project SQLite database for staging upload: %w", err)
	}
	defer cleanSnap()

	gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
	if err != nil {
		return SubmitStagingResult{}, fmt.Errorf("compress project SQLite snapshot for staging upload: %w", err)
	}
	defer cleanGZ()

	var scopedPlots []string
	if len(suScopePlots) > 0 {
		scopedPlots = make([]string, 0, len(suScopePlots))
		for p := range suScopePlots {
			scopedPlots = append(scopedPlots, p)
		}
	}

	meta := map[string]any{
		"projectName":         projName,
		"projectId":           projID,
		"submittedBy":         actor,
		"submitterNotes":      strings.TrimSpace(req.SubmitterNotes),
		"baseSnapshotTag":     strings.TrimSpace(req.BaseSnapshotTag),
		"custodianOverride":   req.CustodianOverride,
		"useActiveSu":         req.UseActiveSU,
		"scopedPlots":         scopedPlots,
		"compliance":          comp,
		"userSpeciesManifest": userManifest,
		"lumpRows":            lumpRows,
		"suRows":              suRows,
	}
	files := []multipartFilePart{
		{FieldName: "database", FileName: projName + ".db.gz", FilePath: gzPath},
	}

	var res SubmitStagingResult
	if err := t.doMultipartJSON(ctx, "/api/cloud/v1/staging/submissions", meta, files, &res); err != nil {
		return SubmitStagingResult{}, err
	}
	return res, nil
}

// ListStagingSubmissions calls GET /api/cloud/v1/staging/submissions.
func (t *HTTPGatewayTransport) ListStagingSubmissions(ctx context.Context, filter ListSubmissionsFilter) ([]StagingSubmissionSummary, error) {
	q := url.Values{}
	if s := strings.TrimSpace(filter.Status); s != "" {
		q.Set("status", s)
	}
	if by := strings.TrimSpace(filter.SubmittedBy); by != "" {
		q.Set("submittedBy", by)
	}
	if filter.Limit > 0 {
		q.Set("limit", strconv.Itoa(filter.Limit))
	}
	endpoint := "/api/cloud/v1/staging/submissions"
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	var env struct {
		Submissions []StagingSubmissionSummary `json:"submissions"`
	}
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &env); err != nil {
		return nil, err
	}
	if env.Submissions == nil {
		return []StagingSubmissionSummary{}, nil
	}
	return env.Submissions, nil
}

// GetStagingSubmissionDetail calls GET /api/cloud/v1/staging/submissions/{id}.
func (t *HTTPGatewayTransport) GetStagingSubmissionDetail(ctx context.Context, submissionID string) (StagingSubmissionDetail, error) {
	id := strings.TrimSpace(submissionID)
	if id == "" {
		return StagingSubmissionDetail{}, errors.New("submissionId is required")
	}
	var detail StagingSubmissionDetail
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id)
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &detail); err != nil {
		return StagingSubmissionDetail{}, err
	}
	return detail, nil
}

// PreviewStagingToMasterMerge calls POST /api/cloud/v1/staging/submissions/{id}/merge-preview.
func (t *HTTPGatewayTransport) PreviewStagingToMasterMerge(ctx context.Context, req StagingMergePreviewRequest) (StagingMergePreview, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingMergePreview{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/merge-preview"
	meta := map[string]any{
		"submissionId": id,
		"baseProject":  strings.TrimSpace(req.BaseProject),
	}

	var preview StagingMergePreview
	if basePath := strings.TrimSpace(req.BaseDBPath); basePath != "" {
		snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, basePath)
		if err != nil {
			return StagingMergePreview{}, fmt.Errorf("snapshot base SQLite database for merge preview: %w", err)
		}
		defer cleanSnap()
		gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
		if err != nil {
			return StagingMergePreview{}, fmt.Errorf("compress base SQLite database for merge preview: %w", err)
		}
		defer cleanGZ()
		if err := t.doMultipartJSON(ctx, endpoint, meta, []multipartFilePart{
			{FieldName: "baseDatabase", FileName: "base.db.gz", FilePath: gzPath},
		}, &preview); err != nil {
			return StagingMergePreview{}, err
		}
		return preview, nil
	}

	if err := t.doJSON(ctx, http.MethodPost, endpoint, meta, &preview); err != nil {
		return StagingMergePreview{}, err
	}
	return preview, nil
}

// ExecuteStagingToMasterMerge calls POST /api/cloud/v1/staging/submissions/{id}/merge.
func (t *HTTPGatewayTransport) ExecuteStagingToMasterMerge(ctx context.Context, req StagingMergeExecuteRequest) (StagingMergeResult, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingMergeResult{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/merge"

	wireReq := req
	wireReq.SubmissionID = id
	wireReq.BaseDBPath = ""

	var res StagingMergeResult
	if basePath := strings.TrimSpace(req.BaseDBPath); basePath != "" {
		snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, basePath)
		if err != nil {
			return StagingMergeResult{}, fmt.Errorf("snapshot base SQLite database for merge: %w", err)
		}
		defer cleanSnap()
		gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
		if err != nil {
			return StagingMergeResult{}, fmt.Errorf("compress base SQLite database for merge: %w", err)
		}
		defer cleanGZ()
		if err := t.doMultipartJSON(ctx, endpoint, wireReq, []multipartFilePart{
			{FieldName: "baseDatabase", FileName: "base.db.gz", FilePath: gzPath},
		}, &res); err != nil {
			return StagingMergeResult{}, err
		}
		return res, nil
	}

	if err := t.doJSON(ctx, http.MethodPost, endpoint, wireReq, &res); err != nil {
		return StagingMergeResult{}, err
	}
	return res, nil
}

// RejectStagingSubmission calls POST /api/cloud/v1/staging/submissions/{id}/reject.
func (t *HTTPGatewayTransport) RejectStagingSubmission(ctx context.Context, req RejectSubmissionRequest) (StagingSubmissionSummary, error) {
	id := strings.TrimSpace(req.SubmissionID)
	if id == "" {
		return StagingSubmissionSummary{}, errors.New("submissionId is required")
	}
	endpoint := "/api/cloud/v1/staging/submissions/" + url.PathEscape(id) + "/reject"
	body := map[string]any{
		"reviewerNotes": strings.TrimSpace(req.ReviewerNotes),
		"actor":         strings.TrimSpace(req.Actor),
	}
	var summary StagingSubmissionSummary
	if err := t.doJSON(ctx, http.MethodPost, endpoint, body, &summary); err != nil {
		return StagingSubmissionSummary{}, err
	}
	return summary, nil
}

// ListBECMasterSnapshots calls GET /api/cloud/v1/snapshots.
func (t *HTTPGatewayTransport) ListBECMasterSnapshots(ctx context.Context) ([]SnapshotRecord, error) {
	var env struct {
		Snapshots []SnapshotRecord `json:"snapshots"`
	}
	if err := t.doJSON(ctx, http.MethodGet, "/api/cloud/v1/snapshots", nil, &env); err != nil {
		return nil, err
	}
	if env.Snapshots == nil {
		return []SnapshotRecord{}, nil
	}
	return env.Snapshots, nil
}

// CreateBECMasterSnapshot records a snapshot via POST /api/cloud/v1/snapshots and optionally
// downloads a local .sqlite / .rds / .gpkg export bundle via POST /api/cloud/v1/subset/pull.
func (t *HTTPGatewayTransport) CreateBECMasterSnapshot(
	ctx context.Context,
	s *vprocore.ContextService,
	contextID string,
	req CreateSnapshotRequest,
	bundleExporter SnapshotBundleExporterFunc,
) (SnapshotRecord, error) {
	tag, err := validateSnapshotTag(req.SnapshotTag)
	if err != nil {
		return SnapshotRecord{}, err
	}
	format := strings.ToLower(strings.TrimSpace(req.ExportFormat))
	if format != "" && format != "sqlite" && format != "rds" && format != "gpkg" {
		return SnapshotRecord{}, fmt.Errorf("unsupported snapshot exportFormat %q (expected sqlite, rds, or gpkg)", format)
	}
	destPath := strings.TrimSpace(req.DestinationPath)
	var (
		resolvedStage string
		parentInfo    os.FileInfo
		cleanupTemp   func()
	)
	if format != "" {
		if s == nil || contextID == "" {
			return SnapshotRecord{}, errors.New("active context is required when exporting a local snapshot file")
		}
		if destPath == "" {
			return SnapshotRecord{}, errors.New("destinationPath is required when exportFormat is specified")
		}
		if format != "sqlite" && bundleExporter == nil {
			return SnapshotRecord{}, fmt.Errorf("snapshot exporter for format %q is not wired", format)
		}
		stageSQLitePath := destPath
		if format == "sqlite" && !strings.EqualFold(filepath.Ext(stageSQLitePath), ".db") {
			stageSQLitePath += ".db"
		}
		if format != "sqlite" {
			tmpDir, tErr := os.MkdirTemp("", "vpro-snap-bundle-*")
			if tErr != nil {
				return SnapshotRecord{}, tErr
			}
			cleanupTemp = func() { _ = os.RemoveAll(tmpDir) }
			stageSQLitePath = filepath.Join(tmpDir, "SnapStage.db")
		}
		resolvedStage, parentInfo, err = vprocore.FreshSQLiteDestination(stageSQLitePath, "Snapshot")
		if err != nil {
			if cleanupTemp != nil {
				cleanupTemp()
			}
			return SnapshotRecord{}, err
		}
	}
	if cleanupTemp != nil {
		defer cleanupTemp()
	}

	payload := map[string]any{
		"snapshotTag":                 tag,
		"notes":                       strings.TrimSpace(req.Notes),
		"zoneFilter":                  strings.TrimSpace(req.ZoneFilter),
		"includeSensitiveCoordinates": req.IncludeSensitiveCoordinates,
	}
	var rec SnapshotRecord
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/snapshots", payload, &rec); err != nil {
		return SnapshotRecord{}, err
	}

	if format == "" {
		return rec, nil
	}

	filter := SubsetFilter{AllowFullCheckout: true}
	if z := strings.TrimSpace(req.ZoneFilter); z != "" {
		filter = SubsetFilter{Zones: []string{z}}
	}

	subRes, err := t.pullSubsetToFile(ctx, filter, "SnapExport", resolvedStage, parentInfo, !req.IncludeSensitiveCoordinates, false)
	if err != nil {
		return SnapshotRecord{}, err
	}
	rec.MaskedSensitivePlots = subRes.MaskedSensitivePlots

	if format == "sqlite" {
		rec.ExportedPath = subRes.DestinationPath
		if rec.ManifestSHA256 == "" {
			rec.ManifestSHA256 = subRes.DestinationSHA
		}
		return rec, nil
	}
	expPath, expSHA, err := bundleExporter(ctx, subRes.DestinationPath, "SnapExport", format, destPath)
	if err != nil {
		return SnapshotRecord{}, err
	}
	rec.ExportedPath = expPath
	if rec.ManifestSHA256 == "" {
		rec.ManifestSHA256 = expSHA
	}
	return rec, nil
}

// ListBECMasterDownloadLog calls GET /api/cloud/v1/admin/download-log?limit=N.
func (t *HTTPGatewayTransport) ListBECMasterDownloadLog(ctx context.Context, limit int) ([]DownloadLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var env struct {
		Entries []DownloadLogEntry `json:"entries"`
	}
	endpoint := fmt.Sprintf("/api/cloud/v1/admin/download-log?limit=%d", limit)
	if err := t.doJSON(ctx, http.MethodGet, endpoint, nil, &env); err != nil {
		return nil, err
	}
	if env.Entries == nil {
		return []DownloadLogEntry{}, nil
	}
	return env.Entries, nil
}

// VerifyBECMasterAuditChain calls POST /api/cloud/v1/audit/verify.
func (t *HTTPGatewayTransport) VerifyBECMasterAuditChain(ctx context.Context, limit int) (AuditChainVerification, error) {
	if limit < 0 {
		limit = 0
	}
	var res AuditChainVerification
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/audit/verify", map[string]int{"limit": limit}, &res); err != nil {
		return AuditChainVerification{}, err
	}
	return res, nil
}

// BootstrapSchemas calls POST /api/cloud/v1/admin/bootstrap.
func (t *HTTPGatewayTransport) BootstrapSchemas(ctx context.Context) (SchemaBootstrapResult, error) {
	var res SchemaBootstrapResult
	if err := t.doJSON(ctx, http.MethodPost, "/api/cloud/v1/admin/bootstrap", map[string]any{}, &res); err != nil {
		return SchemaBootstrapResult{}, err
	}
	return res, nil
}

// SeedBECMasterBaseline snapshots and uploads a local VP08 project to POST /api/cloud/v1/admin/seed-baseline.
func (t *HTTPGatewayTransport) SeedBECMasterBaseline(ctx context.Context, req SeedBaselineRequest) (SeedBaselineResult, error) {
	resolvedPath, project, err := resolveProjectInSQLiteFile(ctx, req.SourceDBPath, req.SourceProject)
	if err != nil {
		return SeedBaselineResult{}, err
	}
	snapPath, cleanSnap, err := createConsistentSQLiteSnapshot(ctx, resolvedPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("snapshot source SQLite database for baseline seed: %w", err)
	}
	defer cleanSnap()

	gzPath, cleanGZ, err := compressFileToTempGzip(snapPath)
	if err != nil {
		return SeedBaselineResult{}, fmt.Errorf("compress source SQLite database for baseline seed: %w", err)
	}
	defer cleanGZ()

	meta := map[string]any{
		"sourceProject":   project,
		"snapshotTag":     strings.TrimSpace(req.SnapshotTag),
		"replaceExisting": req.ReplaceExisting,
		"skipAudit":       req.SkipAudit,
		"notes":           strings.TrimSpace(req.Notes),
	}
	files := []multipartFilePart{
		{FieldName: "database", FileName: project + ".db.gz", FilePath: gzPath},
	}

	var res SeedBaselineResult
	if err := t.doMultipartJSON(ctx, "/api/cloud/v1/admin/seed-baseline", meta, files, &res); err != nil {
		return SeedBaselineResult{}, err
	}
	return res, nil
}
