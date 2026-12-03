//go:build !windows

package auth

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var (
	osMachineIDOnce     sync.Once
	osMachineIDVal      string
	darwinPlatformUUIDR = regexp.MustCompile(`"IOPlatformUUID"\s*=\s*"([^"]+)"`)
)

func readOSMachineID() string {
	osMachineIDOnce.Do(func() {
		switch runtime.GOOS {
		case "linux":
			for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
				raw, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				if trimmed := strings.TrimSpace(string(raw)); trimmed != "" {
					osMachineIDVal = trimmed
					return
				}
			}
		case "darwin":
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, "ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output()
			if err == nil {
				if m := darwinPlatformUUIDR.FindSubmatch(out); len(m) == 2 {
					osMachineIDVal = strings.TrimSpace(string(m[1]))
				}
			}
		}
	})
	return osMachineIDVal
}
