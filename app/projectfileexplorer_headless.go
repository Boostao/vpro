//go:build vpro_headless

package main

import (
	"context"
	"errors"
)

func chooseNativeDirectoryPlatform(ctx context.Context, _, _ string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	return "", errors.New("folder selection requires an active desktop window")
}

func openFileWithOSDefaultPlatform(_ string) error {
	return errors.New("opening files in an external application is unavailable in headless mode")
}
