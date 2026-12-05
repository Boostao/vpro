package cloudsync

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/sqlutil"
	"github.com/boostao/vpro/app/internal/vprocore"
	"github.com/boostao/vpro/app/resources"
)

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
