package spatial

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBCGovMapProxy_RoutesAndValidation(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01}
	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F'}

	var lastMapsReqPath string
	mapsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMapsReqPath = r.URL.Path
		switch r.URL.Path {
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/21/10":
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Set-Cookie", "session=secret")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(jpegBytes)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/0/0":
			http.NotFound(w, r)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/1/1":
			http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/2/2":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte{'A'}, 1024))
		default:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>unexpected</html>"))
		}
	}))
	defer mapsSrv.Close()

	var lastOpenMapsPath string
	var lastOpenMapsQuery url.Values
	openMapsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastOpenMapsPath = r.URL.Path
		lastOpenMapsQuery = r.URL.Query()
		if r.URL.Query().Get("layers") == BCGovWMSLayerHillshadeBW {
			w.Header().Set("Content-Type", "application/vnd.ogc.se_xml")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<ServiceExceptionReport/>"))
			return
		}
		w.Header().Set("Content-Type", "image/png; charset=binary")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pngBytes)
	}))
	defer openMapsSrv.Close()

	proxyHandler := newBCGovMapProxyHandler(bcGovProxyConfig{
		mapsBaseURL:     mapsSrv.URL,
		openMapsBaseURL: openMapsSrv.URL,
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		maxBodyBytes: 512,
	})

	t.Run("basemap tile proxies cleanly and strips sensitive upstream headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/21/10", nil)
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
		}
		if lastMapsReqPath != "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/21/10" {
			t.Fatalf("unexpected upstream path: %q", lastMapsReqPath)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/jpeg" {
			t.Fatalf("Content-Type = %q, want image/jpeg", got)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Fatalf("sensitive upstream headers leaked: %+v", rec.Header())
		}
		if !bytes.Equal(rec.Body.Bytes(), jpegBytes) {
			t.Fatalf("unexpected tile payload")
		}
	})

	t.Run("roads tile translates XYZ to transparent PNG BC OpenMaps WMS", func(t *testing.T) {
		lastOpenMapsPath = ""
		lastOpenMapsQuery = nil
		req := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/40", nil)
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
		}
		if lastOpenMapsPath != "/geo/pub/ows" {
			t.Fatalf("roads upstream path = %q, want /geo/pub/ows", lastOpenMapsPath)
		}
		if got := lastOpenMapsQuery.Get("layers"); got != BCGovWMSLayerRoads {
			t.Fatalf("roads WMS layers = %q, want %q", got, BCGovWMSLayerRoads)
		}
		if lastOpenMapsQuery.Get("service") != "WMS" ||
			lastOpenMapsQuery.Get("version") != "1.3.0" ||
			lastOpenMapsQuery.Get("request") != "GetMap" ||
			lastOpenMapsQuery.Get("crs") != "EPSG:3857" ||
			lastOpenMapsQuery.Get("format") != "image/png" ||
			lastOpenMapsQuery.Get("transparent") != "true" ||
			lastOpenMapsQuery.Get("width") != "256" ||
			lastOpenMapsQuery.Get("height") != "256" {
			t.Fatalf("unexpected roads WMS params: %v", lastOpenMapsQuery)
		}
		wantBBox := xyzTileToEPSG3857BBox(8, 40, 85)
		if got := lastOpenMapsQuery.Get("bbox"); got != wantBBox {
			t.Fatalf("roads WMS bbox = %q, want %q", got, wantBBox)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Fatalf("roads Content-Type = %q, want image/png", got)
		}
		if !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("unexpected roads PNG payload")
		}
	})

	t.Run("OWS WMS reconstructs strict GetMap query and ignores arbitrary params", func(t *testing.T) {
		target := "/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) +
			"&bbox=-13775786.98,6261721.35,-13149614.85,6887893.49&width=256&height=256&service=WFS&evil=1"
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
		}
		if lastOpenMapsPath != "/geo/pub/ows" {
			t.Fatalf("upstream path = %q, want /geo/pub/ows", lastOpenMapsPath)
		}
		if lastOpenMapsQuery.Get("service") != "WMS" || lastOpenMapsQuery.Get("version") != "1.3.0" || lastOpenMapsQuery.Get("crs") != "EPSG:3857" {
			t.Fatalf("unexpected WMS params: %v", lastOpenMapsQuery)
		}
		if lastOpenMapsQuery.Get("evil") != "" {
			t.Fatalf("unlisted query param forwarded: %v", lastOpenMapsQuery)
		}
		if got := rec.Header().Get("Content-Type"); got != "image/png" {
			t.Fatalf("Content-Type = %q, want image/png", got)
		}
		if !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("unexpected PNG payload")
		}
	})

	t.Run("ImageX WMS reconstructs strict GetMap query", func(t *testing.T) {
		target := "/maps/bc-proxy/wms/imagex?layers=" + url.QueryEscape(BCGovWMSLayerPaintedRelief) +
			"&bbox=-13775786.98,6261721.35,-13149614.85,6887893.49"
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body=%q)", rec.Code, rec.Body.String())
		}
		if lastOpenMapsPath != "/imagex/ecw_wms.dll" {
			t.Fatalf("upstream path = %q, want /imagex/ecw_wms.dll", lastOpenMapsPath)
		}
		if lastOpenMapsQuery.Get("width") != "256" || lastOpenMapsQuery.Get("height") != "256" {
			t.Fatalf("expected default 256x256 dimensions, got %v", lastOpenMapsQuery)
		}
	})

	t.Run("rejects non-GET/HEAD methods with 405 and supports HEAD", func(t *testing.T) {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
			req := httptest.NewRequest(method, "/maps/bc-proxy/basemap/6/21/10", nil)
			rec := httptest.NewRecorder()
			proxyHandler.ServeHTTP(rec, req)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s status = %d, want 405", method, rec.Code)
			}
			if rec.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("%s Allow = %q, want GET, HEAD", method, rec.Header().Get("Allow"))
			}
		}
		headReq := httptest.NewRequest(http.MethodHead, "/maps/bc-proxy/basemap/6/21/10", nil)
		headRec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(headRec, headReq)
		if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 || headRec.Header().Get("ETag") == "" {
			t.Fatalf("HEAD status=%d len=%d etag=%q", headRec.Code, headRec.Body.Len(), headRec.Header().Get("ETag"))
		}
	})

	t.Run("rejects disallowed layers, invalid bbox, bad tile coords, and unknown routes", func(t *testing.T) {
		badRequests := []struct {
			path string
			want int
		}{
			{"/maps/bc-proxy/", http.StatusNotFound},
			{"/maps/bc-proxy/evil/1/2/3", http.StatusNotFound},
			{"/maps/bc-proxy/basemap/18/0/0", http.StatusBadRequest},
			{"/maps/bc-proxy/basemap/6/64/0", http.StatusBadRequest},
			{"/maps/bc-proxy/basemap/6/21/10/extra", http.StatusBadRequest},
			{"/maps/bc-proxy/basemap/-1/0/0", http.StatusBadRequest},
			{"/maps/bc-proxy/roads/24/0/0", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/ows?layers=pub:WHSE_ADMIN.DISALLOWED_LAYER&bbox=-13775786,6261721,-13149614,6887893", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/imagex?layers=arbitrary_layer&bbox=-13775786,6261721,-13149614,6887893", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) + "&bbox=100,100,50,200", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) + "&bbox=not,a,valid,bbox", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) + "&bbox=-99999999,0,0,100", http.StatusBadRequest},
			{"/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) + "&bbox=-13775786,6261721,-13149614,6887893&width=4096", http.StatusBadRequest},
		}
		for _, tc := range badRequests {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			proxyHandler.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("GET %q status = %d, want %d (body=%q)", tc.path, rec.Code, tc.want, rec.Body.String())
			}
		}
	})

	t.Run("passes through 404, blocks redirects, blocks XML exceptions, and enforces body size cap", func(t *testing.T) {
		// Upstream 404 -> 404
		req404 := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/0/0", nil)
		rec404 := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec404, req404)
		if rec404.Code != http.StatusNotFound {
			t.Fatalf("upstream 404 -> %d, want 404", rec404.Code)
		}

		// Upstream 302 redirect -> 502 (never follows SSRF redirect)
		reqRedir := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/1/1", nil)
		recRedir := httptest.NewRecorder()
		proxyHandler.ServeHTTP(recRedir, reqRedir)
		if recRedir.Code != http.StatusBadGateway {
			t.Fatalf("upstream redirect -> %d, want 502", recRedir.Code)
		}

		// Upstream XML ServiceExceptionReport -> 502
		reqXML := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/wms/imagex?layers="+BCGovWMSLayerHillshadeBW+"&bbox=-13775786,6261721,-13149614,6887893", nil)
		recXML := httptest.NewRecorder()
		proxyHandler.ServeHTTP(recXML, reqXML)
		if recXML.Code != http.StatusBadGateway || !strings.Contains(recXML.Body.String(), "non-image") {
			t.Fatalf("upstream XML -> %d (%q), want 502 non-image", recXML.Code, recXML.Body.String())
		}

		// Oversized upstream body (> 512 bytes in test config) -> 502
		reqBig := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/2/2", nil)
		recBig := httptest.NewRecorder()
		proxyHandler.ServeHTTP(recBig, reqBig)
		if recBig.Code != http.StatusBadGateway || !strings.Contains(recBig.Body.String(), "exceeded maximum") {
			t.Fatalf("oversized body -> %d (%q), want 502 size limit", recBig.Code, recBig.Body.String())
		}
	})

	t.Run("PMTiles handler routes /maps/bc-proxy and blocks traversal", func(t *testing.T) {
		h := NewPMTilesAssetHandler(nil, "")
		for _, tc := range []struct {
			method string
			path   string
			want   int
		}{
			{http.MethodGet, "/maps/bc-proxy/../Sample.db", http.StatusBadRequest},
			{http.MethodGet, "/maps/bc-proxy/%2e%2e/Sample.db", http.StatusBadRequest},
			{http.MethodPost, "/maps/bc-proxy/basemap/6/21/10", http.StatusMethodNotAllowed},
			{http.MethodGet, "/maps/bc-proxy/unknown", http.StatusNotFound},
		} {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("%s %q -> %d, want %d", tc.method, tc.path, rec.Code, tc.want)
			}
		}
	})
}

func TestBCGovMapProxy_LRUCacheSingleflightTTLEvictionAndIsolation(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x01, 0x02, 0x03, 0x04}
	jpegBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x01, 0x02}
	roadsBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'R', 'O', 'A', 'D'}

	var basemapHits atomic.Int32
	var roadsHits atomic.Int32
	var sfHits atomic.Int32
	var notFoundHits atomic.Int32
	var wmsHits atomic.Int32
	var slowTileHits atomic.Int32

	sfGate := make(chan struct{})
	slowStarted := make(chan struct{}, 4)
	slowGate := make(chan struct{})

	mapsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/21/10":
			basemapHits.Add(1)
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/7/30/15":
			sfHits.Add(1)
			<-sfGate
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/7/31/15":
			n := slowTileHits.Add(1)
			select {
			case slowStarted <- struct{}{}:
			default:
			}
			if n == 1 {
				select {
				case <-r.Context().Done():
					return
				case <-slowGate:
				}
			}
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpegBytes)
		case "/arcgis/rest/services/province/web_mercator_cache/MapServer/tile/6/0/0":
			notFoundHits.Add(1)
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		}
	}))
	defer mapsSrv.Close()

	openMapsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/geo/pub/ows" && r.URL.Query().Get("layers") == BCGovWMSLayerRoads {
			roadsHits.Add(1)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(roadsBytes)
			return
		}
		wmsHits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(pngBytes)
	}))
	defer openMapsSrv.Close()

	var clockMu sync.Mutex
	curTime := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	proxyCache := newBCGovProxyCache(bcGovProxyCacheMaxEntries, bcGovProxyCacheMaxBytes, bcGovProxyCacheTTL)
	proxyCache.nowFn = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	proxyHandler := newBCGovMapProxyHandler(bcGovProxyConfig{
		mapsBaseURL:     mapsSrv.URL,
		openMapsBaseURL: openMapsSrv.URL,
		client:          mapsSrv.Client(),
		maxBodyBytes:    bcGovProxyMaxBodyBytes,
		cache:           proxyCache,
	})

	// 1. Repeat requests for basemap/, roads/, wms/ows, and wms/imagex serve from LRU cache and support ETag 304.
	var firstETag string
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/21/10", nil))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), jpegBytes) || rec.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("basemap attempt %d failed: code=%d ct=%q", i, rec.Code, rec.Header().Get("Content-Type"))
		}
		if rec.Header().Get("ETag") == "" || rec.Header().Get("Cache-Control") != "public, max-age=86400" {
			t.Fatalf("expected ETag and max-age=86400, got etag=%q cc=%q", rec.Header().Get("ETag"), rec.Header().Get("Cache-Control"))
		}
		firstETag = rec.Header().Get("ETag")
	}
	req304 := httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/21/10", nil)
	req304.Header.Set("If-None-Match", firstETag)
	rec304 := httptest.NewRecorder()
	proxyHandler.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d len=%d", rec304.Code, rec304.Body.Len())
	}
	if basemapHits.Load() != 1 {
		t.Fatalf("expected 1 upstream basemap call across 3 requests, got %d", basemapHits.Load())
	}

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/40", nil))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), roadsBytes) {
			t.Fatalf("roads attempt %d failed: code=%d", i, rec.Code)
		}
	}
	if roadsHits.Load() != 1 {
		t.Fatalf("expected 1 upstream roads call across 3 requests, got %d", roadsHits.Load())
	}

	// Normalized equivalent WMS query strings must hit the exact same cache key.
	wmsReqA := "/maps/bc-proxy/wms/ows?layers=" + url.QueryEscape(BCGovWMSLayerParks) +
		"&bbox=-13775786.98,6261721.35,-13149614.85,6887893.49&width=256&height=256&evil=ignore"
	wmsReqB := "/maps/bc-proxy/wms/ows?bbox=-13775786.980000,6261721.350000,-13149614.850000,6887893.490000&layers=" +
		url.QueryEscape(BCGovWMSLayerParks)
	for idx, target := range []string{wmsReqA, wmsReqB} {
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("wms/ows #%d failed: code=%d", idx, rec.Code)
		}
	}
	if wmsHits.Load() != 1 {
		t.Fatalf("expected 1 upstream WMS call across normalized equivalent queries, got %d", wmsHits.Load())
	}

	imagexTarget := "/maps/bc-proxy/wms/imagex?layers=" + url.QueryEscape(BCGovWMSLayerPaintedRelief) +
		"&bbox=-13775786.98,6261721.35,-13149614.85,6887893.49"
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, imagexTarget, nil))
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
			t.Fatalf("wms/imagex #%d failed: code=%d", i, rec.Code)
		}
	}
	if wmsHits.Load() != 2 {
		t.Fatalf("expected 2 total upstream WMS calls (1 OWS + 1 ImageX), got %d", wmsHits.Load())
	}

	// 2. Non-200 responses (e.g., 404) are never cached.
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/0/0", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("404 attempt %d = %d, want 404", i, rec.Code)
		}
	}
	if notFoundHits.Load() != 2 {
		t.Fatalf("expected 404 not to be cached (2 upstream calls), got %d", notFoundHits.Load())
	}

	// 3. Singleflight deduplication: 16 concurrent identical tile requests hit upstream strictly once.
	const workers = 16
	var wg sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/7/30/15", nil))
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), jpegBytes) {
				errCh <- fmt.Errorf("unexpected response code=%d len=%d", rec.Code, rec.Body.Len())
			}
		}()
	}
	time.Sleep(25 * time.Millisecond)
	close(sfGate)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("singleflight worker failed: %v", err)
	}
	if sfHits.Load() != 1 {
		t.Fatalf("singleflight upstream hits = %d, want 1", sfHits.Load())
	}

	// 4. Singleflight waiter cancellation: cancelling 1 of 2 waiters lets the second succeed.
	cancelCtx, cancel := context.WithCancel(context.Background())
	var cancelWg sync.WaitGroup
	cancelWg.Add(2)
	recCanceled := httptest.NewRecorder()
	recKept := httptest.NewRecorder()
	go func() {
		defer cancelWg.Done()
		proxyHandler.ServeHTTP(recCanceled, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/7/31/15", nil).WithContext(cancelCtx))
	}()
	<-slowStarted
	go func() {
		defer cancelWg.Done()
		proxyHandler.ServeHTTP(recKept, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/7/31/15", nil))
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	time.Sleep(15 * time.Millisecond)
	close(slowGate)
	cancelWg.Wait()
	if recKept.Code != http.StatusOK || !bytes.Equal(recKept.Body.Bytes(), jpegBytes) {
		t.Fatalf("remaining singleflight waiter failed after peer canceled: code=%d", recKept.Code)
	}
	if slowTileHits.Load() != 1 {
		t.Fatalf("expected 1 upstream fetch for shared slow tile, got %d", slowTileHits.Load())
	}

	// 5. TTL expiration (30 min): advancing clock past TTL causes re-fetch.
	clockMu.Lock()
	curTime = curTime.Add(bcGovProxyCacheTTL + time.Second)
	clockMu.Unlock()
	recExpired := httptest.NewRecorder()
	proxyHandler.ServeHTTP(recExpired, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/21/10", nil))
	if recExpired.Code != http.StatusOK || basemapHits.Load() != 2 {
		t.Fatalf("expected re-fetch after 30m TTL expiry: code=%d hits=%d", recExpired.Code, basemapHits.Load())
	}

	// 6. Bounded LRU entry and byte eviction.
	tinyCache := newBCGovProxyCache(2, 24, bcGovProxyCacheTTL)
	tinyCache.put("k1", "image/png", bytes.Repeat([]byte{'1'}, 10))
	tinyCache.put("k2", "image/png", bytes.Repeat([]byte{'2'}, 10))
	// Touch k1 so k2 is LRU.
	if _, _, hit := tinyCache.get("k1"); !hit {
		t.Fatal("expected hit on k1")
	}
	tinyCache.put("k3", "image/png", bytes.Repeat([]byte{'3'}, 10))
	if _, _, hit := tinyCache.get("k2"); hit {
		t.Fatal("expected k2 evicted as LRU")
	}
	if entries, curBytes, _, _ := tinyCache.stats(); entries > 2 || curBytes > 24 {
		t.Fatalf("tinyCache exceeded bounds: entries=%d bytes=%d", entries, curBytes)
	}
	// Oversized single entry (> maxBytes) must not exceed byte cap.
	tinyCache.put("huge", "image/png", bytes.Repeat([]byte{'H'}, 30))
	if _, _, hit := tinyCache.get("huge"); hit {
		t.Fatal("expected entry larger than cache maxBytes not to be stored")
	}

	// 7. Per-handler cache isolation: separate handler on a different server never collides.
	altBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'A', 'L', 'T', '!'}
	altSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(altBytes)
	}))
	defer altSrv.Close()
	altHandler := newBCGovMapProxyHandler(bcGovProxyConfig{
		mapsBaseURL:     altSrv.URL,
		openMapsBaseURL: altSrv.URL,
		client:          altSrv.Client(),
	})
	recAlt := httptest.NewRecorder()
	altHandler.ServeHTTP(recAlt, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/basemap/6/21/10", nil))
	if recAlt.Code != http.StatusOK || !bytes.Equal(recAlt.Body.Bytes(), altBytes) {
		t.Fatalf("isolated handler returned stale/collided payload: code=%d body=%q", recAlt.Code, recAlt.Body.Bytes())
	}

	// 8. Concurrent mixed-route race check.
	var raceWg sync.WaitGroup
	for g := 0; g < 8; g++ {
		raceWg.Add(1)
		go func(id int) {
			defer raceWg.Done()
			for i := 0; i < 15; i++ {
				path := fmt.Sprintf("/maps/bc-proxy/basemap/8/%d/%d", (id+i)%10, i%5)
				rec := httptest.NewRecorder()
				proxyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			}
		}(g)
	}
	raceWg.Wait()
}

func TestBCGovMapProxy_XYZToEPSG3857BBox(t *testing.T) {
	parseBBox := func(t *testing.T, raw string) [4]float64 {
		t.Helper()
		parts := strings.Split(raw, ",")
		if len(parts) != 4 {
			t.Fatalf("bbox %q does not have 4 parts", raw)
		}
		var out [4]float64
		for i, p := range parts {
			v, err := strconv.ParseFloat(p, 64)
			if err != nil {
				t.Fatalf("parse bbox part %q: %v", p, err)
			}
			out[i] = v
		}
		return out
	}

	// z=0, x=0, y=0 covers the full Web Mercator extent [-origin, -origin, +origin, +origin].
	z0 := parseBBox(t, xyzTileToEPSG3857BBox(0, 0, 0))
	if math.Abs(z0[0]+bcGovWebMercatorOriginShift) > 1e-3 ||
		math.Abs(z0[1]+bcGovWebMercatorOriginShift) > 1e-3 ||
		math.Abs(z0[2]-bcGovWebMercatorOriginShift) > 1e-3 ||
		math.Abs(z0[3]-bcGovWebMercatorOriginShift) > 1e-3 {
		t.Fatalf("z0 bbox = %v, want full Web Mercator bounds", z0)
	}

	// z=1, x=0, y=0 is the NW quadrant [-origin, 0, 0, +origin].
	nw := parseBBox(t, xyzTileToEPSG3857BBox(1, 0, 0))
	if math.Abs(nw[0]+bcGovWebMercatorOriginShift) > 1e-3 ||
		math.Abs(nw[1]) > 1e-3 ||
		math.Abs(nw[2]) > 1e-3 ||
		math.Abs(nw[3]-bcGovWebMercatorOriginShift) > 1e-3 {
		t.Fatalf("z1 NW bbox = %v, want [-origin, 0, 0, +origin]", nw)
	}

	// z=8, x=40, y=85 lies squarely inside British Columbia (EPSG:3857).
	bc := parseBBox(t, xyzTileToEPSG3857BBox(8, 40, 85))
	if !(bc[0] < bc[2] && bc[1] < bc[3]) {
		t.Fatalf("BC tile bbox not monotonic: %v", bc)
	}
	if bc[0] < -14000000 || bc[2] > -13000000 || bc[1] < 6000000 || bc[3] > 7000000 {
		t.Fatalf("z=8/y=85/x=40 bbox outside expected BC corridor: %v", bc)
	}
	// Output must pass strict WMS bbox validator.
	if _, ok := parseStrictWMSBBox(xyzTileToEPSG3857BBox(8, 40, 85)); !ok {
		t.Fatalf("xyzTileToEPSG3857BBox output rejected by parseStrictWMSBBox")
	}
}

type stubRoundTripper func(*http.Request) (*http.Response, error)

func (f stubRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestBCGovMapProxy_RetryBackoffAndStatusReporting(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'O', 'K'}

	// 1. Default transport wires http.ProxyFromEnvironment & keep-alive pooling.
	tr, ok := defaultBCGovHTTPClient.Transport.(*http.Transport)
	if !ok || tr.Proxy == nil {
		t.Fatalf("defaultBCGovHTTPClient must configure *http.Transport with ProxyFromEnvironment")
	}
	if tr.MaxIdleConns < 16 || tr.MaxIdleConnsPerHost < 8 {
		t.Fatalf("defaultBCGovHTTPClient transport missing keep-alive pooling: %+v", tr)
	}

	// 2. Transient 503 x2 -> 200 PNG recovers and caches.
	var transientHits atomic.Int32
	var permanent503Hits atomic.Int32
	var permanent500Hits atomic.Int32
	var notFoundHits atomic.Int32
	var redirectHits atomic.Int32

	openMapsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bbox := r.URL.Query().Get("bbox")
		switch bbox {
		case xyzTileToEPSG3857BBox(8, 40, 85):
			if transientHits.Add(1) <= 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("busy"))
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(pngBytes)
		case xyzTileToEPSG3857BBox(8, 41, 85):
			permanent503Hits.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("still down"))
		case xyzTileToEPSG3857BBox(8, 42, 85):
			permanent500Hits.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		case xyzTileToEPSG3857BBox(8, 43, 85):
			notFoundHits.Add(1)
			http.NotFound(w, r)
		case xyzTileToEPSG3857BBox(8, 44, 85):
			redirectHits.Add(1)
			http.Redirect(w, r, "http://127.0.0.1/evil", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		}
	}))
	defer openMapsSrv.Close()

	handler := newBCGovMapProxyHandler(bcGovProxyConfig{
		mapsBaseURL:     openMapsSrv.URL,
		openMapsBaseURL: openMapsSrv.URL,
		client: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		maxBodyBytes:   bcGovProxyMaxBodyBytes,
		maxRetries:     2,
		retryBaseDelay: 5 * time.Millisecond,
	})

	// Recover on 3rd attempt (2 retries) and verify subsequent request hits cache.
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/40", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), pngBytes) {
		t.Fatalf("expected recovery after transient 503s, got code=%d ct=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if transientHits.Load() != 3 {
		t.Fatalf("expected 3 upstream attempts for 2x 503 + 200, got %d", transientHits.Load())
	}
	recCached := httptest.NewRecorder()
	handler.ServeHTTP(recCached, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/40", nil))
	if recCached.Code != http.StatusOK || transientHits.Load() != 3 {
		t.Fatalf("expected cached hit after recovery: code=%d hits=%d", recCached.Code, transientHits.Load())
	}

	// Persistent 503 exhausts retries (3 attempts total) and reports upstream HTTP 503 cleanly.
	rec503 := httptest.NewRecorder()
	handler.ServeHTTP(rec503, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/41", nil))
	if rec503.Code != http.StatusBadGateway || !strings.Contains(rec503.Body.String(), "HTTP 503") {
		t.Fatalf("expected 502 with HTTP 503 message, got code=%d body=%q", rec503.Code, rec503.Body.String())
	}
	if permanent503Hits.Load() != 3 {
		t.Fatalf("expected 3 attempts on persistent 503, got %d", permanent503Hits.Load())
	}

	// Non-retryable 500, 404, and 302 redirect fail immediately on attempt 1 (zero retries).
	rec500 := httptest.NewRecorder()
	handler.ServeHTTP(rec500, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/42", nil))
	if rec500.Code != http.StatusBadGateway || permanent500Hits.Load() != 1 {
		t.Fatalf("HTTP 500 must not retry: code=%d hits=%d", rec500.Code, permanent500Hits.Load())
	}
	rec404 := httptest.NewRecorder()
	handler.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/43", nil))
	if rec404.Code != http.StatusNotFound || notFoundHits.Load() != 1 {
		t.Fatalf("HTTP 404 must not retry: code=%d hits=%d", rec404.Code, notFoundHits.Load())
	}
	recRedir := httptest.NewRecorder()
	handler.ServeHTTP(recRedir, httptest.NewRequest(http.MethodGet, "/maps/bc-proxy/roads/8/85/44", nil))
	if recRedir.Code != http.StatusBadGateway || redirectHits.Load() != 1 {
		t.Fatalf("HTTP 302 redirect must not retry: code=%d hits=%d", recRedir.Code, redirectHits.Load())
	}

	// 3. Transient transport error recovers cleanly; timeout reports 504.
	var rtAttempts atomic.Int32
	flakyClient := &http.Client{
		Transport: stubRoundTripper(func(r *http.Request) (*http.Response, error) {
			if rtAttempts.Add(1) == 1 {
				return nil, errors.New("connection reset by peer")
			}
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", "image/png")
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.Write(pngBytes)
			return rec.Result(), nil
		}),
	}
	out := fetchBCGovUpstreamTileWithRetry(context.Background(), flakyClient, "https://openmaps.gov.bc.ca/geo/pub/ows", 1024, 2, 2*time.Millisecond)
	if out.statusCode != http.StatusOK || !bytes.Equal(out.body, pngBytes) || rtAttempts.Load() != 2 {
		t.Fatalf("transient transport recovery failed: out=%+v attempts=%d", out, rtAttempts.Load())
	}

	timeoutClient := &http.Client{
		Transport: stubRoundTripper(func(r *http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		}),
	}
	timeoutOut := fetchBCGovUpstreamTileWithRetry(context.Background(), timeoutClient, "https://openmaps.gov.bc.ca/geo/pub/ows", 1024, 2, 2*time.Millisecond)
	if timeoutOut.statusCode != http.StatusGatewayTimeout || !strings.Contains(timeoutOut.errMsg, "timed out") {
		t.Fatalf("expected 504 timed out status, got %+v", timeoutOut)
	}
}

func TestBGCTileCache_HTTPRetryAndResilience(t *testing.T) {
	t.Setenv(BGCTileServerURLEnvVar, "")

	// Default client wraps a ProxyFromEnvironment transport with retryingTileRoundTripper.
	defClient := newBGCTileCacheHTTPClient()
	rt, ok := defClient.Transport.(*retryingTileRoundTripper)
	if !ok {
		t.Fatalf("expected *retryingTileRoundTripper on default BGC tile cache client, got %T", defClient.Transport)
	}
	baseTr, ok := rt.base.(*http.Transport)
	if !ok || baseTr.Proxy == nil {
		t.Fatalf("expected underlying *http.Transport with ProxyFromEnvironment, got %T", rt.base)
	}

	gzTile := makeSyntheticBGCLiveTile(t, "CWHvm1", true)
	var flakyAttempts atomic.Int32
	var perm500Attempts atomic.Int32
	var perm503Attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data/BC_BGC_v13_26/5/4/10.pbf":
			if flakyAttempts.Add(1) <= 2 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "application/x-protobuf")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzTile)
		case "/data/BC_BGC_v13_26/5/4/11.pbf":
			perm500Attempts.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
		case "/data/BC_BGC_v13_26/5/5/10.pbf":
			perm503Attempts.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cache, err := NewBGCTileCache(t.TempDir(), srv.URL+"/data/BC_BGC_v13_26/{z}/{x}/{y}.pbf")
	if err != nil {
		t.Fatalf("NewBGCTileCache: %v", err)
	}
	defer cache.Close()
	cache.httpClient = newBGCTileCacheHTTPClientWithRetry(2, 5*time.Millisecond)

	// 1. Transient 502 x2 -> 200 recovers and caches locally.
	data, empty, err := cache.GetOrFetchTile(context.Background(), 5, 4, 10)
	if err != nil || empty || !bytes.Equal(data, gzTile) {
		t.Fatalf("expected BGC tile retry recovery, got len=%d empty=%v err=%v", len(data), empty, err)
	}
	if flakyAttempts.Load() != 3 {
		t.Fatalf("expected 3 attempts for 2x 502 + 200, got %d", flakyAttempts.Load())
	}

	// 2. Non-retryable HTTP 500 fails on first attempt without retrying.
	if _, _, err := cache.GetOrFetchTile(context.Background(), 5, 4, 11); err == nil {
		t.Fatal("expected HTTP 500 to return an error")
	}
	if perm500Attempts.Load() != 1 {
		t.Fatalf("HTTP 500 should not retry, got %d attempts", perm500Attempts.Load())
	}

	// 3. Persistent HTTP 503 exhausts retries cleanly (3 total attempts).
	if _, _, err := cache.GetOrFetchTile(context.Background(), 5, 5, 10); err == nil || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatalf("expected HTTP 503 error after retries exhausted, got %v", err)
	}
	if perm503Attempts.Load() != 3 {
		t.Fatalf("expected 3 total attempts for persistent 503, got %d", perm503Attempts.Load())
	}
}
