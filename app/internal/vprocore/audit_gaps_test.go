package vprocore

import (
	"strings"
	"testing"
)

func TestValidateVegetationSpeciesCode(t *testing.T) {
	t.Parallel()
	valid := []string{
		"A",
		"ABIEAMA",
		"MYSP01",
		"mysp01",
		"ARTHDIF",
		"SP 1",
		"ÉLI",
		"12345678",
		"123456\U0001F600", // 6 ASCII + 2 UTF-16 surrogate units = 8
	}
	for _, code := range valid {
		if err := ValidateVegetationSpeciesCode(code); err != nil {
			t.Fatalf("expected valid species code %q, got error: %v", code, err)
		}
	}

	invalid := []string{
		"",
		" ",
		"\t\n",
		" A",
		"A ",
		"A\x00B",
		"123456789",         // 9 UTF-16 units > 8
		"1234567\U0001F600", // 7 + 2 = 9 UTF-16 units > 8
		string([]byte{0xff}),
	}
	for _, code := range invalid {
		if err := ValidateVegetationSpeciesCode(code); err == nil {
			t.Fatalf("expected invalid species code %q to be rejected", code)
		}
	}
}

func TestValidateCustomSiteCodeTextAndCanonicalNormalization(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }

	if err := validateCustomSiteCodeText("Exposure1", nil, 2); err != nil {
		t.Fatalf("NULL Exposure1 rejected: %v", err)
	}
	for _, code := range []string{"AT", "at", "zz", "Q1", "X", "\U0001F600"} {
		if err := validateCustomSiteCodeText("Exposure1", ptr(code), 2); err != nil {
			t.Fatalf("valid Exposure1 %q rejected: %v", code, err)
		}
	}
	for _, bad := range []string{"", " ", "  ", "xxx", "x\U0001F600", "A\x00", string([]byte{0xff})} {
		if err := validateCustomSiteCodeText("Exposure1", ptr(bad), 2); err == nil || !strings.Contains(err.Error(), "Exposure1") {
			t.Fatalf("invalid Exposure1 %q accepted: %v", bad, err)
		}
	}

	if err := validateCustomSiteCodeText("SoilDrainage", nil, 5); err != nil {
		t.Fatalf("NULL SoilDrainage rejected: %v", err)
	}
	for _, code := range []string{"w", "W", "PA", "pax", "C1234", "123\U0001F600"} {
		if err := validateCustomSiteCodeText("SoilDrainage", ptr(code), 5); err != nil {
			t.Fatalf("valid SoilDrainage %q rejected: %v", code, err)
		}
	}
	for _, bad := range []string{"", " ", "     ", "abcdef", "1234\U0001F600", "w\x00", string([]byte{0xff})} {
		if err := validateCustomSiteCodeText("SoilDrainage", ptr(bad), 5); err == nil || !strings.Contains(err.Error(), "SoilDrainage") {
			t.Fatalf("invalid SoilDrainage %q accepted: %v", bad, err)
		}
	}

	expExact := map[string]bool{"AT": true, "NA": true, "X": true}
	expFold := map[string]string{"at": "AT", "na": "NA", "x": "X"}
	for raw, want := range map[string]string{
		"AT": "AT",
		"at": "AT",
		"At": "AT",
		"x":  "X",
		"zz": "zz",
		"Q1": "Q1",
	} {
		if got := canonicalCatalogueCode(raw, expExact, expFold); got != want {
			t.Fatalf("Exposure canonicalCatalogueCode(%q) = %q, want %q", raw, got, want)
		}
	}

	drnExact := map[string]bool{"w": true, "pa": true, "r": true}
	drnFold := map[string]string{"w": "w", "pa": "pa", "r": "r"}
	for raw, want := range map[string]string{
		"w":   "w",
		"W":   "w",
		"PA":  "pa",
		"Pa":  "pa",
		"pax": "pax",
		"C1":  "C1",
	} {
		if got := canonicalCatalogueCode(raw, drnExact, drnFold); got != want {
			t.Fatalf("SoilDrainage canonicalCatalogueCode(%q) = %q, want %q", raw, got, want)
		}
	}
}
