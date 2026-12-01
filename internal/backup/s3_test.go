// SPDX-License-Identifier: Apache-2.0
package backup

import (
	"testing"

	"github.com/shruggietech/insonic/internal/artifact"
)

func TestS3BackupRecognizesOverlappingPrefixes(t *testing.T) {
	source := artifact.S3Config{Endpoint: "https://objects.example", Bucket: "archive", Prefix: "working/"}
	for _, test := range []struct {
		endpoint, bucket, prefix string
		overlap                  bool
	}{
		{"https://OBJECTS.example:443/", "archive", "working/backup", true},
		{"https://objects.example:443", "archive", "working", true},
		{"https://objects.example", "archive", "", true},
		{"https://objects.example", "archive", "working-backup", false},
		{"https://objects.example", "other", "working", false},
		{"https://objects.example:9443", "archive", "working", false},
	} {
		target := artifact.S3Config{Endpoint: test.endpoint, Bucket: test.bucket, Prefix: test.prefix}
		if got := overlappingS3(source, target); got != test.overlap || overlappingS3(target, source) != test.overlap {
			t.Errorf("overlap with %+v = %t, want %t", target, got, test.overlap)
		}
	}
}
