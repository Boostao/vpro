package vprocore

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/boostao/vpro/app/internal/references"
	"github.com/boostao/vpro/app/internal/sqlutil"
)

func SiteCodeHeaderFields(h FS882Header) []BecHeaderField {
	return []BecHeaderField{
		{"SiteDisturbance1", "siteDisturbance1", "Env", 8, h.SiteDisturbance1},
		{"SiteDisturbance2", "siteDisturbance2", "Env", 8, h.SiteDisturbance2},
		{"SiteDisturbance3", "siteDisturbance3", "Env", 8, h.SiteDisturbance3},
		{"Exposure1", "exposure1", "Env", 2, h.Exposure1},
		{"Exposure2", "exposure2", "Env", 2, h.Exposure2},
	}
}

func isSiteCodeProperty(property string) bool {
	for _, field := range SiteCodeHeaderFields(FS882Header{}) {
		if field.Property == property {
			return true
		}
	}
	return false
}

func SameSiteCode(before, after *string) bool {
	return (before == nil && after == nil) || (before != nil && after != nil && *before == *after)
}

func validateCustomSiteCodeText(name string, value *string, limit int) error {
	if err := sqlutil.ValidateSiteCodeText(name, value, limit); err != nil {
		return err
	}
	if value == nil {
		return nil
	}
	if strings.ContainsRune(*value, 0) {
		return fmt.Errorf("%s must contain valid Unicode without NUL bytes", name)
	}
	if strings.TrimSpace(*value) == "" {
		return fmt.Errorf("%s must be NULL or a nonempty string of at most %d characters", name, limit)
	}
	return nil
}

// canonicalCatalogueCode returns the canonical catalogue Item when value matches
// a selectable entry (exact match first, then case-insensitive / trimmed match
// mirroring LibraryCombobox resolution), or returns value unchanged so intentional
// custom/non-standard codes save verbatim.
func canonicalCatalogueCode(value string, exact map[string]bool, byFold map[string]string) string {
	if exact[value] {
		return value
	}
	if canonical, ok := byFold[strings.ToLower(value)]; ok {
		return canonical
	}
	if trimmed := strings.TrimSpace(value); trimmed != value {
		if canonical, ok := byFold[strings.ToLower(trimmed)]; ok {
			return canonical
		}
	}
	return value
}

func (s *PlotService) validateSiteCodeHeaderValues(h FS882Header, old *FS882Header) error {
	return s.validateSiteCodeHeaderValuesWithNormalize(h, old, true)
}

func (s *PlotService) validateSiteCodeHeaderValuesWithNormalize(h FS882Header, old *FS882Header, normalize bool) error {
	previous := SiteCodeHeaderFields(FS882Header{})
	if old != nil {
		previous = SiteCodeHeaderFields(*old)
	}
	var exact map[string]bool
	var byFold map[string]string
	for i, field := range SiteCodeHeaderFields(h) {
		if field.Value != nil && !utf8.ValidString(*field.Value) {
			return sqlutil.ValidateSiteCodeText(field.Name, field.Value, field.Maximum)
		}
		if old != nil && SameSiteCode(previous[i].Value, field.Value) {
			continue
		}
		if i < 3 {
			if err := sqlutil.ValidateSiteCodeText(field.Name, field.Value, field.Maximum); err != nil {
				return err
			}
			continue
		}
		if err := validateCustomSiteCodeText(field.Name, field.Value, field.Maximum); err != nil {
			return err
		}
		if field.Value == nil {
			continue
		}
		if exact == nil {
			rows, err := s.exposureChoices()
			if err != nil {
				return fmt.Errorf("%s requires a verified Exposure catalogue: %w", field.Name, err)
			}
			exact = make(map[string]bool)
			byFold = make(map[string]string)
			for _, row := range rows {
				if row.Selectable && row.Code != nil {
					code := *row.Code
					exact[code] = true
					lower := strings.ToLower(code)
					if _, exists := byFold[lower]; !exists {
						byFold[lower] = code
					}
				}
			}
		}
		if normalize {
			if canonical := canonicalCatalogueCode(*field.Value, exact, byFold); canonical != *field.Value {
				*field.Value = canonical
			}
		}
	}

	return nil
}

func CanonicalItemError(name, list, value string, membership map[string]bool) error {
	if !membership[value] {
		return fmt.Errorf("%s must be NULL or an exact canonical %s Item; %q is not listed", name, list, value)
	}
	return nil
}

func (s *PlotService) validateSiteCodeHeaderBeforeTransaction(db *sql.DB, project string, h FS882Header, mode headerSaveMode) error {
	if mode == headerCreate {
		return s.validateSiteCodeHeaderValuesWithNormalize(h, nil, false)
	}
	caps, err := HeaderCapabilities(db, project)
	if err != nil {
		return err
	}
	if !caps["plotNumber"] {
		return errors.New("project is missing verified Env/Admin identity columns")
	}
	old, err := ReadHeader(db, project, h.PlotNumber, caps)
	if errors.Is(err, sql.ErrNoRows) {
		old = nil
	} else if err != nil {
		return err
	}
	return s.validateSiteCodeHeaderValuesWithNormalize(h, old, false)
}

func (s *PlotService) validateSiteCodeRestoreValue(table, column string, value any) error {
	if table != "Env" {
		return nil
	}
	for _, field := range SiteCodeHeaderFields(FS882Header{}) {
		if column != field.Name {
			continue
		}
		if value == nil {
			return nil
		}
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s audit restore requires a nullable string", column)
		}
		h := FS882Header{}
		switch column {
		case "SiteDisturbance1":
			h.SiteDisturbance1 = &text
		case "SiteDisturbance2":
			h.SiteDisturbance2 = &text
		case "SiteDisturbance3":
			h.SiteDisturbance3 = &text
		case "Exposure1":
			h.Exposure1 = &text
		case "Exposure2":
			h.Exposure2 = &text
		}
		return s.validateSiteCodeHeaderValuesWithNormalize(h, nil, false)
	}
	return nil
}

func (s *PlotService) exposureChoices() ([]references.SiteCodeChoice, error) {
	if s.SiteCodesError != nil {
		return nil, s.SiteCodesError
	}
	if s.SiteCodes != nil {
		return s.SiteCodes.ListExposureChoices(s.OperationContext())
	}

	catalogue, err := references.NewSiteCodeService(s.Projects.Root)
	if err != nil {
		return nil, err
	}
	rows, readErr := catalogue.ListExposureChoices(s.OperationContext())
	return rows, errors.Join(readErr, catalogue.Close())
}
