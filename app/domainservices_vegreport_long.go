package main

import (
	"context"
	"errors"

	vegreportpkg "github.com/boostao/vpro/app/internal/vegreport"
)

// Long Vegetation report, preferences, scope & workbook delegates

func (s *VegetationReportService) GetLongVegetationOptions(ctx context.Context, contextID string) (LongVegetationOptions, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return LongVegetationOptions{}, errors.New("vegetation report context is unavailable")
	}
	return s.contexts.GetLongVegetationOptions(ctx, contextID)
}

func (s *VegetationReportService) PreviewLongVegetation(ctx context.Context, contextID string) (LongVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return LongVegetationPreview{}, errors.New("vegetation report context is unavailable")
	}
	return s.contexts.PreviewLongVegetation(ctx, contextID)
}

func (s *VegetationReportService) GetLongVegetationTabPreferences(ctx context.Context, contextID string) (*LongVegetationTabPreferencesBundle, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil {
		return nil, errors.New("long vegetation preferences service is unavailable")
	}
	return s.longPreferences.GetAll(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationTabPreferences(ctx context.Context, contextID string, request LongVegetationTabPreferencesSaveRequest) *LongVegetationPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil {
		return &LongVegetationPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation preferences service is unavailable"}
	}
	return s.longPreferences.SaveTab(ctx, contextID, request)
}

func (s *VegetationReportService) GetLongVegetationPreferences(ctx context.Context, contextID string) (*LongVegetationPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Title == nil {
		return nil, errors.New("long vegetation preferences service is unavailable")
	}
	return s.longPreferences.Title.GetLongVegetationPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Title == nil {
		return &LongVegetationPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation preferences service is unavailable"}
	}
	return s.longPreferences.Title.SaveLongVegetationPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationStatisticsPreferences(ctx context.Context, contextID string) (*LongVegetationStatisticsPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Statistics == nil {
		return nil, errors.New("long vegetation statistics preferences service is unavailable")
	}
	return s.longPreferences.Statistics.GetLongVegetationStatisticsPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationStatisticsPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationStatisticsPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Statistics == nil {
		return &LongVegetationStatisticsPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation statistics preferences service is unavailable"}
	}
	return s.longPreferences.Statistics.SaveLongVegetationStatisticsPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationSwitchPreferences(ctx context.Context, contextID string) (*LongVegetationSwitchPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Switch == nil {
		return nil, errors.New("long vegetation switch preferences service is unavailable")
	}
	return s.longPreferences.Switch.GetLongVegetationSwitchPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationSwitchPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationSwitchPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Switch == nil {
		return &LongVegetationSwitchPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation switch preferences service is unavailable"}
	}
	return s.longPreferences.Switch.SaveLongVegetationSwitchPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationThresholdPreferences(ctx context.Context, contextID string) (*LongVegetationThresholdPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Threshold == nil {
		return nil, errors.New("long vegetation threshold preferences service is unavailable")
	}
	return s.longPreferences.Threshold.GetLongVegetationThresholdPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationThresholdPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationThresholdPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Threshold == nil {
		return &LongVegetationThresholdPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation threshold preferences service is unavailable"}
	}
	return s.longPreferences.Threshold.SaveLongVegetationThresholdPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationGroupPreferences(ctx context.Context, contextID string) (*LongVegetationGroupPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Group == nil {
		return nil, errors.New("long vegetation group preferences service is unavailable")
	}
	return s.longPreferences.Group.GetLongVegetationGroupPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationGroupPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationGroupPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Group == nil {
		return &LongVegetationGroupPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation group preferences service is unavailable"}
	}
	return s.longPreferences.Group.SaveLongVegetationGroupPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationQualityNullPreferences(ctx context.Context, contextID string) (*LongVegetationQualityNullPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.QualityNull == nil {
		return nil, errors.New("long vegetation quality null preferences service is unavailable")
	}
	return s.longPreferences.QualityNull.GetLongVegetationQualityNullPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationQualityNullPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationQualityNullPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.QualityNull == nil {
		return &LongVegetationQualityNullPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation quality null preferences service is unavailable"}
	}
	return s.longPreferences.QualityNull.SaveLongVegetationQualityNullPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationQualityMinimumPreferences(ctx context.Context, contextID string) (*LongVegetationQualityMinimumPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.QualityMin == nil {
		return nil, errors.New("long vegetation quality minimum preferences service is unavailable")
	}
	return s.longPreferences.QualityMin.GetLongVegetationQualityMinimumPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationQualityMinimumPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationQualityMinimumPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.QualityMin == nil {
		return &LongVegetationQualityMinimumPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation quality minimum preferences service is unavailable"}
	}
	return s.longPreferences.QualityMin.SaveLongVegetationQualityMinimumPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationNamingPreferences(ctx context.Context, contextID string) (*LongVegetationNamingPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Naming == nil {
		return nil, errors.New("long vegetation naming preferences service is unavailable")
	}
	return s.longPreferences.Naming.GetLongVegetationNamingPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationNamingPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationNamingPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Naming == nil {
		return &LongVegetationNamingPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation naming preferences service is unavailable"}
	}
	return s.longPreferences.Naming.SaveLongVegetationNamingPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationSelectedFieldPreferences(ctx context.Context, contextID string) (*LongVegetationSelectedFieldPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.SelectedField == nil {
		return nil, errors.New("long vegetation selected field preferences service is unavailable")
	}
	return s.longPreferences.SelectedField.GetLongVegetationSelectedFieldPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationSelectedFieldPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationSelectedFieldPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.SelectedField == nil {
		return &LongVegetationSelectedFieldPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation selected field preferences service is unavailable"}
	}
	return s.longPreferences.SelectedField.SaveLongVegetationSelectedFieldPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationEnforcementPreferences(ctx context.Context, contextID string) (*LongVegetationEnforcementPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Enforcement == nil {
		return nil, errors.New("long vegetation enforcement preferences service is unavailable")
	}
	return s.longPreferences.Enforcement.GetLongVegetationEnforcementPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationEnforcementPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationEnforcementPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Enforcement == nil {
		return &LongVegetationEnforcementPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation enforcement preferences service is unavailable"}
	}
	return s.longPreferences.Enforcement.SaveLongVegetationEnforcementPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetLongVegetationUnitPreferences(ctx context.Context, contextID string) (*LongVegetationUnitPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Unit == nil {
		return nil, errors.New("long vegetation unit preferences service is unavailable")
	}
	return s.longPreferences.Unit.GetLongVegetationUnitPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveLongVegetationUnitPreferences(ctx context.Context, contextID, requestJSON string) *LongVegetationUnitPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longPreferences == nil || s.longPreferences.Unit == nil {
		return &LongVegetationUnitPreferencesOutcome{ContextID: contextID, ErrorMessage: "long vegetation unit preferences service is unavailable"}
	}
	return s.longPreferences.Unit.SaveLongVegetationUnitPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) BuildLongVegetationSelectedUnitSelection(ctx context.Context, contextID, revision string) (*LongVegetationSelectedUnitSelection, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longSelectedUnitSelection == nil {
		return nil, errors.New("long vegetation selected unit selection service is unavailable")
	}
	return s.longSelectedUnitSelection.BuildLongVegetationSelectedUnitSelection(ctx, contextID, revision)
}

func (s *VegetationReportService) GetLongVegetationSelectedUnitSelection(ctx context.Context, contextID string) (*LongVegetationSelectedUnitSelection, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longSelectedUnitSelection == nil {
		return nil, errors.New("long vegetation selected unit selection service is unavailable")
	}
	return s.longSelectedUnitSelection.GetLongVegetationSelectedUnitSelection(ctx, contextID)
}

func (s *VegetationReportService) SetLongVegetationSelectedUnitFields(ctx context.Context, contextID, requestJSON string) (*LongVegetationSelectedUnitSelection, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longSelectedUnitSelection == nil {
		return nil, errors.New("long vegetation selected unit selection service is unavailable")
	}
	return s.longSelectedUnitSelection.SetLongVegetationSelectedUnitFields(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) BuildLongVegetationProjectScope(ctx context.Context, contextID, revision string) (*LongVegetationReportScope, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return nil, errors.New("long vegetation report scope service is unavailable")
	}
	return s.longReportScope.BuildLongVegetationProjectScope(ctx, contextID, revision)
}

func (s *VegetationReportService) GetLongVegetationProjectFieldDefinitions(ctx context.Context, contextID string) (*LongVegetationProjectFieldDefinitions, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return nil, errors.New("long vegetation report scope service is unavailable")
	}
	return s.longReportScope.GetLongVegetationProjectFieldDefinitions(ctx, contextID)
}

func (s *VegetationReportService) GetLongVegetationProjectOptions(ctx context.Context, contextID string, request LongVegetationProjectReadRequest) (LongVegetationProjectOptions, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return LongVegetationProjectOptions{}, errors.New("long vegetation report scope service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return LongVegetationProjectOptions{}, err
	}
	return s.longReportScope.GetLongVegetationProjectOptions(ctx, contextID, raw)
}

func (s *VegetationReportService) GetLongVegetationProjectUnitPreferences(ctx context.Context, contextID string, request LongVegetationProjectReadRequest) (LongVegetationProjectUnitPreferences, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return LongVegetationProjectUnitPreferences{}, errors.New("long vegetation report scope service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return LongVegetationProjectUnitPreferences{}, err
	}
	return s.longReportScope.GetLongVegetationProjectUnitPreferences(ctx, contextID, raw)
}

func (s *VegetationReportService) GetLongVegetationReportScope(ctx context.Context, contextID string) (*LongVegetationReportScope, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return nil, errors.New("long vegetation report scope service is unavailable")
	}
	return s.longReportScope.GetLongVegetationReportScope(ctx, contextID)
}

func (s *VegetationReportService) PreviewLongVegetationProject(ctx context.Context, contextID string, request LongVegetationProjectReadRequest) (LongVegetationProjectPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return LongVegetationProjectPreview{}, errors.New("long vegetation report scope service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return LongVegetationProjectPreview{}, err
	}
	return s.longReportScope.PreviewLongVegetationProject(ctx, contextID, raw)
}

func (s *VegetationReportService) SaveLongVegetationProjectUnits(ctx context.Context, contextID string, request LongVegetationProjectUnitRequest) LongVegetationProjectUnitOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return LongVegetationProjectUnitOutcome{
			Outcome: LongVegetationUnitPreferencesOutcome{
				ContextID:    contextID,
				ErrorMessage: "long vegetation report scope service is unavailable",
			},
		}
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return LongVegetationProjectUnitOutcome{
			Revision: request.Revision,
			Outcome: LongVegetationUnitPreferencesOutcome{
				ContextID:    contextID,
				ErrorMessage: err.Error(),
			},
		}
	}
	return s.longReportScope.SaveLongVegetationProjectUnits(ctx, contextID, raw)
}

func (s *VegetationReportService) SetLongVegetationProjectFields(ctx context.Context, contextID string, request LongVegetationSelectedUnitFieldsRequest) (*LongVegetationReportScope, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return nil, errors.New("long vegetation report scope service is unavailable")
	}
	if request.Fields == nil {
		request.Fields = []string{}
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return nil, err
	}
	return s.longReportScope.SetLongVegetationProjectFields(ctx, contextID, raw)
}

func (s *VegetationReportService) SetLongVegetationReportScope(ctx context.Context, contextID string, request LongVegetationScopeRequest) (*LongVegetationReportScope, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longReportScope == nil {
		return nil, errors.New("long vegetation report scope service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return nil, err
	}
	return s.longReportScope.SetLongVegetationReportScope(ctx, contextID, raw)
}

func (s *VegetationReportService) GetLongVegetationProjectWorkbookReview(ctx context.Context, contextID string, request LongVegetationProjectWorkbookReadRequest) (*LongVegetationProjectWorkbookReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longProjectWorkbook == nil {
		return nil, errors.New("long vegetation project workbook service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return nil, err
	}
	return s.longProjectWorkbook.GetReview(ctx, contextID, raw)
}

func (s *VegetationReportService) ExportReviewedLongVegetationProjectWorkbook(ctx context.Context, contextID string, request LongVegetationProjectWorkbookExportRequest) (*VegetationWorkbookOutcome, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.longProjectWorkbook == nil {
		return nil, errors.New("long vegetation project workbook service is unavailable")
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return nil, err
	}
	return s.longProjectWorkbook.ExportReviewed(ctx, contextID, raw)
}

func (s *VegetationReportService) GetVegetationWorkbookReview(ctx context.Context, contextID, requestJSON string) (*VegetationWorkbookReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.vegetationWorkbook == nil {
		return nil, errors.New("vegetation workbook service is unavailable")
	}
	return s.vegetationWorkbook.GetReview(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) ExportReviewedVegetationWorkbook(ctx context.Context, contextID, requestJSON string) (*VegetationWorkbookOutcome, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.vegetationWorkbook == nil {
		return nil, errors.New("vegetation workbook service is unavailable")
	}
	return s.vegetationWorkbook.ExportReviewed(ctx, contextID, requestJSON)
}

// Lifeform & Species Attribute Summary delegates

func (s *VegetationReportService) PreviewLifeformSummary(ctx context.Context, contextID string) (LifeformSummaryPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.lifeformSummary == nil {
		return LifeformSummaryPreview{}, errors.New("lifeform summary service is unavailable")
	}
	return s.lifeformSummary.Preview(ctx, contextID)
}

func (s *VegetationReportService) PreviewLifeformSummaryWithHierarchyBreakpoints(ctx context.Context, contextID, breakpointPolicy string) (LifeformSummaryPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.lifeformSummary == nil {
		return LifeformSummaryPreview{}, errors.New("lifeform summary service is unavailable")
	}
	return s.lifeformSummary.PreviewWithHierarchyBreakpoints(ctx, contextID, breakpointPolicy)
}

func (s *VegetationReportService) GetLifeformWorkbookReview(ctx context.Context, contextID, requestJSON string) (*LifeformWorkbookReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.lifeformWorkbook == nil {
		return nil, errors.New("lifeform workbook service is unavailable")
	}
	return s.lifeformWorkbook.GetReview(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) ExportReviewedLifeformWorkbook(ctx context.Context, contextID, requestJSON string) (*LifeformWorkbookOutcome, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.lifeformWorkbook == nil {
		return nil, errors.New("lifeform workbook service is unavailable")
	}
	return s.lifeformWorkbook.ExportReviewed(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) PreviewSpeciesAttributeSummary(ctx context.Context, contextID string) (SpeciesAttributeSummaryPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.speciesAttributeSummary == nil {
		return SpeciesAttributeSummaryPreview{}, errors.New("species attribute summary service is unavailable")
	}
	return s.speciesAttributeSummary.Preview(ctx, contextID)
}

func (s *VegetationReportService) PreviewSpeciesAttributeSummaryWithHierarchyBreakpoints(ctx context.Context, contextID, breakpointPolicy string) (SpeciesAttributeSummaryPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.speciesAttributeSummary == nil {
		return SpeciesAttributeSummaryPreview{}, errors.New("species attribute summary service is unavailable")
	}
	return s.speciesAttributeSummary.PreviewWithHierarchyBreakpoints(ctx, contextID, breakpointPolicy)
}

// SiteUnit Exclusion Filters (.support, .poor, .nudum) & Dynamic Hierarchy Breakpoint (~) delegates

func (s *VegetationReportService) GetDefaultSiteUnitExclusions() []string {
	return vegreportpkg.DefaultSiteUnitExclusionPatterns()
}

func (s *VegetationReportService) PreviewSiteUnitExclusions(ctx context.Context, contextID string, request SiteUnitExclusionPreviewRequest) (*SiteUnitExclusionPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.PreviewSiteUnitExclusions(ctx, unwrapContextService(s.contexts), contextID, request)
}

func (s *VegetationReportService) ResolveHierarchyBreakpointUnits(ctx context.Context, contextID string, request HierarchyBreakpointRequest) (*HierarchyBreakpointResolution, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.ResolveHierarchyBreakpointUnits(ctx, unwrapContextService(s.contexts), contextID, request)
}

func (s *VegetationReportService) PreviewSummaryVegetationWithExclusions(ctx context.Context, contextID string, request SummaryVegetationExclusionRequest) (*SummaryVegetationExclusionPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.PreviewSummaryVegetationWithExclusions(ctx, unwrapContextService(s.contexts), contextID, request)
}

func (s *VegetationReportService) PreviewLongVegetationWithExclusions(ctx context.Context, contextID string, request LongVegetationExclusionRequest) (*LongVegetationExclusionPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.PreviewLongVegetationWithExclusions(ctx, unwrapContextService(s.contexts), contextID, request)
}

// Streamlined one-step QuickRun, Quarto-style HTML display & Spreadsheet Launcher delegates

func (s *VegetationReportService) QuickRunSummaryVegetationWorkbook(ctx context.Context, contextID string, request QuickSummaryVegetationRequest) (*QuickVegReportExportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryWorkbook == nil {
		return nil, errors.New("summary vegetation workbook service is unavailable")
	}
	return s.summaryWorkbook.QuickExportWorkbook(ctx, contextID, request)
}

func (s *VegetationReportService) RenderSummaryVegetationHTMLReport(ctx context.Context, contextID string, request QuickSummaryVegetationRequest) (*HTMLReportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return nil, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.RenderHTMLReport(ctx, contextID, request)
}

func (s *VegetationReportService) QuickRunLongVegetationWorkbook(ctx context.Context, contextID string, request QuickLongVegetationRequest) (*QuickVegReportExportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.QuickExportLongVegetationWorkbook(unwrapContextService(s.contexts), ctx, contextID, request)
}

func (s *VegetationReportService) RenderLongVegetationHTMLReport(ctx context.Context, contextID string, request QuickLongVegetationRequest) (*HTMLReportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.RenderLongVegetationHTMLReport(unwrapContextService(s.contexts), ctx, contextID, request)
}

func (s *VegetationReportService) QuickRunLifeformWorkbook(ctx context.Context, contextID string, request QuickLifeformReportRequest) (*QuickVegReportExportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.QuickExportLifeformWorkbook(unwrapContextService(s.contexts), ctx, contextID, request)
}

func (s *VegetationReportService) RenderLifeformHTMLReport(ctx context.Context, contextID string, request QuickLifeformReportRequest) (*HTMLReportResult, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.contexts == nil {
		return nil, errors.New("vegetation report context is unavailable")
	}
	return vegreportpkg.RenderLifeformHTMLReport(unwrapContextService(s.contexts), ctx, contextID, request)
}

func (s *VegetationReportService) GetSpreadsheetAppPreference(ctx context.Context, contextID string) (SpreadsheetAppPreference, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || unwrapContextService(s.contexts) == nil {
		return SpreadsheetAppPreference{}, errors.New("vegetation report context is unavailable")
	}
	return unwrapContextService(s.contexts).GetSpreadsheetAppPreference(ctx, contextID)
}

func (s *VegetationReportService) SetSpreadsheetAppPreference(ctx context.Context, contextID string, pref SpreadsheetAppPreference) (SpreadsheetAppPreference, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || unwrapContextService(s.contexts) == nil {
		return SpreadsheetAppPreference{}, errors.New("vegetation report context is unavailable")
	}
	return unwrapContextService(s.contexts).SetSpreadsheetAppPreference(ctx, contextID, pref)
}

func (s *VegetationReportService) OpenReportInSpreadsheet(ctx context.Context, contextID, filePath string) error {
	s, release := s.acquire()
	defer release()
	if s == nil || unwrapContextService(s.contexts) == nil {
		return errors.New("vegetation report context is unavailable")
	}
	return unwrapContextService(s.contexts).OpenReportInSpreadsheet(ctx, contextID, filePath)
}
