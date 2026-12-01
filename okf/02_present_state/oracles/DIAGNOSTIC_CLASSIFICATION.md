---
title: "Diagnostic Classification Boundary Oracle"
status: active
type: oracle
verified_at: "2026-12-01"
---

# Diagnostic calculation boundary

The source is `../VPRO_ACCESS/VPro64_forAI/Modules/V7mdlDiagnostic.txt` and the active caller is `Modules/V7mdlReportsShortVeg.txt`.

`V7mdlReportsShortVeg.CreateDiagnostic` (2366–2445) copies break-code plot memberships into `USysSuTableDynamic_SU`, calls `V7mdlDiagnostic.MakeDiagnosticData("SuTable")`, and creates `MyRS5` separately for each `USysBreakTable.Reference` (2401–2416). `MakeDiagnosticData` (193–265) unpivots non-null Cover1–7, sums cover by plot/species (optionally through `LumpVegData`), counts SU plots, then aggregates per reference/unit/species into `MyRS4`. `MyRS5` pivots those results by SiteUnit, yielding one row per species and cells `DiagnosticPresenceClass(nCover / FirstOfnPlots) & ' - ' & SignifClass(TotalCover / denominator)`. The denominator is `FirstOfnPlots` if `AverageType = 1`, otherwise `nCover`. The presence helper (275–301) emits 1–5 for values from zero through one; `SignifClass` in `V7mdlValueConversions` emits `+` or 1–9 for its valid interval. The crosstab has no explicit `PIVOT ... IN` ordering: callers must retain their observed field order rather than infer site-unit order. The report caller skips crosstabs with fewer than three fields (species plus at least two units).

`vpro_classify_diagnostic_codes()` (`r/R/utils_domain.R`, paired with workspace-level `vpro_diagnostics()` in `r/R/diagnostics.R`) translates `V7mdlDiagnostic.Diagnostic` lines 91–169 for one row of already-formatted, ordered unit cells. It selects the first field with the maximum presence, interprets the final `+` as numeric zero (VBA `Val("+")`), counts near-maximum presence/significance with strict `>`, and assembles categories in source order. It returns missing unit/diagnosis when Access would write no row. For valid presence classes 1–5, `ic` is unreachable: with maximum 2, every other non-null class is 1 or 2 and therefore counts as near-maximum; with maximum 3 or greater, unique near-maximum sets `d`. The `d, cd` and `d, c` combinations are possible and retained.

## Disposable Access comparison (23 September 2026)

The retained [oracle TSV](../../../r/data-raw/oracle/diagnostic-classification-oracle.tsv) records ten species rows in a deliberately ordered, three-unit `MyRS5` table (`UnitB`, `UnitA`, `UnitC`) plus the rows produced by the **original** `V7mdlDiagnostic.Diagnostic` procedure. [The probe module](../../../r/data-raw/oracle/modDiagnosticClassificationProbe.bas) and [runner](../../../r/data-raw/oracle/run-diagnostic-classification-probe.ps1) reproduce the test on a fresh full-directory copy of `VPro64`; the original front end's SHA-256 remained `01481B94569C7172F32A812E65365F78CEA5E440DD63220D91A37DADE5778423` before and after. The fixtures cover `d, cd`, `d, c`, `dd`, `c`, `d`, tied maximum presence with first-field selection, missing first/all cells, and no-diagnosis cases including the `ic` condition. Access emitted seven rows and omitted three; `vpro_classify_diagnostic_codes()` agreed on unit and diagnosis for **all ten** cases. The package test fixes those observed results independently of the VM.

This probe bypassed `CreateDiagnostic`, `MakeDiagnosticData`, `MyRS4`, and the report UI. It establishes the classification and no-row behavior only for the recorded, well-formed `MyRS5` cells, not real-world crosstab ordering, report values, invalid VBA coercion, or full end-to-end equivalence.

Intentional limits: character inputs must have distinct nonempty names and exact `"1 - +"` through `"5 - 9"` formatting; malformed or out-of-range codes fail instead of allowing `Val()` to silently interpret their first/last characters. Missing cells are skipped. No SQL, Access recordsets, `Diagnostic`/`DiagnosticGroup` table writes, report integration, unspecified crosstab pivot ordering, or stale-query behavior is translated. The Access `Diagnostic` procedure must remain unresolved in parity inventory until the surrounding workflow is implemented and reviewed; this isolated calculation is not proof of complete procedure equivalence.
