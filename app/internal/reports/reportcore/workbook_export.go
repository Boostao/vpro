package reportcore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/boostao/vpro/app/internal/vprocore"
)

// DefaultQuickExportPath builds the default timestamped .xlsx path under <root>/exports.
func DefaultQuickExportPath(root, project, reportSlug string) string {
	stamp := time.Now().Format("20060102-150405")
	safeProj := strings.TrimSpace(project)
	if safeProj == "" {
		safeProj = "VPro"
	}
	return filepath.Join(root, "exports", fmt.Sprintf("%s_%s_%s.xlsx", safeProj, reportSlug, stamp))
}

// WriteQuickWorkbookAtomic atomically writes an .xlsx workbook payload via temp file,
// chmod 0600, fsync, and rename, returning the absolute destination path and SHA-256 hex digest.
func WriteQuickWorkbookAtomic(
	ctx context.Context,
	requestedPath, root, project, reportSlug string,
	data []byte,
) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	dest := strings.TrimSpace(requestedPath)
	if dest == "" {
		dest = DefaultQuickExportPath(root, project, reportSlug)
	} else if !strings.EqualFold(filepath.Ext(dest), ".xlsx") {
		dest += ".xlsx"
	}
	resolved, err := filepath.Abs(dest)
	if err != nil {
		return "", "", fmt.Errorf("resolve export path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return "", "", fmt.Errorf("create export folder: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(resolved), ".vpro-report-*.xlsx")
	if err != nil {
		return "", "", fmt.Errorf("stage workbook: %w", err)
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpPath, resolved); err != nil {
		return "", "", fmt.Errorf("save workbook %q: %w", resolved, err)
	}
	committed = true
	sum := sha256.Sum256(data)
	return resolved, hex.EncodeToString(sum[:]), nil
}

// MaybeOpenInSpreadsheetApp launches the configured spreadsheet application for xlsxPath when requested.
func MaybeOpenInSpreadsheetApp(ctx context.Context, prefs *vprocore.DesktopConfig, xlsxPath string, requested bool) (bool, string) {
	if !requested {
		return false, ""
	}
	program := ""
	if prefs != nil {
		if pref, err := vprocore.GetSpreadsheetAppPreference(prefs, ctx); err == nil {
			program = pref.ProgramPath
		}
	}
	if err := vprocore.OpenFileInSpreadsheetApp(ctx, xlsxPath, program); err != nil {
		return false, err.Error()
	}
	return true, ""
}
