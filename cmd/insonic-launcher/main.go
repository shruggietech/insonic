// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"fmt"
	"github.com/shruggietech/insonic/internal/launcher"
	"github.com/shruggietech/insonic/internal/setup"
	"os"
	"path/filepath"
)

func main() { os.Exit(run(os.Args[1:])) }
func run(args []string) int {
	mode := ""
	interactive := false
	fail := func(e error) int {
		if interactive && mode == "documentation" {
			launcher.ReportDocumentationError()
		}
		json.NewEncoder(os.Stderr).Encode(map[string]any{"status": "failed", "message": e.Error()})
		return 1
	}
	if len(args) == 2 && args[0] == "--cleanup-setup" {
		if err := setup.CleanupUninstalled(args[1]); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) >= 2 {
		var operation func() error
		var errorTitle string
		switch {
		case len(args) == 2 && args[0] == "--start-installer-details":
			operation = func() error { return setup.StartInstallerDetails(args[1]) }
		case len(args) == 2 && args[0] == "--installer-details":
			// MSI's asynchronous viewer never owns the caller's stdio.
			_ = os.Stdin.Close()
			_ = os.Stdout.Close()
			_ = os.Stderr.Close()
			operation = func() error { return setup.InstallerDetails(args[1]) }
		case len(args) == 2 && args[0] == "--reset-removal-data":
			operation = func() error { return setup.ResetRemovalData(args[1]) }
		case len(args) == 3 && args[0] == "--select-removal-data":
			operation = func() error { return setup.PrepareRemovalData(args[1], args[2]) }
			errorTitle = "Your library selection could not be saved"
		case len(args) == 4 && args[0] == "--confirm-removal-data":
			operation = func() error { return setup.ConfirmRemovalData(args[1], args[2], args[3] == "1") }
			errorTitle = "Your data selection could not be confirmed"
		case len(args) == 3 && args[0] == "--apply-removal-data":
			operation = func() error { return setup.ApplyRemovalData(args[1], args[2]) }
			errorTitle = "insonic was removed. Review the remaining selected data"
		}
		if operation != nil {
			if err := operation(); err != nil {
				if errorTitle != "" {
					setup.Report(errorTitle + "\r\n\r\n" + err.Error())
				}
				return fail(err)
			}
			return 0
		}
	}
	if len(args) == 3 && args[0] == "--preflight" {
		if e := launcher.Preflight(args[1], args[2]); e != nil {
			return fail(e)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "passed", "active_clients": "absent", "scope": "per-user"})
		return 0
	}
	if len(args) == 3 && args[0] == "--check-shortcut" {
		if e := launcher.CheckShortcut(args[1], args[2]); e != nil {
			return fail(e)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "passed", "shortcut_ownership": "verified", "scope": "per-user"})
		return 0
	}
	describe := false
	reference := ""
	for index := 0; index < len(args); index++ {
		a := args[index]
		switch a {
		case "--reference":
			index++
			if index >= len(args) || reference != "" {
				return fail(fmt.Errorf("one documentation reference URL is required"))
			}
			reference = args[index]
		case "--documentation":
			if mode != "" {
				return fail(fmt.Errorf("choose one action"))
			}
			mode = "documentation"
		case "--interactive":
			interactive = true
		case "--describe":
			describe = true
		case "--desktop":
			if mode != "" {
				return fail(fmt.Errorf("choose one client"))
			}
			mode = "desktop"
		case "--cli":
			if mode != "" {
				return fail(fmt.Errorf("choose one client"))
			}
			mode = "cli"
		default:
			return fail(fmt.Errorf("use --desktop, --cli, --documentation, --describe, --preflight DIRECTORY SELECTION or --check-shortcut FILE COMPONENT"))
		}
	}
	if interactive && mode != "documentation" {
		return fail(fmt.Errorf("interactive warnings require documentation mode"))
	}
	if reference != "" && (mode != "documentation" || describe || !launcher.ValidDocumentationReference(reference)) {
		return fail(fmt.Errorf("use an explicit web reference with documentation mode"))
	}
	exe, e := os.Executable()
	if e != nil {
		return fail(e)
	}
	directory := filepath.Dir(exe)
	if reference != "" {
		if err := launcher.OpenDocumentationReference(directory, reference); err != nil {
			return fail(err)
		}
		return 0
	}
	if mode == "" && describe {
		if _, e := os.Stat(filepath.Join(directory, "insonic-desktop.exe")); e == nil {
			mode = "desktop"
		} else {
			mode = "cli"
		}
	}
	system, e := launcher.SystemDirectory()
	if e != nil {
		return fail(e)
	}
	p, e := launcher.Build(directory, mode, system)
	if e != nil {
		return fail(e)
	}
	if describe {
		json.NewEncoder(os.Stdout).Encode(p)
		return 0
	}
	if e := launcher.Launch(p); e != nil {
		return fail(e)
	}
	return 0
}
