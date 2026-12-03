//go:build windows

package auth

import (
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

var (
	osMachineIDOnce sync.Once
	osMachineIDVal  string
)

func readOSMachineID() string {
	osMachineIDOnce.Do(func() {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		val, _, err := k.GetStringValue("MachineGuid")
		if err != nil {
			return
		}
		osMachineIDVal = strings.TrimSpace(val)
	})
	return osMachineIDVal
}
