//go:build windows

// SPDX-License-Identifier: Apache-2.0
package setup

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	setupUI          = windows.NewLazySystemDLL("user32.dll")
	setupCOM         = windows.NewLazySystemDLL("ole32.dll")
	enumWindows      = setupUI.NewProc("EnumWindows")
	enumChildWindows = setupUI.NewProc("EnumChildWindows")
	setupSend        = setupUI.NewProc("SendMessageTimeoutW")
)

//go:uintptrescapes
func sendSetupMessage(window, message, wparam, lparam uintptr) (uintptr, bool) {
	var result uintptr
	ok, _, _ := setupSend.Call(window, message, wparam, lparam, 0x22, 100, uintptr(unsafe.Pointer(&result)))
	return result, ok != 0
}

func setupControlText(window uintptr) string {
	var text [2048]uint16
	length, _, _ := setupUI.NewProc("GetWindowTextW").Call(window, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	if length != 0 {
		return windows.UTF16ToString(text[:])
	}
	if _, ok := sendSetupMessage(window, 0x000d, uintptr(len(text)), uintptr(unsafe.Pointer(&text[0]))); !ok {
		return ""
	}
	return windows.UTF16ToString(text[:])
}

func setupWindow(marker string, match func(uintptr) bool) (uintptr, uintptr) {
	var dialog, control uintptr
	child := windows.NewCallback(func(window, _ uintptr) uintptr {
		if strings.TrimSpace(setupControlText(window)) == marker {
			dialog = 1
		}
		if match != nil && match(window) {
			control = window
		}
		return 1
	})
	top := windows.NewCallback(func(window, _ uintptr) uintptr {
		var title [64]uint16
		setupUI.NewProc("GetWindowTextW").Call(window, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
		if windows.UTF16ToString(title[:]) != "insonic Setup" {
			return 1
		}
		dialog, control = 0, 0
		enumChildWindows.Call(window, child, 0)
		if dialog != 0 && (match == nil || control != 0) {
			dialog = window
			return 0
		}
		dialog, control = 0, 0
		return 1
	})
	enumWindows.Call(top, 0)
	return dialog, control
}

func setupMessage(owner uintptr, title, message string, flags uintptr) uintptr {
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return 0
	}
	caption, _ := windows.UTF16PtrFromString(title)
	result, _, _ := setupUI.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), flags)
	return result
}

type shellObject struct {
	table *[32]uintptr
}

//go:uintptrescapes
func (o *shellObject) call(method int, args ...uintptr) uint32 {
	returnValue, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return uint32(returnValue)
}

func (o *shellObject) release() { o.call(2) }

func shellError(code uint32) error {
	if int32(code) >= 0 {
		return nil
	}
	return fmt.Errorf("Windows folder picker returned 0x%08x", code)
}

// pickLibraryFolders uses IFileOpenDialog in folder/multiple-selection mode.
func pickLibraryFolders(owner uintptr) ([]string, error) {
	uninit, err := apartment()
	if err != nil {
		return nil, err
	}
	defer uninit()
	class, _ := windows.GUIDFromString("{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}")
	iface, _ := windows.GUIDFromString("{D57C7288-D4AD-4768-BE02-9D969532D960}")
	var dialog *shellObject
	hr, _, _ := setupCOM.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iface)), uintptr(unsafe.Pointer(&dialog)))
	if err := shellError(uint32(hr)); err != nil {
		return nil, err
	}
	defer dialog.release()
	var flags uint32
	if err := shellError(dialog.call(10, uintptr(unsafe.Pointer(&flags)))); err != nil {
		return nil, err
	}
	// PICKFOLDERS, FORCEFILESYSTEM, ALLOWMULTISELECT, PATHMUSTEXIST, DONTADDTORECENT.
	if err := shellError(dialog.call(9, uintptr(flags|0x20|0x40|0x200|0x800|0x02000000))); err != nil {
		return nil, err
	}
	title, _ := windows.UTF16PtrFromString("Select local insonic libraries")
	if err := shellError(dialog.call(17, uintptr(unsafe.Pointer(title)))); err != nil {
		return nil, err
	}
	label, _ := windows.UTF16PtrFromString("Select libraries")
	if err := shellError(dialog.call(18, uintptr(unsafe.Pointer(label)))); err != nil {
		return nil, err
	}
	result := dialog.call(3, owner)
	if result == 0x800704c7 {
		return nil, nil
	}
	if err := shellError(result); err != nil {
		return nil, err
	}
	var items *shellObject
	if err := shellError(dialog.call(27, uintptr(unsafe.Pointer(&items)))); err != nil {
		return nil, err
	}
	defer items.release()
	var count uint32
	if err := shellError(items.call(7, uintptr(unsafe.Pointer(&count)))); err != nil {
		return nil, err
	}
	if count > 100 {
		return nil, errors.New("select up to 100 libraries at a time")
	}
	var paths []string
	for index := uint32(0); index < count; index++ {
		var item *shellObject
		if err := shellError(items.call(8, uintptr(index), uintptr(unsafe.Pointer(&item)))); err != nil {
			return nil, err
		}
		var value *uint16
		err := shellError(item.call(5, 0x80058000, uintptr(unsafe.Pointer(&value))))
		item.release()
		if err != nil {
			return nil, err
		}
		paths = append(paths, windows.UTF16PtrToString(value))
		setupCOM.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(value)))
	}
	return paths, nil
}
