//go:build !windows && !darwin && !vpro_headless

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func chooseNativeDirectoryPlatform(ctx context.Context, title, initialDir string) (string, error) {
	if zenityPath, err := exec.LookPath("zenity"); err == nil {
		cmd := exec.CommandContext(ctx, zenityPath, buildZenityChooseFolderArgs(title, initialDir)...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 5) {
				return "", nil
			}
			errDetail := strings.TrimSpace(stderr.String())
			if errDetail != "" {
				return "", fmt.Errorf("zenity folder picker failed: %s", errDetail)
			}
			return "", fmt.Errorf("zenity folder picker failed: %w", runErr)
		}
		return strings.TrimSpace(stdout.String()), nil
	}

	if kdialogPath, err := exec.LookPath("kdialog"); err == nil {
		cmd := exec.CommandContext(ctx, kdialogPath, buildKDialogChooseFolderArgs(title, initialDir)...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", ctxErr
			}
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
				return "", nil
			}
			errDetail := strings.TrimSpace(stderr.String())
			if errDetail != "" {
				return "", fmt.Errorf("kdialog folder picker failed: %s", errDetail)
			}
			return "", fmt.Errorf("kdialog folder picker failed: %w", runErr)
		}
		return strings.TrimSpace(stdout.String()), nil
	}

	return "", errors.New("native folder picker requires zenity or kdialog")
}

func openFileWithOSDefaultPlatform(resolvedPath string) error {
	return exec.Command("xdg-open", resolvedPath).Start()
}
