package spatial

import (
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	bcGovMapsHostBase           = "https://maps.gov.bc.ca"
	bcGovOpenMapsHostBase       = "https://openmaps.gov.bc.ca"
	bcGovProxyTimeout           = 15 * time.Second
	bcGovProxyMaxBodyBytes      = 8 * 1024 * 1024 // 8 MiB per tile/WMS image
	bcGovProxyUserAgent         = "VPro/2.0 (BC Ministry of Forests BEC Desktop)"
	bcGovWebMercatorOriginShift = 20037508.342789244
	bcGovWebMercatorMax         = 20037509.0
	bcGovProxyCacheMaxEntries   = 2048
	bcGovProxyCacheMaxBytes     = 128 * 1024 * 1024 // 128 MiB bounded in-memory tile LRU ceiling
	bcGovProxyCacheTTL          = 4 * time.Hour
	bcGovProxyMaxRetries        = 2
	bcGovProxyRetryBaseDelay    = 120 * time.Millisecond
	bcGovProxyRetryMaxDelay     = 1 * time.Second
)

const (
	BCGovWMSLayerParks         = "pub:WHSE_TANTALIS.TA_PARK_ECORES_PA_SVW"
	BCGovWMSLayerRoads         = "pub:WHSE_BASEMAPPING.DRA_DGTL_ROAD_ATLAS_MPAR_SP"
	BCGovWMSLayerPaintedRelief = "hillshade_bc_bc_xc50m_bcalb_painted_relief"
	BCGovWMSLayerOrtho10m      = "bc_bc_bc_xc10m_bcalb_20070115"
	BCGovWMSLayerHillshadeBW   = "hillshade_bc_bcalb_hillshade_bw_315"
)

var bcGovAllowedOWSLayers = map[string]struct{}{
	BCGovWMSLayerParks: {},
	BCGovWMSLayerRoads: {},
}

var bcGovAllowedImageXLayers = map[string]struct{}{
	BCGovWMSLayerPaintedRelief: {},
	BCGovWMSLayerOrtho10m:      {},
	BCGovWMSLayerHillshadeBW:   {},
}

var bcGovAllowedImageMIME = map[string]string{
	"image/png":  "image/png",
	"image/jpeg": "image/jpeg",
	"image/jpg":  "image/jpeg",
	"image/webp": "image/webp",
}

type bcGovProxyConfig struct {
	mapsBaseURL     string
	openMapsBaseURL string
	client          *http.Client
	maxBodyBytes    int64
	cache           *bcGovProxyCache
	maxRetries      int
	retryBaseDelay  time.Duration
}

type bcGovProxyTileEntry struct {
	key         string
	contentType string
	etag        string
	body        []byte
	expiresAt   time.Time
	size        int64
}

type bcGovProxyFetchOutcome struct {
	statusCode  int
	errMsg      string
	contentType string
	etag        string
	body        []byte
}

func computeBCProxyETag(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	sum := sha256.Sum256(body)
	return `"bc-` + hex.EncodeToString(sum[:8]) + `"`
}

type bcGovProxyInflightCall struct {
	done        chan struct{}
	waiters     int
	cancelFetch context.CancelFunc
	outcome     bcGovProxyFetchOutcome
}

// bcGovProxyCache is a bounded thread-safe in-memory LRU tile cache with TTL expiry
// and waiter-counted singleflight deduplication keyed by normalized upstream URL.
type bcGovProxyCache struct {
	maxEntries int
	maxBytes   int64
	ttl        time.Duration
	nowFn      func() time.Time

	mu       sync.Mutex
	curBytes int64
	ll       *list.List
	items    map[string]*list.Element
	hits     atomic.Uint64
	misses   atomic.Uint64

	inflightMu sync.Mutex
	inflight   map[string]*bcGovProxyInflightCall
}

func newBCGovProxyCache(maxEntries int, maxBytes int64, ttl time.Duration) *bcGovProxyCache {
	if maxEntries <= 0 {
		maxEntries = bcGovProxyCacheMaxEntries
	}
	if maxBytes <= 0 {
		maxBytes = bcGovProxyCacheMaxBytes
	}
	if ttl <= 0 {
		ttl = bcGovProxyCacheTTL
	}
	return &bcGovProxyCache{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		ttl:        ttl,
		nowFn:      time.Now,
		ll:         list.New(),
		items:      make(map[string]*list.Element),
		inflight:   make(map[string]*bcGovProxyInflightCall),
	}
}

func (c *bcGovProxyCache) now() time.Time {
	if c != nil && c.nowFn != nil {
		return c.nowFn().UTC()
	}
	return time.Now().UTC()
}

func (c *bcGovProxyCache) removeElemLocked(elem *list.Element) {
	entry := elem.Value.(*bcGovProxyTileEntry)
	c.ll.Remove(elem)
	delete(c.items, entry.key)
	c.curBytes -= entry.size
	if c.curBytes < 0 {
		c.curBytes = 0
	}
}

func (c *bcGovProxyCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.curBytes = 0
	c.ll.Init()
	clear(c.items)
	c.mu.Unlock()
}

func (c *bcGovProxyCache) stats() (entries int, bytes int64, hits, misses uint64) {
	if c == nil {
		return 0, 0, 0, 0
	}
	c.mu.Lock()
	entries = len(c.items)
	bytes = c.curBytes
	c.mu.Unlock()
	return entries, bytes, c.hits.Load(), c.misses.Load()
}

func (c *bcGovProxyCache) getView(key string) (contentType, etag string, body []byte, ok bool) {
	if c == nil || c.maxEntries <= 0 || c.maxBytes <= 0 || c.ttl <= 0 {
		return "", "", nil, false
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()

	elem, exists := c.items[key]
	if !exists {
		c.misses.Add(1)
		return "", "", nil, false
	}
	entry := elem.Value.(*bcGovProxyTileEntry)
	if !now.Before(entry.expiresAt) {
		c.removeElemLocked(elem)
		c.misses.Add(1)
		return "", "", nil, false
	}
	c.ll.MoveToFront(elem)
	c.hits.Add(1)
	return entry.contentType, entry.etag, entry.body, true
}

func (c *bcGovProxyCache) get(key string) (contentType string, body []byte, ok bool) {
	ct, _, view, hit := c.getView(key)
	if !hit {
		return "", nil, false
	}
	cp := make([]byte, len(view))
	copy(cp, view)
	return ct, cp, true
}

func (c *bcGovProxyCache) putWithETag(key, contentType, etag string, body []byte) {
	if c == nil || c.maxEntries <= 0 || c.maxBytes <= 0 || c.ttl <= 0 || len(body) == 0 {
		return
	}
	size := int64(len(body))
	if size > c.maxBytes {
		c.mu.Lock()
		if elem, exists := c.items[key]; exists {
			c.removeElemLocked(elem)
		}
		c.mu.Unlock()
		return
	}
	stored := make([]byte, len(body))
	copy(stored, body)
	if etag == "" {
		etag = computeBCProxyETag(stored)
	}
	expiresAt := c.now().Add(c.ttl)

	c.mu.Lock()
	defer c.mu.Unlock()

	if elem, exists := c.items[key]; exists {
		entry := elem.Value.(*bcGovProxyTileEntry)
		c.curBytes += size - entry.size
		entry.contentType = contentType
		entry.etag = etag
		entry.body = stored
		entry.expiresAt = expiresAt
		entry.size = size
		c.ll.MoveToFront(elem)
	} else {
		entry := &bcGovProxyTileEntry{
			key:         key,
			contentType: contentType,
			etag:        etag,
			body:        stored,
			expiresAt:   expiresAt,
			size:        size,
		}
		elem := c.ll.PushFront(entry)
		c.items[key] = elem
		c.curBytes += size
	}

	for len(c.items) > c.maxEntries || c.curBytes > c.maxBytes {
		back := c.ll.Back()
		if back == nil {
			break
		}
		c.removeElemLocked(back)
	}
}

func (c *bcGovProxyCache) put(key, contentType string, body []byte) {
	c.putWithETag(key, contentType, "", body)
}

func (c *bcGovProxyCache) doSingleflight(
	ctx context.Context,
	key string,
	fetchFn func(fetchCtx context.Context) bcGovProxyFetchOutcome,
) (bcGovProxyFetchOutcome, error) {
	c.inflightMu.Lock()
	call, exists := c.inflight[key]
	if exists {
		call.waiters++
		c.inflightMu.Unlock()
	} else {
		fetchCtx, cancelFetch := context.WithTimeout(context.Background(), bcGovProxyTimeout)
		call = &bcGovProxyInflightCall{
			done:        make(chan struct{}),
			waiters:     1,
			cancelFetch: cancelFetch,
		}
		c.inflight[key] = call
		c.inflightMu.Unlock()

		go func() {
			defer cancelFetch()
			outcome := fetchFn(fetchCtx)
			if outcome.statusCode == http.StatusOK && fetchCtx.Err() == nil {
				if outcome.etag == "" && len(outcome.body) > 0 {
					outcome.etag = computeBCProxyETag(outcome.body)
				}
				c.putWithETag(key, outcome.contentType, outcome.etag, outcome.body)
			}
			c.inflightMu.Lock()
			call.outcome = outcome
			if c.inflight[key] == call {
				delete(c.inflight, key)
			}
			close(call.done)
			c.inflightMu.Unlock()
		}()
	}

	select {
	case <-call.done:
		return call.outcome, nil
	case <-ctx.Done():
		c.inflightMu.Lock()
		call.waiters--
		shouldCancel := call.waiters <= 0
		cancelFn := call.cancelFetch
		if shouldCancel && c.inflight[key] == call {
			delete(c.inflight, key)
		}
		c.inflightMu.Unlock()
		if shouldCancel && cancelFn != nil {
			cancelFn()
		}
		return bcGovProxyFetchOutcome{}, ctx.Err()
	}
}

var defaultBCGovProxyCache = newBCGovProxyCache(bcGovProxyCacheMaxEntries, bcGovProxyCacheMaxBytes, bcGovProxyCacheTTL)

func newSpatialResilientTransport(responseHeaderTimeout time.Duration) *http.Transport {
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		MaxConnsPerHost:       24,
		IdleConnTimeout:       60 * time.Second,
		ForceAttemptHTTP2:     true,
	}
}

func isRetryableTileHTTPStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isRetryableTileTransportError(ctx context.Context, err error) bool {
	if err == nil || (ctx != nil && ctx.Err() != nil) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, http.ErrUseLastResponse) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "redirect blocked") || strings.Contains(msg, "exceeded maximum redirect") {
		return false
	}
	return true
}

func tileRetryDelay(base time.Duration, attempt int) time.Duration {
	if base <= 0 {
		base = bcGovProxyRetryBaseDelay
	}
	shift := attempt
	if shift < 0 {
		shift = 0
	}
	if shift > 4 {
		shift = 4
	}
	delay := base << uint(shift)
	if delay > bcGovProxyRetryMaxDelay {
		delay = bcGovProxyRetryMaxDelay
	}
	return delay
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	if ctx == nil {
		<-timer.C
		return nil
	}
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// retryingTileRoundTripper wraps an http.RoundTripper with bounded exponential backoff
// on transient transport failures and retryable 429/502/503/504 upstream responses for
// idempotent bodyless GET/HEAD tile requests.
type retryingTileRoundTripper struct {
	base       http.RoundTripper
	maxRetries int
	baseDelay  time.Duration
}

func (rt *retryingTileRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	if req == nil || (req.Method != http.MethodGet && req.Method != http.MethodHead) || req.Body != nil || rt.maxRetries <= 0 {
		return base.RoundTrip(req)
	}
	ctx := req.Context()
	for attempt := 0; ; attempt++ {
		cloned := req.Clone(ctx)
		resp, err := base.RoundTrip(cloned)
		if err != nil {
			if attempt < rt.maxRetries && isRetryableTileTransportError(ctx, err) {
				if sleepErr := sleepWithContext(ctx, tileRetryDelay(rt.baseDelay, attempt)); sleepErr != nil {
					return nil, sleepErr
				}
				continue
			}
			return nil, err
		}
		if attempt < rt.maxRetries && isRetryableTileHTTPStatus(resp.StatusCode) {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if sleepErr := sleepWithContext(ctx, tileRetryDelay(rt.baseDelay, attempt)); sleepErr != nil {
				return nil, sleepErr
			}
			continue
		}
		return resp, nil
	}
}

func (rt *retryingTileRoundTripper) CloseIdleConnections() {
	if rt == nil || rt.base == nil {
		return
	}
	if closer, ok := rt.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

var defaultBCGovHTTPClient = &http.Client{
	Timeout:   bcGovProxyTimeout,
	Transport: newSpatialResilientTransport(12 * time.Second),
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func defaultBCGovProxyConfig() bcGovProxyConfig {
	return bcGovProxyConfig{
		mapsBaseURL:     bcGovMapsHostBase,
		openMapsBaseURL: bcGovOpenMapsHostBase,
		client:          defaultBCGovHTTPClient,
		maxBodyBytes:    bcGovProxyMaxBodyBytes,
		cache:           defaultBCGovProxyCache,
		maxRetries:      bcGovProxyMaxRetries,
		retryBaseDelay:  bcGovProxyRetryBaseDelay,
	}
}

func parseStrictTileInt(raw string) (int, bool) {
	if raw == "" || len(raw) > 10 {
		return 0, false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val < 0 {
		return 0, false
	}
	return val, true
}

func parseXYZTilePath(rest string, maxZoom int) (z, y, x int, ok bool) {
	parts := strings.Split(rest, "/")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	z, ok = parseStrictTileInt(parts[0])
	if !ok || z > maxZoom {
		return 0, 0, 0, false
	}
	y, ok = parseStrictTileInt(parts[1])
	if !ok {
		return 0, 0, 0, false
	}
	x, ok = parseStrictTileInt(parts[2])
	if !ok {
		return 0, 0, 0, false
	}
	limit := 1 << z
	if y >= limit || x >= limit {
		return 0, 0, 0, false
	}
	return z, y, x, true
}

func parseStrictWMSBBox(raw string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(raw), ",")
	if len(parts) != 4 {
		return "", false
	}
	var vals [4]float64
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		if v < -bcGovWebMercatorMax || v > bcGovWebMercatorMax {
			return "", false
		}
		vals[i] = v
	}
	if vals[0] >= vals[2] || vals[1] >= vals[3] {
		return "", false
	}
	return fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", vals[0], vals[1], vals[2], vals[3]), true
}

func parseWMSDimension(raw string, fallback int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, true
	}
	v, ok := parseStrictTileInt(trimmed)
	if !ok || v < 64 || v > 1024 {
		return 0, false
	}
	return v, true
}

// xyzTileToEPSG3857BBox converts slippy-map XYZ tile coordinates (z, x=col, y=row)
// into a WMS EPSG:3857 bounding box formatted as "minX,minY,maxX,maxY".
func xyzTileToEPSG3857BBox(z, x, y int) string {
	n := float64(uint64(1) << uint(z))
	tileSpan := (2.0 * bcGovWebMercatorOriginShift) / n
	minX := -bcGovWebMercatorOriginShift + float64(x)*tileSpan
	maxX := -bcGovWebMercatorOriginShift + float64(x+1)*tileSpan
	maxY := bcGovWebMercatorOriginShift - float64(y)*tileSpan
	minY := bcGovWebMercatorOriginShift - float64(y+1)*tileSpan
	return fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", minX, minY, maxX, maxY)
}

func buildBCGovWMSGetMapURL(endpoint, layer, bbox string, width, height int) string {
	params := url.Values{}
	params.Set("service", "WMS")
	params.Set("version", "1.3.0")
	params.Set("request", "GetMap")
	params.Set("layers", layer)
	params.Set("styles", "")
	params.Set("crs", "EPSG:3857")
	params.Set("bbox", bbox)
	params.Set("width", strconv.Itoa(width))
	params.Set("height", strconv.Itoa(height))
	params.Set("format", "image/png")
	params.Set("transparent", "true")
	return endpoint + "?" + params.Encode()
}

func resolveBCGovProxyUpstreamURL(r *http.Request, cfg bcGovProxyConfig) (upstreamURL string, statusCode int, errMsg string) {
	rel := strings.TrimPrefix(r.URL.Path, "/maps/bc-proxy/")
	if rel == r.URL.Path || rel == "" {
		return "", http.StatusNotFound, "unknown BC Gov map proxy route"
	}

	mapsBase := strings.TrimRight(cfg.mapsBaseURL, "/")
	openMapsBase := strings.TrimRight(cfg.openMapsBaseURL, "/")

	switch {
	case strings.HasPrefix(rel, "basemap/"):
		z, y, x, ok := parseXYZTilePath(strings.TrimPrefix(rel, "basemap/"), 17)
		if !ok {
			return "", http.StatusBadRequest, "invalid BC Gov basemap tile coordinates"
		}
		return fmt.Sprintf("%s/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/%d/%d/%d", mapsBase, z, y, x), 0, ""

	case strings.HasPrefix(rel, "roads/"):
		// Frontend requests /maps/bc-proxy/roads/{z}/{y}/{x} (row=y, col=x).
		// Translate into a transparent PNG WMS GetMap request against BC OpenMaps DRA roads
		// so road vectors overlay Satellite Hybrid & BGC without an opaque JPEG basemap.
		z, y, x, ok := parseXYZTilePath(strings.TrimPrefix(rel, "roads/"), 23)
		if !ok {
			return "", http.StatusBadRequest, "invalid BC Gov roads tile coordinates"
		}
		bbox := xyzTileToEPSG3857BBox(z, x, y)
		return buildBCGovWMSGetMapURL(openMapsBase+"/geo/pub/ows", BCGovWMSLayerRoads, bbox, 256, 256), 0, ""

	case rel == "wms/ows" || rel == "wms/imagex":
		q := r.URL.Query()
		layer := strings.TrimSpace(q.Get("layers"))
		if rel == "wms/ows" {
			if _, ok := bcGovAllowedOWSLayers[layer]; !ok {
				return "", http.StatusBadRequest, "disallowed BC OpenMaps OWS layer"
			}
		} else {
			if _, ok := bcGovAllowedImageXLayers[layer]; !ok {
				return "", http.StatusBadRequest, "disallowed BC OpenMaps ImageX layer"
			}
		}
		bbox, ok := parseStrictWMSBBox(q.Get("bbox"))
		if !ok {
			return "", http.StatusBadRequest, "invalid WMS EPSG:3857 bbox"
		}
		width, ok := parseWMSDimension(q.Get("width"), 256)
		if !ok {
			return "", http.StatusBadRequest, "invalid WMS tile width"
		}
		height, ok := parseWMSDimension(q.Get("height"), 256)
		if !ok {
			return "", http.StatusBadRequest, "invalid WMS tile height"
		}
		if rel == "wms/ows" {
			return buildBCGovWMSGetMapURL(openMapsBase+"/geo/pub/ows", layer, bbox, width, height), 0, ""
		}
		return buildBCGovWMSGetMapURL(openMapsBase+"/imagex/ecw_wms.dll", layer, bbox, width, height), 0, ""

	default:
		return "", http.StatusNotFound, "unknown BC Gov map proxy route"
	}
}

func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func fetchBCGovUpstreamTile(ctx context.Context, client *http.Client, upstreamURL string, maxBytes int64) bcGovProxyFetchOutcome {
	return fetchBCGovUpstreamTileWithRetry(ctx, client, upstreamURL, maxBytes, bcGovProxyMaxRetries, bcGovProxyRetryBaseDelay)
}

func fetchBCGovUpstreamTileWithRetry(
	ctx context.Context,
	client *http.Client,
	upstreamURL string,
	maxBytes int64,
	maxRetries int,
	retryBaseDelay time.Duration,
) bcGovProxyFetchOutcome {
	if maxRetries < 0 {
		maxRetries = 0
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstreamURL, nil)
		if err != nil {
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusInternalServerError,
				errMsg:     "failed to construct upstream request",
			}
		}
		req.Header.Set("User-Agent", bcGovProxyUserAgent)
		req.Header.Set("Accept", "image/png,image/jpeg,image/webp,*/*;q=0.1")

		resp, err := client.Do(req)
		if err != nil {
			if attempt < maxRetries && isRetryableTileTransportError(ctx, err) {
				if sleepErr := sleepWithContext(ctx, tileRetryDelay(retryBaseDelay, attempt)); sleepErr != nil {
					if isTimeoutError(sleepErr) {
						return bcGovProxyFetchOutcome{
							statusCode: http.StatusGatewayTimeout,
							errMsg:     "upstream BC Gov map service timed out",
						}
					}
					return bcGovProxyFetchOutcome{
						statusCode: http.StatusBadGateway,
						errMsg:     "upstream BC Gov map service unreachable",
					}
				}
				continue
			}
			if isTimeoutError(err) {
				return bcGovProxyFetchOutcome{
					statusCode: http.StatusGatewayTimeout,
					errMsg:     "upstream BC Gov map service timed out",
				}
			}
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     "upstream BC Gov map service unreachable",
			}
		}

		if resp.StatusCode == http.StatusNotFound {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return bcGovProxyFetchOutcome{statusCode: http.StatusNotFound}
		}
		if attempt < maxRetries && isRetryableTileHTTPStatus(resp.StatusCode) {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			if sleepErr := sleepWithContext(ctx, tileRetryDelay(retryBaseDelay, attempt)); sleepErr != nil {
				if isTimeoutError(sleepErr) {
					return bcGovProxyFetchOutcome{
						statusCode: http.StatusGatewayTimeout,
						errMsg:     "upstream BC Gov map service timed out",
					}
				}
				return bcGovProxyFetchOutcome{
					statusCode: http.StatusBadGateway,
					errMsg:     "upstream BC Gov map service unreachable",
				}
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     fmt.Sprintf("upstream BC Gov map service returned HTTP %d", resp.StatusCode),
			}
		}

		mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
		if err != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     "upstream returned invalid content type",
			}
		}
		safeMIME, allowed := bcGovAllowedImageMIME[strings.ToLower(mediaType)]
		if !allowed {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     "upstream returned non-image response",
			}
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		_ = resp.Body.Close()
		if readErr != nil {
			if attempt < maxRetries && isRetryableTileTransportError(ctx, readErr) {
				if sleepErr := sleepWithContext(ctx, tileRetryDelay(retryBaseDelay, attempt)); sleepErr != nil {
					if isTimeoutError(sleepErr) {
						return bcGovProxyFetchOutcome{
							statusCode: http.StatusGatewayTimeout,
							errMsg:     "upstream BC Gov map service timed out",
						}
					}
					return bcGovProxyFetchOutcome{
						statusCode: http.StatusBadGateway,
						errMsg:     "failed reading upstream map tile",
					}
				}
				continue
			}
			if isTimeoutError(readErr) {
				return bcGovProxyFetchOutcome{
					statusCode: http.StatusGatewayTimeout,
					errMsg:     "upstream BC Gov map service timed out",
				}
			}
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     "failed reading upstream map tile",
			}
		}
		if int64(len(body)) > maxBytes {
			return bcGovProxyFetchOutcome{
				statusCode: http.StatusBadGateway,
				errMsg:     "upstream map tile exceeded maximum allowed size",
			}
		}

		return bcGovProxyFetchOutcome{
			statusCode:  http.StatusOK,
			contentType: safeMIME,
			etag:        computeBCProxyETag(body),
			body:        body,
		}
	}
}

func writeBCGovProxyImageResponse(w http.ResponseWriter, r *http.Request, contentType, etag string, body []byte) {
	w.Header().Set("Cache-Control", "public, max-age=86400")
	if etag != "" {
		w.Header().Set("ETag", etag)
		if etagMatchesHeader(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func serveBCGovMapProxy(w http.ResponseWriter, r *http.Request, cfg bcGovProxyConfig) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	upstreamURL, errStatus, errMsg := resolveBCGovProxyUpstreamURL(r, cfg)
	if errStatus != 0 {
		http.Error(w, errMsg, errStatus)
		return
	}

	client := cfg.client
	if client == nil {
		client = defaultBCGovHTTPClient
	}
	maxBytes := cfg.maxBodyBytes
	if maxBytes <= 0 {
		maxBytes = bcGovProxyMaxBodyBytes
	}
	maxRetries := cfg.maxRetries
	if maxRetries == 0 {
		maxRetries = bcGovProxyMaxRetries
	} else if maxRetries < 0 {
		maxRetries = 0
	}
	retryBaseDelay := cfg.retryBaseDelay
	if retryBaseDelay <= 0 {
		retryBaseDelay = bcGovProxyRetryBaseDelay
	}

	if cfg.cache != nil {
		if contentType, etag, body, hit := cfg.cache.getView(upstreamURL); hit {
			writeBCGovProxyImageResponse(w, r, contentType, etag, body)
			return
		}
	}

	if r.Context().Err() != nil {
		http.Error(w, "upstream BC Gov map service unreachable", http.StatusBadGateway)
		return
	}

	var outcome bcGovProxyFetchOutcome
	if cfg.cache != nil {
		var err error
		outcome, err = cfg.cache.doSingleflight(r.Context(), upstreamURL, func(fetchCtx context.Context) bcGovProxyFetchOutcome {
			return fetchBCGovUpstreamTileWithRetry(fetchCtx, client, upstreamURL, maxBytes, maxRetries, retryBaseDelay)
		})
		if err != nil {
			http.Error(w, "upstream BC Gov map service unreachable", http.StatusBadGateway)
			return
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), bcGovProxyTimeout)
		defer cancel()
		outcome = fetchBCGovUpstreamTileWithRetry(ctx, client, upstreamURL, maxBytes, maxRetries, retryBaseDelay)
	}

	switch outcome.statusCode {
	case http.StatusOK:
		writeBCGovProxyImageResponse(w, r, outcome.contentType, outcome.etag, outcome.body)
	case http.StatusNotFound:
		http.NotFound(w, r)
	default:
		status := outcome.statusCode
		if status == 0 {
			status = http.StatusBadGateway
		}
		msg := outcome.errMsg
		if msg == "" {
			msg = "upstream BC Gov map service unreachable"
		}
		http.Error(w, msg, status)
	}
}

func newBCGovMapProxyHandler(cfg bcGovProxyConfig) http.Handler {
	if cfg.cache == nil {
		cfg.cache = newBCGovProxyCache(bcGovProxyCacheMaxEntries, bcGovProxyCacheMaxBytes, bcGovProxyCacheTTL)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveBCGovMapProxy(w, r, cfg)
	})
}
