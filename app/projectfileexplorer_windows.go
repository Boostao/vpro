//go:build windows && !vpro_headless

package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	sqlutilpkg "github.com/boostao/vpro/app/internal/sqlutil"
	vprocorepkg "github.com/boostao/vpro/app/internal/vprocore"
	"github.com/go-ole/go-ole"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	winFileDialogShow       = 3
	winFileDialogSetOptions = 9
	winFileDialogSetFolder  = 12
	winFileDialogSetTitle   = 17
	winFileDialogGetResult  = 20
	winShellDisplayName     = 5
	winFileOpenDialogCLSID  = "{DC1C5A9C-E88A-4dde-A5A1-60F82A20AEF7}"
	winFileOpenDialogIID    = "{D57C7288-D4AD-4768-BE02-9D969532D960}"
	winShellItemIID         = "{43826d1e-e718-42ee-bc55-a1e261c37bfe}"
	winDialogCancelledHR    = 0x800704c7
	winFOSPickFolders       = 0x20
	winFOSForceFileSystem   = 0x40
	winFOSPathMustExist     = 0x800
	winFOSNoChangeDir       = 0x8
	winSIGDNFileSysPath     = 0x80058000
	winSWShowNormal         = 1
)

var (
	winShell32DLL               = syscall.NewLazyDLL("shell32.dll")
	procSHCreateItemFromParsing = winShell32DLL.NewProc("SHCreateItemFromParsingName")
	procShellExecuteW           = winShell32DLL.NewProc("ShellExecuteW")
)

func winNativeHRESULT(result uintptr) error {
	if int32(uint32(result)) < 0 {
		return ole.NewError(uintptr(uint32(result)))
	}
	return nil
}

func winInitCOMApartment() (needUninit bool, err error) {
	initErr := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED|ole.COINIT_DISABLE_OLE1DDE)
	if initErr == nil {
		return true, nil
	}
	var oleErr *ole.OleError
	if errors.As(initErr, &oleErr) && oleErr.Code() == 1 {
		// S_FALSE: COM STA already initialized on this thread; balance with CoUninitialize.
		return true, nil
	}
	return false, fmt.Errorf("initialize native folder dialog COM apartment: %w", initErr)
}

func chooseNativeDirectoryPlatform(ctx context.Context, title, initialDir string) (string, error) {
	if app, window, err := vprocorepkg.PictureNativeChooserOwner(ctx); err == nil && app != nil && window != nil {
		handle := window.NativeWindow()
		if handle != nil {
			selected, invokeErr := application.InvokeSyncWithResultAndError(func() (string, error) {
				if window.NativeWindow() != handle {
					return "", errors.New("native folder selection window changed before its dialog opened")
				}
				return runWindowsPickFolderDialog(uintptr(handle), title, initialDir)
			})
			if invokeErr != nil {
				return "", invokeErr
			}
			currentApp, currentWin, ownerErr := vprocorepkg.PictureNativeChooserOwner(ctx)
			if ownerErr != nil || currentApp != app || currentWin != window || currentWin.NativeWindow() != handle {
				return "", errors.New("native folder selection owner changed while the dialog was open")
			}
			return selected, nil
		}
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return runWindowsPickFolderDialog(0, title, initialDir)
}

func runWindowsPickFolderDialog(owner uintptr, title, initialDir string) (string, error) {
	needUninit, err := winInitCOMApartment()
	if err != nil {
		return "", err
	}
	if needUninit {
		defer ole.CoUninitialize()
	}

	object, err := ole.CreateInstance(ole.NewGUID(winFileOpenDialogCLSID), ole.NewGUID(winFileOpenDialogIID))
	if err != nil || object == nil {
		return "", fmt.Errorf("create native folder dialog: %w", err)
	}
	defer object.Release()

	table := (*[24]uintptr)(unsafe.Pointer(object.RawVTable))

	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return "", err
	}
	result, _, _ := syscall.SyscallN(table[winFileDialogSetTitle], uintptr(unsafe.Pointer(object)), uintptr(unsafe.Pointer(titlePtr)))
	runtime.KeepAlive(titlePtr)
	if err := winNativeHRESULT(result); err != nil {
		return "", fmt.Errorf("set native folder dialog title: %w", err)
	}

	if initialDir != "" {
		if initPtr, pErr := syscall.UTF16PtrFromString(filepath.Clean(initialDir)); pErr == nil {
			iid := ole.NewGUID(winShellItemIID)
			var folderItem *ole.IUnknown
			hr, _, _ := procSHCreateItemFromParsing.Call(
				uintptr(unsafe.Pointer(initPtr)),
				0,
				uintptr(unsafe.Pointer(iid)),
				uintptr(unsafe.Pointer(&folderItem)),
			)
			runtime.KeepAlive(initPtr)
			runtime.KeepAlive(iid)
			if winNativeHRESULT(hr) == nil && folderItem != nil {
				defer folderItem.Release()
				_, _, _ = syscall.SyscallN(table[winFileDialogSetFolder], uintptr(unsafe.Pointer(object)), uintptr(unsafe.Pointer(folderItem)))
			}
		}
	}

	options := uintptr(winFOSPickFolders | winFOSForceFileSystem | winFOSPathMustExist | winFOSNoChangeDir)
	result, _, _ = syscall.SyscallN(table[winFileDialogSetOptions], uintptr(unsafe.Pointer(object)), options)
	if err := winNativeHRESULT(result); err != nil {
		return "", fmt.Errorf("set native folder dialog options: %w", err)
	}

	result, _, _ = syscall.SyscallN(table[winFileDialogShow], uintptr(unsafe.Pointer(object)), owner)
	if uint32(result) == winDialogCancelledHR {
		return "", nil
	}
	if err := winNativeHRESULT(result); err != nil {
		return "", fmt.Errorf("show native folder dialog: %w", err)
	}

	var item *ole.IUnknown
	result, _, _ = syscall.SyscallN(table[winFileDialogGetResult], uintptr(unsafe.Pointer(object)), uintptr(unsafe.Pointer(&item)))
	if item != nil {
		defer item.Release()
	}
	if err := winNativeHRESULT(result); err != nil {
		return "", fmt.Errorf("get native folder dialog selection: %w", err)
	}
	if item == nil {
		return "", errors.New("native folder dialog returned no filesystem item")
	}

	shellTable := (*[6]uintptr)(unsafe.Pointer(item.RawVTable))
	var pathPtr *uint16
	result, _, _ = syscall.SyscallN(shellTable[winShellDisplayName], uintptr(unsafe.Pointer(item)), winSIGDNFileSysPath, uintptr(unsafe.Pointer(&pathPtr)))
	if pathPtr != nil {
		defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(pathPtr)))
	}
	if err := winNativeHRESULT(result); err != nil {
		return "", fmt.Errorf("get native folder dialog path: %w", err)
	}
	if pathPtr == nil {
		return "", errors.New("native folder dialog returned no filesystem path")
	}

	units := unsafe.Slice(pathPtr, 32768)
	for end, value := range units {
		if value == 0 {
			return sqlutilpkg.DecodeStrictUTF16Slice(units[:end], "native folder dialog path")
		}
	}
	return "", errors.New("native folder dialog path exceeds the Windows path bound")
}

func openFileWithOSDefaultPlatform(resolvedPath string) error {
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(filepath.Clean(resolvedPath))
	if err != nil {
		return err
	}
	dirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(resolvedPath))
	if err != nil {
		return err
	}
	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		uintptr(unsafe.Pointer(dirPtr)),
		uintptr(winSWShowNormal),
	)
	runtime.KeepAlive(verbPtr)
	runtime.KeepAlive(filePtr)
	runtime.KeepAlive(dirPtr)
	if r <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("open file with default application (code %d): %w", r, callErr)
		}
		return fmt.Errorf("open file with default application failed with shell code %d", r)
	}
	return nil
}
