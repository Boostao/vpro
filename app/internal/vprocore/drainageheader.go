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

func soilDrainageHeaderField(h FS882Header) BecHeaderField {
	return BecHeaderField{"SoilDrainage", "soilDrainage", "Env", 5, h.SoilDrainage}
}

func (s *PlotService) DrainageChoices() ([]references.ParentCodeChoice, error) {
	if s.ParentCodesError != nil {
		return nil, s.ParentCodesError
	}
	if s.ParentCodes != nil {
		return s.ParentCodes.ListChoices(s.OperationContext(), "SoilDrainage")
	}
	catalogue, err := references.NewParentCodeService(s.Projects.Root)
	if err != nil {
		return nil, err
	}
	rows, readErr := catalogue.ListChoices(s.OperationContext(), "SoilDrainage")
	return rows, errors.Join(readErr, catalogue.Close())
}

func (s *PlotService) validateSoilDrainageHeaderValues(h FS882Header, old *FS882Header) error {
	return s.validateSoilDrainageHeaderValuesWithNormalize(h, old, true)
}

func (s *PlotService) validateSoilDrainageHeaderValuesWithNormalize(h FS882Header, old *FS882Header, normalize bool) error {
	field := soilDrainageHeaderField(h)
	if field.Value != nil && !utf8.ValidString(*field.Value) {
		return sqlutil.ValidateSiteCodeText(field.Name, field.Value, field.Maximum)
	}
	if old != nil && SameSiteCode(h.SoilDrainage, old.SoilDrainage) {
		return nil
	}
	if err := validateCustomSiteCodeText(field.Name, field.Value, field.Maximum); err != nil {
		return err
	}
	if field.Value == nil {
		return nil
	}
	rows, err := s.DrainageChoices()
	if err != nil {
		return fmt.Errorf("SoilDrainage requires a verified SoilDrainage catalogue: %w", err)
	}
	exact := make(map[string]bool)
	byFold := make(map[string]string)
	for _, row := range rows {
		if row.ListName != nil && *row.ListName == "SoilDrainage" && row.Selectable && row.Code != nil {
			code := *row.Code
			exact[code] = true
			lower := strings.ToLower(code)
			if _, exists := byFold[lower]; !exists {
				byFold[lower] = code
			}
		}
	}
	if normalize {
		if canonical := canonicalCatalogueCode(*field.Value, exact, byFold); canonical != *field.Value {
			*field.Value = canonical
		}
	}
	return nil
}

func (s *PlotService) validateSoilDrainageBeforeTransaction(db *sql.DB, project string, h FS882Header, mode headerSaveMode) error {
	return validateCodeHeaderBeforeTransaction(db, project, h, mode, func(next FS882Header, old *FS882Header) error {
		return s.validateSoilDrainageHeaderValuesWithNormalize(next, old, false)
	})
}

func (s *PlotService) validateSoilDrainageRestoreValue(table, column string, value any) error {
	if table != "Env" || column != "SoilDrainage" || value == nil {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return errors.New("SoilDrainage audit restore requires nullable text")
	}
	return s.validateSoilDrainageHeaderValuesWithNormalize(FS882Header{SoilDrainage: &text}, nil, false)
}
