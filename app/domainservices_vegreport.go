package main

import (
	"context"
	"errors"

	reportcorepkg "github.com/boostao/vpro/app/internal/reports/reportcore"
	vegreportpkg "github.com/boostao/vpro/app/internal/vegreport"
	vprocorepkg "github.com/boostao/vpro/app/internal/vprocore"
)

type QuickVegReportExportResult = vegreportpkg.QuickVegReportExportResult
type QuickSummaryVegetationRequest = vegreportpkg.QuickSummaryVegetationRequest
type QuickLongVegetationRequest = vegreportpkg.QuickLongVegetationRequest
type QuickLifeformReportRequest = vegreportpkg.QuickLifeformReportRequest
type HTMLReportResult = reportcorepkg.HTMLReportResult
type SpreadsheetAppPreference = vprocorepkg.SpreadsheetAppPreference

type SiteUnitExclusionRule = vegreportpkg.SiteUnitExclusionRule
type ExcludedSiteUnitInfo = vegreportpkg.ExcludedSiteUnitInfo
type RetainedSiteUnitInfo = vegreportpkg.RetainedSiteUnitInfo
type SiteUnitExclusionSummary = vegreportpkg.SiteUnitExclusionSummary
type HierarchyBreakpointOptions = vegreportpkg.HierarchyBreakpointOptions
type HierarchyBreakpointUnitMapping = vegreportpkg.HierarchyBreakpointUnitMapping
type HierarchyBreakpointBucket = vegreportpkg.HierarchyBreakpointBucket
type HierarchyBreakpointResolution = vegreportpkg.HierarchyBreakpointResolution
type HierarchyBreakpointRequest = vegreportpkg.HierarchyBreakpointRequest
type SiteUnitExclusionPreviewRequest = vegreportpkg.SiteUnitExclusionPreviewRequest
type SiteUnitExclusionPreview = vegreportpkg.SiteUnitExclusionPreview
type SummaryVegetationExclusionRequest = vegreportpkg.SummaryVegetationExclusionRequest
type SummaryVegetationExclusionPreview = vegreportpkg.SummaryVegetationExclusionPreview
type LongVegetationExclusionRequest = vegreportpkg.LongVegetationExclusionRequest
type LongVegetationExclusionPreview = vegreportpkg.LongVegetationExclusionPreview
type SummaryVegetationFieldListRequest = vegreportpkg.SummaryVegetationFieldListRequest
type LongVegetationProjectReadRequest = vegreportpkg.LongVegetationProjectReadRequest
type LongVegetationScopeRequest = vegreportpkg.LongVegetationScopeRequest
type LongVegetationSelectedUnitFieldsRequest = vegreportpkg.LongVegetationSelectedUnitFieldsRequest
type LongVegetationProjectUnitRequest = vegreportpkg.LongVegetationProjectUnitRequest
type LongVegetationProjectWorkbookReadRequest = vegreportpkg.LongVegetationProjectWorkbookReadRequest
type LongVegetationProjectWorkbookExportRequest = vegreportpkg.LongVegetationProjectWorkbookExportRequest
type LongVegetationTabPreferencesBundle = vegreportpkg.LongVegetationTabPreferencesBundle
type LongVegetationTabPreferencesSaveRequest = vegreportpkg.LongVegetationTabPreferencesSaveRequest

type VegetationReportService struct {
	runtime                        *runtimeShutdownTracker
	contexts                       *ContextService
	summary                        *vegreportpkg.SummaryVegetationService
	summaryEnvironment             *vegreportpkg.SummaryVegetationEnvironmentalService
	summaryEnvironmentLifeform     *vegreportpkg.SummaryVegetationEnvironmentalLifeformService
	summaryWorkbook                *vegreportpkg.SummaryVegetationWorkbookService
	summaryPreferences             *vegreportpkg.SummaryVegetationPreferencesService
	summaryQualityPreferences      *vegreportpkg.SummaryVegetationQualityPreferencesService
	summaryPresentationPreferences *vegreportpkg.SummaryVegetationPresentationPreferencesService
	summaryFieldList               *vegreportpkg.SummaryVegetationFieldListService
	longPreferences                *vegreportpkg.LongVegetationAllPreferencesService
	longSelectedUnitSelection      *vegreportpkg.LongVegetationSelectedUnitSelectionService
	longReportScope                *vegreportpkg.LongVegetationReportScopeService
	longProjectWorkbook            *vegreportpkg.LongVegetationProjectWorkbookService
	vegetationWorkbook             *vegreportpkg.VegetationWorkbookService
	lifeformSummary                *vegreportpkg.LifeformSummaryService
	lifeformWorkbook               *vegreportpkg.LifeformWorkbookService
	speciesAttributeSummary        *vegreportpkg.SpeciesAttributeSummaryService
}

func (s *VegetationReportService) acquire() (*VegetationReportService, func()) {
	if s == nil || s.runtime == nil {
		return s, noopRelease
	}
	snap, release := s.runtime.acquire()
	if snap == nil {
		release()
		return nil, noopRelease
	}
	return snap.vegReport, release
}

func buildVegetationReportService(contexts *ContextService) (VegetationReportService, error) {
	core := unwrapContextService(contexts)
	summary, err := vegreportpkg.NewSummaryVegetationService(core)
	if err != nil {
		return VegetationReportService{}, err
	}
	summaryEnvironment, err := vegreportpkg.NewSummaryVegetationEnvironmentalService(summary)
	if err != nil {
		return VegetationReportService{}, err
	}
	summaryEnvironmentLifeform, err := vegreportpkg.NewSummaryVegetationEnvironmentalLifeformService(summaryEnvironment)
	if err != nil {
		return VegetationReportService{}, err
	}
	summaryWorkbook, err := vegreportpkg.NewSummaryVegetationWorkbookService(summaryEnvironmentLifeform)
	if err != nil {
		return VegetationReportService{}, err
	}
	lifeformSummary, err := vegreportpkg.NewLifeformSummaryService(core)
	if err != nil {
		return VegetationReportService{}, err
	}
	lifeformWorkbook, err := vegreportpkg.NewLifeformWorkbookService(core)
	if err != nil {
		return VegetationReportService{}, err
	}
	speciesAttributeSummary, err := vegreportpkg.NewSpeciesAttributeSummaryService(core)
	if err != nil {
		return VegetationReportService{}, err
	}
	vegetationWorkbook, err := vegreportpkg.NewVegetationWorkbookService(core)
	if err != nil {
		return VegetationReportService{}, err
	}
	return VegetationReportService{
		contexts:                       contexts,
		summary:                        summary,
		summaryEnvironment:             summaryEnvironment,
		summaryEnvironmentLifeform:     summaryEnvironmentLifeform,
		summaryWorkbook:                summaryWorkbook,
		summaryPreferences:             vegreportpkg.NewSummaryVegetationPreferencesService(core),
		summaryQualityPreferences:      vegreportpkg.NewSummaryVegetationQualityPreferencesService(core),
		summaryPresentationPreferences: vegreportpkg.NewSummaryVegetationPresentationPreferencesService(core),
		summaryFieldList:               vegreportpkg.NewSummaryVegetationFieldListService(core),
		longPreferences:                vegreportpkg.NewLongVegetationAllPreferencesService(core),
		longSelectedUnitSelection:      vegreportpkg.NewLongVegetationSelectedUnitSelectionService(core),
		longReportScope:                vegreportpkg.NewLongVegetationReportScopeService(core),
		longProjectWorkbook:            vegreportpkg.NewLongVegetationProjectWorkbookService(core),
		vegetationWorkbook:             vegetationWorkbook,
		lifeformSummary:                lifeformSummary,
		lifeformWorkbook:               lifeformWorkbook,
		speciesAttributeSummary:        speciesAttributeSummary,
	}, nil
}

// Summary Vegetation report & workbook delegates

func (s *VegetationReportService) PreviewSummaryVegetation(ctx context.Context, contextID string, average, display int) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.Preview(ctx, contextID, average, display)
}

func (s *VegetationReportService) PreviewSummaryVegetationClass(ctx context.Context, contextID string, average, display, showClass int) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.PreviewClass(ctx, contextID, average, display, showClass)
}

func (s *VegetationReportService) PreviewSummaryVegetationGrouped(ctx context.Context, contextID string, average, groupAndOrder int) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.PreviewGrouped(ctx, contextID, average, groupAndOrder)
}

func (s *VegetationReportService) PreviewSummaryVegetationGroupedDisplay(ctx context.Context, contextID string, average, groupAndOrder, display, showClass int) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.PreviewGroupedDisplay(ctx, contextID, average, groupAndOrder, display, showClass)
}

func (s *VegetationReportService) PreviewSummaryVegetationWithPreferences(ctx context.Context, contextID string) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.PreviewWithPreferences(ctx, contextID)
}

func (s *VegetationReportService) PreviewSummaryVegetationConfigured(ctx context.Context, contextID, requestJSON string) (SummaryVegetationPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summary == nil {
		return SummaryVegetationPreview{}, errors.New("summary vegetation service is unavailable")
	}
	return s.summary.PreviewConfigured(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) PreviewSummaryVegetationEnvironmental(ctx context.Context, contextID string, average, display, showClass int) (*SummaryVegetationEnvironmentalPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryEnvironment == nil {
		return nil, errors.New("summary vegetation environmental service is unavailable")
	}
	return s.summaryEnvironment.PreviewEnvironmental(ctx, contextID, average, display, showClass)
}

func (s *VegetationReportService) PreviewSummaryVegetationEnvironmentalNumeric(ctx context.Context, contextID string, average, display, showClass int) (*SummaryVegetationEnvironmentalNumericPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryEnvironment == nil {
		return nil, errors.New("summary vegetation environmental service is unavailable")
	}
	return s.summaryEnvironment.PreviewEnvironmentalNumeric(ctx, contextID, average, display, showClass)
}

func (s *VegetationReportService) PreviewSummaryVegetationEnvironmentalLifeform(ctx context.Context, contextID string, average, display, showClass int) (*SummaryVegetationEnvironmentalLifeformPreview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryEnvironmentLifeform == nil {
		return nil, errors.New("summary vegetation environmental lifeform service is unavailable")
	}
	return s.summaryEnvironmentLifeform.PreviewEnvironmentalLifeform(ctx, contextID, average, display, showClass)
}

func (s *VegetationReportService) GetSummaryVegetationWorkbookReview(ctx context.Context, contextID, requestJSON string) (*SummaryVegetationWorkbookReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryWorkbook == nil {
		return nil, errors.New("summary vegetation workbook service is unavailable")
	}
	return s.summaryWorkbook.GetReview(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetSummaryVegetationWorkbookReviewFromPreferences(ctx context.Context, contextID string) (*SummaryVegetationWorkbookReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryWorkbook == nil {
		return nil, errors.New("summary vegetation workbook service is unavailable")
	}
	return s.summaryWorkbook.GetReviewFromPreferences(ctx, contextID)
}

func (s *VegetationReportService) ExportReviewedSummaryVegetationWorkbook(ctx context.Context, contextID, requestJSON string) (*VegetationWorkbookOutcome, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryWorkbook == nil {
		return nil, errors.New("summary vegetation workbook service is unavailable")
	}
	return s.summaryWorkbook.ExportReviewed(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetSummaryVegetationPreferences(ctx context.Context, contextID string) (*SummaryVegetationPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryPreferences == nil {
		return nil, errors.New("summary vegetation preferences service is unavailable")
	}
	return s.summaryPreferences.GetSummaryVegetationPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveSummaryVegetationPreferences(ctx context.Context, contextID, requestJSON string) *SummaryVegetationPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryPreferences == nil {
		return &SummaryVegetationPreferencesOutcome{ContextID: contextID, ErrorMessage: "summary vegetation preferences service is unavailable"}
	}
	return s.summaryPreferences.SaveSummaryVegetationPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetSummaryVegetationQualityPreferences(ctx context.Context, contextID string) (*SummaryVegetationQualityPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryQualityPreferences == nil {
		return nil, errors.New("summary vegetation quality preferences service is unavailable")
	}
	return s.summaryQualityPreferences.GetSummaryVegetationQualityPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveSummaryVegetationQualityPreferences(ctx context.Context, contextID, requestJSON string) *SummaryVegetationQualityPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryQualityPreferences == nil {
		return &SummaryVegetationQualityPreferencesOutcome{ContextID: contextID, ErrorMessage: "summary vegetation quality preferences service is unavailable"}
	}
	return s.summaryQualityPreferences.SaveSummaryVegetationQualityPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetSummaryVegetationPresentationPreferences(ctx context.Context, contextID string) (*SummaryVegetationPresentationPreferencesReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryPresentationPreferences == nil {
		return nil, errors.New("summary vegetation presentation preferences service is unavailable")
	}
	return s.summaryPresentationPreferences.GetSummaryVegetationPresentationPreferences(ctx, contextID)
}

func (s *VegetationReportService) SaveSummaryVegetationPresentationPreferences(ctx context.Context, contextID, requestJSON string) *SummaryVegetationPresentationPreferencesOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryPresentationPreferences == nil {
		return &SummaryVegetationPresentationPreferencesOutcome{ContextID: contextID, ErrorMessage: "summary vegetation presentation preferences service is unavailable"}
	}
	return s.summaryPresentationPreferences.SaveSummaryVegetationPresentationPreferences(ctx, contextID, requestJSON)
}

func (s *VegetationReportService) GetSummaryVegetationFieldList(ctx context.Context, contextID string) (*SummaryVegetationFieldListReview, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryFieldList == nil {
		return nil, errors.New("summary vegetation field list service is unavailable")
	}
	return s.summaryFieldList.GetSummaryVegetationFieldList(ctx, contextID)
}

func (s *VegetationReportService) GetSummaryVegetationFieldListIndex(ctx context.Context, contextID string) (*SummaryVegetationFieldListSelection, error) {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryFieldList == nil {
		return nil, errors.New("summary vegetation field list service is unavailable")
	}
	return s.summaryFieldList.GetSummaryVegetationFieldListIndex(ctx, contextID)
}

func (s *VegetationReportService) SaveSummaryVegetationFieldList(ctx context.Context, contextID string, request SummaryVegetationFieldListRequest) *SummaryVegetationFieldListOutcome {
	s, release := s.acquire()
	defer release()
	if s == nil || s.summaryFieldList == nil {
		return &SummaryVegetationFieldListOutcome{ContextID: contextID, ErrorMessage: "summary vegetation field list service is unavailable"}
	}
	raw, err := marshalTypedRPCRequest(request)
	if err != nil {
		return &SummaryVegetationFieldListOutcome{ContextID: contextID, RequestID: request.RequestID, ErrorMessage: err.Error()}
	}
	return s.summaryFieldList.SaveSummaryVegetationFieldList(ctx, contextID, raw)
}
