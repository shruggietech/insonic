//go:build windows

// SPDX-License-Identifier: Apache-2.0
package setup

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

type detailsScroll struct {
	size, mask      uint32
	min, max        int32
	page            uint32
	position, track int32
}

// StartInstallerDetails lets the short MSI custom action finish immediately.
// The log reader has no console, inherited streams or effect on MSI execution.
func StartInstallerDetails(logPath string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(executable, "--installer-details", logPath)
	child.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := child.Start(); err != nil {
		return err
	}
	return child.Process.Release()
}

func detailsAtEnd(pane uintptr) bool {
	scroll := detailsScroll{size: uint32(unsafe.Sizeof(detailsScroll{})), mask: 7}
	ok, _, _ := setupUI.NewProc("GetScrollInfo").Call(pane, 1, uintptr(unsafe.Pointer(&scroll)))
	return ok == 0 || int64(scroll.position)+int64(scroll.page) > int64(scroll.max)
}

func installerDetailsLine(line string) string {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "MSI (") {
		if end := strings.Index(line, "]: "); end >= 0 {
			line = line[end+3:]
		}
	}
	for _, prefix := range []string{
		"Action ", "Doing action:", "Executing op:", "File:", "Folder:", "Component:",
		"Error ", "Error:", "Warning ", "Warning:", "Note:", "Info ", "Rollback",
	} {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

type installerDetailsLog struct {
	pending  []byte
	encoding int
}

func (l *installerDetailsLog) add(chunk []byte) string {
	l.pending = append(l.pending, chunk...)
	if l.encoding == 0 {
		if len(l.pending) < 2 {
			return ""
		}
		l.encoding = 1
		if l.pending[0] == 0xff && l.pending[1] == 0xfe {
			l.encoding = 2
			l.pending = l.pending[2:]
		}
	}
	var out strings.Builder
	start := 0
	for index := 0; index+l.encoding <= len(l.pending); index += l.encoding {
		if l.pending[index] != '\n' || l.encoding == 2 && l.pending[index+1] != 0 {
			continue
		}
		if line := installerDetailsLine(l.decode(l.pending[start:index])); line != "" {
			out.WriteString(line)
			out.WriteString("\r\n")
		}
		start = index + l.encoding
	}
	l.pending = l.pending[start:]
	return out.String()
}

func (l installerDetailsLog) decode(raw []byte) string {
	if l.encoding == 2 {
		chars := make([]uint16, len(raw)/2)
		for i := range chars {
			chars[i] = binary.LittleEndian.Uint16(raw[2*i:])
		}
		return string(utf16.Decode(chars))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	if len(raw) == 0 {
		return ""
	}
	chars := make([]uint16, len(raw))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("MultiByteToWideChar")
	n, _, _ := proc.Call(0, 0, uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), uintptr(unsafe.Pointer(&chars[0])), uintptr(len(chars)))
	return string(utf16.Decode(chars[:n]))
}

// InstallerDetails only reads the native log for the wizard that supplied its
// exact path. The native dialog continues to own the phase, progress and Cancel.
func InstallerDetails(logPath string) error {
	var pane uintptr
	getClass := setupUI.NewProc("GetClassNameW")
	for attempt := 0; attempt < 20; attempt++ {
		_, pane = setupWindow("Details session "+logPath, func(control uintptr) bool {
			var name [64]uint16
			getClass.Call(control, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
			return strings.HasPrefix(strings.ToLower(windows.UTF16ToString(name[:])), "richedit")
		})
		if pane != 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if pane == 0 {
		return errors.New("installer progress pane is unavailable")
	}
	if err := noReparse(logPath); err != nil {
		return err
	}
	log, err := os.Open(logPath)
	if err != nil {
		return err
	}
	defer log.Close()
	var parser installerDetailsLog
	var pending strings.Builder
	initial := true
	var nextUpdate time.Time
	buffer := make([]byte, 64<<10)
	isWindow := setupUI.NewProc("IsWindow")
	// EM_LIMITTEXT permits the native control to retain the full trace. The
	// read-only style continues to prevent interactive edits.
	sendSetupMessage(pane, 0x00c5, 0x7ffffffe, 0)
	for {
		alive, _, _ := isWindow.Call(pane)
		if alive == 0 {
			return nil
		}
		n, readErr := log.Read(buffer)
		if n > 0 {
			pending.WriteString(parser.add(buffer[:n]))
		}
		// Coalesce the verbose output during large batches of native actions
		// and append it without rewriting the scrollback.
		now := time.Now()
		if pending.Len() != 0 && !now.Before(nextUpdate) {
			text, err := windows.UTF16PtrFromString(pending.String())
			if err != nil {
				return err
			}
			follow := detailsAtEnd(pane)
			first, _ := sendSetupMessage(pane, 0x00ce, 0, 0)
			var selectionStart, selectionEnd uint32
			sendSetupMessage(pane, 0x00b0, uintptr(unsafe.Pointer(&selectionStart)), uintptr(unsafe.Pointer(&selectionEnd)))
			length, textAvailable := sendSetupMessage(pane, 0x000e, 0, 0)
			start := length
			if initial {
				start = 0
			}
			nextUpdate = now.Add(200 * time.Millisecond)
			if !textAvailable {
				continue
			}
			if _, ok := sendSetupMessage(pane, 0x00b1, start, length); !ok {
				continue
			}
			if _, ok := sendSetupMessage(pane, 0x00c2, 0, uintptr(unsafe.Pointer(text))); ok {
				initial = false
				pending.Reset()
				if selectionStart != selectionEnd {
					sendSetupMessage(pane, 0x00b1, uintptr(selectionStart), uintptr(selectionEnd))
				}
				if follow {
					sendSetupMessage(pane, 0x0115, 7, 0)
				} else {
					current, _ := sendSetupMessage(pane, 0x00ce, 0, 0)
					sendSetupMessage(pane, 0x00b6, 0, first-current)
				}
			}
		}
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		if n == 0 {
			time.Sleep(150 * time.Millisecond)
		}
	}
}
