//go:build darwin && !vpro_headless

package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func chooseNativeDirectoryPlatform(ctx context.Context, title, initialDir string) (string, error) {
	cmd := exec.CommandContext(ctx, "osascript", buildMacOSChooseFolderArgs(title, initialDir)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if isMacOSChooseFolderCanceled(stderr.String()) {
			return "", nil
		}
		errDetail := strings.TrimSpace(stderr.String())
		if errDetail != "" {
			return "", fmt.Errorf("macOS folder picker failed: %s", errDetail)
		}
		return "", fmt.Errorf("macOS folder picker failed: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func openFileWithOSDefaultPlatform(resolvedPath string) error {
	return exec.Command("open", resolvedPath).Start()
}
