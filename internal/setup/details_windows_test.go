//go:build windows

// SPDX-License-Identifier: Apache-2.0
package setup

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestInstallerDetailsRetainChronologicalActionOutput(t *testing.T) {
	input := "Property(S): CHECKSUM = private\r\n" +
		"Action start 10:00:00: InstallFiles.\r\n" +
		"MSI (s) (00:00) [10:00:01:100]: File: Café.wav; To be installed\r\n" +
		"Error 1722. The transaction could not continue.\r\n" +
		"Action start 10:00:02: Rollback.\r\n"
	for _, unicode := range []bool{false, true} {
		bytes := []byte(input)
		if unicode {
			bytes = []byte{0xff, 0xfe}
			for _, code := range utf16.Encode([]rune(input)) {
				bytes = binary.LittleEndian.AppendUint16(bytes, code)
			}
		}
		var log installerDetailsLog
		var details strings.Builder
		for _, value := range bytes {
			details.WriteString(log.add([]byte{value}))
		}
		want := strings.SplitN(input, "\r\n", 2)[1]
		want = strings.Replace(want, "MSI (s) (00:00) [10:00:01:100]: ", "", 1)
		if got := details.String(); got != want {
			t.Fatalf("unicode=%t: got %q, want %q", unicode, got, want)
		}
	}
}
