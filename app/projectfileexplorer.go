package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

const shellMetacharacters = ";|&$`<>!^%\"'*?"

var blockedOSDefaultOpenExtensions = map[string]struct{}{
	".exe":      {},
	".bat":      {},
	".cmd":      {},
	".com":      {},
	".msi":      {},
	".msp":      {},
	".ps1":      {},
	".psm1":     {},
	".psd1":     {},
	".vbs":      {},
	".vbe":      {},
	".js":       {},
	".jse":      {},
	".wsf":      {},
	".wsh":      {},
	".scr":      {},
	".pif":      {},
	".hta":      {},
	".lnk":      {},
	".url":      {},
	".reg":      {},
	".inf":      {},
	".cpl":      {},
	".msc":      {},
	".sh":       {},
	".bash":     {},
	".zsh":      {},
	".csh":      {},
	".ksh":      {},
	".command":  {},
	".tool":     {},
	".app":      {},
	".action":   {},
	".workflow": {},
	".desktop":  {},
	".dll":      {},
	".so":       {},
	".dylib":    {},
	".jar":      {},
	".py":       {},
	".rb":       {},
	".pl":       {},
	".php":      {},
}

func hasControlCharacter(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isWindowsDrivePrefix(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	return isLetter && s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

func hasDisallowedURIScheme(s string) bool {
	if strings.Contains(s, "://") {
		return true
	}
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return false
	}
	// Permit a single-letter Windows drive prefix (e.g. C:\ or C:/).
	if colon == 1 && isWindowsDrivePrefix(s) {
		return false
	}
	prefix := s[:colon]
	// If there is no path separator before ':', treat "scheme:..." as a URI scheme.
	return !strings.ContainsAny(prefix, `/\`)
}

func isUNCNetworkPath(s string) bool {
	return strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//")
}

func sanitizeNativeDirectoryInputs(title, initialDir string) (cleanTitle, validInitialDir string, err error) {
	if !utf8.ValidString(title) || hasControlCharacter(title) {
		return "", "", errors.New("folder picker title contains invalid characters")
	}
	cleanTitle = strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Select Folder"
	}

	if !utf8.ValidString(initialDir) || hasControlCharacter(initialDir) {
		return "", "", errors.New("folder picker initial directory contains invalid characters")
	}
	trimmedDir := strings.TrimSpace(initialDir)
	if trimmedDir != "" {
		if abs, absErr := filepath.Abs(trimmedDir); absErr == nil {
			if info, statErr := os.Stat(abs); statErr == nil && info.IsDir() {
				validInitialDir = abs
			}
		}
	}
	return cleanTitle, validInitialDir, nil
}

// validateOSDefaultOpenFilePath strictly verifies that raw refers to an existing, local,
// non-executable regular file without shell metacharacters, URI schemes, or UNC paths.
func validateOSDefaultOpenFilePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("file path must not be empty")
	}
	if !utf8.ValidString(trimmed) || hasControlCharacter(trimmed) {
		return "", errors.New("file path contains invalid or control characters")
	}
	if strings.ContainsAny(trimmed, shellMetacharacters) {
		return "", errors.New("file path contains disallowed shell metacharacters")
	}
	if hasDisallowedURIScheme(trimmed) {
		return "", errors.New("only local file paths may be opened (URI schemes are not allowed)")
	}
	if isUNCNetworkPath(trimmed) {
		return "", errors.New("network UNC paths may not be opened directly")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", errors.New("file path must not begin with '-'")
	}

	absPath, err := filepath.Abs(filepath.Clean(trimmed))
	if err != nil {
		return "", fmt.Errorf("resolve file path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return "", fmt.Errorf("resolve file path: %w", err)
	}
	if !utf8.ValidString(resolved) || hasControlCharacter(resolved) || strings.ContainsAny(resolved, shellMetacharacters) {
		return "", errors.New("resolved file path contains disallowed characters")
	}
	if isUNCNetworkPath(resolved) || strings.HasPrefix(resolved, "-") {
		return "", errors.New("resolved file path is not a safe local file")
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("inspect file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("path %q is not a regular file", filepath.Base(resolved))
	}
	ext := strings.ToLower(filepath.Ext(resolved))
	if _, blocked := blockedOSDefaultOpenExtensions[ext]; blocked {
		return "", fmt.Errorf("opening executable or script file type %q is not permitted", ext)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 != 0 {
		return "", fmt.Errorf("opening executable file %q is not permitted", filepath.Base(resolved))
	}
	return resolved, nil
}

const macOSChooseFolderAppleScript = `on run argv
	set dlgTitle to item 1 of argv
	set initPath to item 2 of argv
	if initPath is not "" then
		set chosen to choose folder with prompt dlgTitle default location (POSIX file initPath)
	else
		set chosen to choose folder with prompt dlgTitle
	end if
	return POSIX path of chosen
end run`

func buildMacOSChooseFolderArgs(title, initialDir string) []string {
	return []string{"-e", macOSChooseFolderAppleScript, "--", title, initialDir}
}

func isMacOSChooseFolderCanceled(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "user canceled") || strings.Contains(lower, "(-128)")
}

func buildZenityChooseFolderArgs(title, initialDir string) []string {
	args := []string{
		"--file-selection",
		"--directory",
		"--title=" + title,
	}
	if initialDir != "" {
		args = append(args, "--filename="+strings.TrimRight(initialDir, "/")+"/")
	}
	return args
}

func buildKDialogChooseFolderArgs(title, initialDir string) []string {
	startDir := initialDir
	if startDir == "" {
		if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			startDir = home
		} else {
			startDir = "."
		}
	}
	return []string{"--title", title, "--getexistingdirectory", startDir}
}

// ChooseNativeDirectory opens a cross-OS native folder picker dialog (Windows IFileOpenDialog
// with FOS_PICKFOLDERS, macOS AppleScript choose folder, Linux zenity/kdialog).
// Returns ("", nil) when the user cancels the dialog.
func ChooseNativeDirectory(title, initialDir string) (string, error) {
	return ChooseNativeDirectoryContext(context.Background(), title, initialDir)
}

// ChooseNativeDirectoryContext opens a cross-OS native folder picker dialog respecting ctx.
// Returns ("", nil) when the user cancels the dialog.
func ChooseNativeDirectoryContext(ctx context.Context, title, initialDir string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	cleanTitle, validInitialDir, err := sanitizeNativeDirectoryInputs(title, initialDir)
	if err != nil {
		return "", err
	}
	selected, err := chooseNativeDirectoryPlatform(ctx, cleanTitle, validInitialDir)
	if err != nil {
		return "", err
	}
	trimmed := strings.TrimSpace(strings.TrimRight(selected, "\r\n"))
	if trimmed == "" {
		return "", nil
	}
	return filepath.Clean(trimmed), nil
}

// OpenFileWithOSDefault validates that path is a safe, existing, local, non-executable regular file
// (such as an exported .kml file) and opens it with the operating system's default application.
func OpenFileWithOSDefault(path string) error {
	resolved, err := validateOSDefaultOpenFilePath(path)
	if err != nil {
		return err
	}
	return openFileWithOSDefaultPlatform(resolved)
}
