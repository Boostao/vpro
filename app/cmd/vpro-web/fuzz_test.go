package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func FuzzWebRPCAndDownloadSanitizer(f *testing.F) {
	sessions, err := NewSessionPrefsStore(128, time.Minute)
	if err != nil {
		f.Fatalf("NewSessionPrefsStore: %v", err)
	}
	cache := NewPreviewCache(16)

	router := &RPCRouter{
		server: &WebServer{
			sessions: sessions,
			cache:    cache,
		},
		handlers: map[string]registeredRPC{
			"LifecycleService.GetBuildInfo": {
				service:   "LifecycleService",
				method:    "GetBuildInfo",
				kind:      "rpc",
				cacheable: false,
				fn: func(c *rpcCall) (any, error) {
					return map[string]any{"argCount": len(c.args)}, nil
				},
			},
		},
	}

	f.Add("POST", "LifecycleService/GetBuildInfo", `{"args":[]}`, "../../etc/passwd\x00.xlsx", `{"zones":["CWH"],"minYear":1990,"maxYear":2026}`)
	f.Add("POST", "PlotEntryService/SavePlotHeader", `{"args":["00337"]}`, "...hidden..file.pdf", `{"mode":"bbox","nwLat":50.0,"nwLon":-124.0,"seLat":49.0,"seLon":-122.0}`)
	f.Add("GET", "LifecycleService/GetBuildInfo", ``, `report\r\nSet-Cookie: evil=1.csv`, `{"unknownField":true}`)
	f.Add("POST", "bad/path/extra", `{invalid-json`, ".", `{"format":"vpro64","plotNumbers":["00337"]}`)
	f.Add("POST", "/", `{"args":[]} trailing`, "", `{}`)
	f.Add("POST", "LifecycleService/GetBuildInfo", `{"args":[1,2,3]}`, strings.Repeat("a", 200)+".gpkg", `{"filter":{"zones":["ICH"]}}`)

	f.Fuzz(func(t *testing.T, method, rawPath, rpcBody, rawFilename, filterBody string) {
		// 1. Download filename sanitizer invariants: zero path traversal, empty, dotfile, or header injection.
		safe := sanitizeDownloadFilename(rawFilename)
		if safe == "" || safe == "." || safe == ".." {
			t.Fatalf("sanitizeDownloadFilename(%q) produced unsafe sentinel %q", rawFilename, safe)
		}
		if strings.HasPrefix(safe, ".") {
			t.Fatalf("sanitizeDownloadFilename(%q) produced leading dot %q", rawFilename, safe)
		}
		if strings.ContainsAny(safe, "/\\\x00\r\n") {
			t.Fatalf("sanitizeDownloadFilename(%q) retained unsafe separator/control char in %q", rawFilename, safe)
		}
		if filepath.Base(safe) != safe {
			t.Fatalf("sanitizeDownloadFilename(%q) not a single path segment: %q", rawFilename, safe)
		}
		_ = contentTypeForFilename(safe)
		_ = isLowerHex(rawFilename)

		// 2. RPCRouter JSON dispatch boundary: must never panic and must reject non-allowlisted / malformed requests.
		if method == "" {
			method = http.MethodPost
		}
		req := &http.Request{
			Method: method,
			URL:    &url.URL{Path: "/api/rpc/" + rawPath},
			Header: make(http.Header),
			Body:   io.NopCloser(strings.NewReader(rpcBody)),
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code < 200 || rec.Code >= 600 {
			t.Fatalf("RPCRouter returned invalid HTTP status %d", rec.Code)
		}

		// 3. BECMaster HTTP filter & download strict JSON body parser.
		var filterReq becmasterFilterHTTPRequest
		fReq := &http.Request{
			Method: http.MethodPost,
			URL:    &url.URL{Path: "/api/becmaster/filter"},
			Header: make(http.Header),
			Body:   io.NopCloser(bytes.NewBufferString(filterBody)),
		}
		if err := decodeStrictHTTPJSONBody(fReq, &filterReq); err == nil {
			_ = filterReq.toFilterRequest()
		}

		var dlReq becmasterDownloadHTTPRequest
		dReq := &http.Request{
			Method: http.MethodPost,
			URL:    &url.URL{Path: "/api/becmaster/download"},
			Header: make(http.Header),
			Body:   io.NopCloser(bytes.NewBufferString(filterBody)),
		}
		_ = decodeStrictHTTPJSONBody(dReq, &dlReq)
	})
}
