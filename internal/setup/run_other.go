//go:build !windows

// SPDX-License-Identifier: Apache-2.0
package setup

import (
	"errors"
	"fmt"
	"os"
)

func Run([]string) int {
	fmt.Fprintln(os.Stderr, "insonic setup EXE requires Windows x86-64")
	return 1
}

func Report(message string)                   { fmt.Fprintln(os.Stderr, message) }
func CleanupUninstalled(string) error         { return errors.New("MSI cleanup requires Windows") }
func InstallerDetails(string) error           { return errors.New("MSI Details requires Windows") }
func ResetRemovalData(string) error           { return errors.New("MSI removal requires Windows") }
func PrepareRemovalData(string, string) error { return errors.New("MSI removal requires Windows") }
func ConfirmRemovalData(string, string, bool) error {
	return errors.New("MSI removal requires Windows")
}
func ApplyRemovalData(string, string) error { return errors.New("MSI removal requires Windows") }
func StartInstallerDetails(string) error    { return errors.New("MSI Details requires Windows") }
