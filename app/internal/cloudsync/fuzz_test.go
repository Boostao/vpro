package cloudsync

import (
	"math"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func FuzzCloudSyncCanonicalizeAndTLSGuard(f *testing.F) {
	f.Add(
		"postgres://vpro:pw@remote.example.com:5432/becmaster?sslmode=disable",
		"true",
		"Humus",
		"2Of1",
		0.0,
		15.0,
		49.2827,
		-123.1207,
		491234.5,
	)
	f.Add(
		"postgres://vpro:pw@remote.example.com:5432/becmaster?sslmode=prefer",
		"-1",
		"Humus",
		"L",
		6.0,
		2.0,
		54.5,
		-128.6,
		5512345.0,
	)
	f.Add(
		"host=localhost hostaddr=203.0.113.10 port=5432 dbname=becmaster user=vpro sslmode=disable",
		"99.999999",
		"Mineral",
		"Ah",
		0.0,
		12.0,
		-90.0,
		180.0,
		0.0,
	)
	f.Add(
		"postgres://vpro:pw@127.0.0.1:5432,remote.example.com:5432/becmaster?sslmode=disable",
		"invalid\x00utf8",
		"Humus",
		"Hydric",
		-5.0,
		10.0,
		math.NaN(),
		math.Inf(1),
		math.Inf(-1),
	)
	f.Add(
		"postgres://vpro:pw@[::ffff:10.0.0.1]:5432/becmaster?sslmode=disable",
		"false",
		"Mineral",
		"2Bm",
		10.0,
		5.0,
		49.999,
		-120.001,
		123456.78,
	)
	f.Add(
		"postgres://vpro:pw@127.0.0.1:5432/becmaster?sslmode=disable",
		"00337",
		"Humus",
		"",
		5.0,
		5.0,
		0.0,
		0.0,
		9999.9,
	)

	boolCol := ColumnSpec{Name: "Flag", PGType: "SMALLINT", SQLiteType: "BOOLEAN", IsAccessBool: true}
	textCol := ColumnSpec{Name: "PlotNumber", PGType: "TEXT", SQLiteType: "TEXT", UTF16MaxLength: 7}
	intCol := ColumnSpec{Name: "ID", PGType: "BIGINT", SQLiteType: "INTEGER"}
	coverCol := ColumnSpec{Name: "Cover1", PGType: "DOUBLE PRECISION", SQLiteType: "REAL", IsSingleCover: true}

	f.Fuzz(func(t *testing.T, dsn, rawText, tableSuffix, horizon string, upper, lower, lat, lon, utm float64) {
		// 1. Remote PostgreSQL TLS guard invariant: never permit unencrypted connections to non-loopback hosts or hostaddr.
		if cfg, err := pgx.ParseConfig(dsn); err == nil {
			if tlsErr := requireTLSForRemoteHost(cfg); tlsErr == nil {
				hostAddr := strings.TrimSpace(cfg.RuntimeParams["hostaddr"])
				hasRemoteAddr := hostAddr != "" && !isLoopbackPGHost(hostAddr)
				if cfg.TLSConfig == nil && (hasRemoteAddr || !isLoopbackPGHost(cfg.Host)) {
					t.Fatalf("requireTLSForRemoteHost allowed plaintext primary config for dsn=%q host=%q hostaddr=%q", dsn, cfg.Host, hostAddr)
				}
				for _, fb := range cfg.Fallbacks {
					if fb != nil && fb.TLSConfig == nil && (hasRemoteAddr || !isLoopbackPGHost(fb.Host)) {
						t.Fatalf("requireTLSForRemoteHost allowed plaintext fallback for dsn=%q fbHost=%q hostaddr=%q", dsn, fb.Host, hostAddr)
					}
				}
			}
		}

		// 2. CanonicalizeSQLiteToPG invariants across all VP08 column shapes.
		if bv, err := CanonicalizeSQLiteToPG(boolCol, rawText); err == nil && bv != nil {
			v, ok := bv.(int16)
			if !ok || (v != -1 && v != 0) {
				t.Fatalf("boolean canonicalization returned non-Access value %T(%v)", bv, bv)
			}
		}
		if bv, err := CanonicalizeSQLiteToPG(boolCol, upper); err == nil && bv != nil {
			v, ok := bv.(int16)
			if !ok || (v != -1 && v != 0) {
				t.Fatalf("float boolean canonicalization returned non-Access value %T(%v)", bv, bv)
			}
		}
		_, _ = CanonicalizeSQLiteToPG(textCol, rawText)
		_, _ = CanonicalizeSQLiteToPG(textCol, []byte(rawText))
		_, _ = CanonicalizeSQLiteToPG(intCol, rawText)
		_, _ = CanonicalizeSQLiteToPG(intCol, upper)
		if cv, err := CanonicalizeSQLiteToPG(coverCol, upper); err == nil && cv != nil {
			if fval, ok := cv.(float64); ok && (math.IsNaN(fval) || math.IsInf(fval, 0)) {
				t.Fatalf("cover canonicalization produced non-finite float %v", fval)
			}
		}
		_, _ = CanonicalizeSQLiteToPG(coverCol, rawText)

		// 3. LMH25 soil horizon depth validation invariant: negative or non-finite depths MUST fail.
		u, l := upper, lower
		lmhErr := ValidateLMH25HorizonDepth(tableSuffix, horizon, &u, &l)
		if (math.IsNaN(u) || math.IsInf(u, 0) || u < 0 || math.IsNaN(l) || math.IsInf(l, 0) || l < 0) && lmhErr == nil {
			t.Fatalf("ValidateLMH25HorizonDepth accepted negative/non-finite depth: table=%q hz=%q upper=%v lower=%v", tableSuffix, horizon, u, l)
		}

		// 4. Rare-plant coordinate truncation invariants.
		if !math.IsNaN(lat) && !math.IsInf(lat, 0) && math.Abs(lat) <= 1e6 {
			tr := TruncateSensitiveLatLon(lat)
			if math.IsNaN(tr) || math.IsInf(tr, 0) {
				t.Fatalf("TruncateSensitiveLatLon(%v) produced non-finite %v", lat, tr)
			}
			if math.Abs(tr) > math.Abs(lat)+1e-9 {
				t.Fatalf("TruncateSensitiveLatLon(%v) increased magnitude to %v", lat, tr)
			}
			if math.Abs(lat-tr) > 0.1+1e-7 {
				t.Fatalf("TruncateSensitiveLatLon(%v) delta %v exceeded 0.1 deg", lat, math.Abs(lat-tr))
			}
		}
		if !math.IsNaN(utm) && !math.IsInf(utm, 0) && math.Abs(utm) <= 1e12 {
			tr := TruncateSensitiveUTM(utm)
			if math.IsNaN(tr) || math.IsInf(tr, 0) {
				t.Fatalf("TruncateSensitiveUTM(%v) produced non-finite %v", utm, tr)
			}
			if math.Abs(tr) > math.Abs(utm)+1e-6 {
				t.Fatalf("TruncateSensitiveUTM(%v) increased magnitude to %v", utm, tr)
			}
			if math.Abs(utm-tr) > 10000.0+1e-3 {
				t.Fatalf("TruncateSensitiveUTM(%v) delta %v exceeded 10000 m", utm, math.Abs(utm-tr))
			}
		}

		// MaskSensitiveEnvRow must never panic on arbitrary finite or non-finite coordinates.
		row := []any{lat, lon, utm, utm, lon, lat}
		cols := []ColumnSpec{
			{Name: "Latitude"},
			{Name: "Longitude"},
			{Name: "UTMEasting"},
			{Name: "UTMNorthing"},
			{Name: "XCoord"},
			{Name: "YCoord"},
		}
		MaskSensitiveEnvRow(cols, row)
	})
}
