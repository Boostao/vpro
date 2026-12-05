package cloudsync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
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
