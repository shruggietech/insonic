// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/diagnostics"
)

// CopyVerified copies between independent S3 keys using the destination's
// credentials. Success requires hashing the bytes read from the destination.
// A caller may use its streamed transfer path on unsupported_capability.
func CopyVerified(ctx context.Context, source Store, from catalog.Publication, destination Store, target catalog.Publication) (catalog.Publication, error) {
	src, sourceOK := source.(*S3)
	dst, destinationOK := destination.(*S3)
	if !sourceOK || !destinationOK || src == nil || dst == nil || !sameS3Endpoint(src.core.EndpointURL(), dst.core.EndpointURL()) {
		return target, contracts.Fail("unsupported_capability")
	}
	sourceKey, sourceErr := src.key(from)
	targetKey, targetErr := dst.key(target)
	if sourceErr != nil || targetErr != nil || src.bucket == dst.bucket && sourceKey == targetKey ||
		!validBackupObject(target) || from.Size != target.Size || from.Digest != target.Digest {
		return target, contracts.Fail("invalid_request")
	}
	targetContext := diagnostics.WithBackupS3Side(ctx, "destination")
	verified, err := dst.verifiedBackupObject(targetContext, target)
	if !backupObjectMissing(err) {
		return verified, err
	}
	sourceContext := diagnostics.WithBackupS3Side(ctx, "source")
	stat, err := src.Stat(sourceContext, from)
	if err != nil {
		return target, err
	}
	if stat.Size != from.Size {
		return target, contracts.AssetFailure("asset_size", "artifact", "object")
	}
	if from.Version != "" && stat.Version != from.Version {
		return target, contracts.AssetFailure("artifact_identity", "artifact", "object")
	}
	if stat.ETag == "" || strings.ContainsAny(stat.ETag, "\"\r\n") {
		diagnostics.TraceBackupS3Failure(sourceContext, "head", "protocol", 0)
		return target, contracts.Fail("unavailable")
	}
	// Core accepts both preconditions as signed request headers. The source
	// version goes in the copy-source query and must be escaped separately.
	headers := map[string]string{
		"If-None-Match":              "*",
		"X-Amz-Copy-Source-If-Match": `"` + stat.ETag + `"`,
	}
	_, copyErr := dst.core.CopyObject(ctx, src.bucket, sourceKey, dst.bucket, targetKey, headers, minio.CopySrcOptions{VersionID: url.QueryEscape(stat.Version)}, minio.PutObjectOptions{})
	if copyErr != nil {
		traceS3Failure(targetContext, "copy", copyErr)
	}
	verified, err = dst.verifiedBackupObject(targetContext, target)
	if copyErr == nil || !backupObjectMissing(err) {
		return verified, err
	}
	response := minio.ToErrorResponse(copyErr)
	if unsupportedCopy(response) {
		return target, contracts.Fail("unsupported_capability")
	}
	if response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusConflict {
		return target, contracts.Fail("conflict")
	}
	return target, physicalS3Error(ctx, copyErr)
}

// PutBackupMarker publishes a digest-bound final marker without replacing an
// existing one. A same-key retry succeeds only if the stored bytes verify.
func (s *S3) PutBackupMarker(ctx context.Context, target catalog.Publication, raw []byte) error {
	key, err := s.key(target)
	digest := sha256.Sum256(raw)
	if err != nil || target.Version != "" || target.Size != int64(len(raw)) || target.Digest != hex.EncodeToString(digest[:]) {
		return contracts.Fail("invalid_request")
	}
	if err = Verify(ctx, s, target); !backupObjectMissing(err) {
		return err
	}
	options := minio.PutObjectOptions{ContentType: "application/json", DisableMultipart: true, DisableContentSha256: true}
	options.SetMatchETagExcept("*")
	// Content-MD5 prevents the SDK from adding a provider-specific checksum
	// trailer. The known SHA-256 remains in the standard signing header.
	md5sum := md5.Sum(raw)
	_, putErr := s.core.PutObject(ctx, s.bucket, key, bytes.NewReader(raw), target.Size, base64.StdEncoding.EncodeToString(md5sum[:]), target.Digest, options)
	if putErr != nil {
		traceS3Failure(ctx, "put", putErr)
	}
	if err = Verify(ctx, s, target); putErr != nil && backupObjectMissing(err) {
		return physicalS3Error(ctx, putErr)
	}
	return err
}

// PublishBackupImmutable uploads staged bytes with a create-only final write.
// Multipart upload progress has the same journal contract as PublishImmutable.
func (s *S3) PublishBackupImmutable(ctx context.Context, target catalog.Publication, source *os.File, save func(catalog.Publication) (catalog.Publication, error)) (catalog.Publication, error) {
	if !validBackupObject(target) || source == nil || save == nil {
		return target, contracts.Fail("invalid_request")
	}
	return s.publishImmutable(ctx, target, source, save, true)
}

func (s *S3) reconcileBackupWrite(ctx context.Context, target catalog.Publication, writeErr error) (catalog.Publication, error) {
	if ctx.Err() != nil {
		return target, redact(ctx, writeErr)
	}
	verified, err := s.verifiedBackupObject(ctx, target)
	if !backupObjectMissing(err) {
		return verified, err
	}
	if response := minio.ToErrorResponse(writeErr); response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusConflict {
		return target, contracts.Fail("conflict")
	}
	return target, redact(ctx, writeErr)
}

func (s *S3) verifiedBackupObject(ctx context.Context, target catalog.Publication) (catalog.Publication, error) {
	stat, err := s.Stat(ctx, target)
	if err != nil {
		return target, err
	}
	if target.Version != "" && stat.Version != target.Version {
		return target, contracts.AssetFailure("artifact_identity", "artifact", "object")
	}
	target.Version = stat.Version
	return target, Verify(ctx, s, target)
}

func validBackupObject(p catalog.Publication) bool {
	if p.Size < 0 || len(p.Digest) != sha256.Size*2 || p.Digest != strings.ToLower(p.Digest) {
		return false
	}
	_, err := hex.DecodeString(p.Digest)
	return err == nil
}

func backupObjectMissing(err error) bool {
	return err != nil && contracts.SafeError(err).Reason == "artifact_missing"
}

func sameS3Endpoint(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && s3EndpointPort(a) == s3EndpointPort(b)
}

func s3EndpointPort(endpoint *url.URL) string {
	if port := endpoint.Port(); port != "" {
		return port
	}
	if endpoint.Scheme == "https" {
		return "443"
	}
	return "80"
}

func unsupportedCopy(response minio.ErrorResponse) bool {
	switch response.Code {
	case "EntityTooLarge", "NotImplemented", "NotSupported", "UnsupportedOperation":
		return true
	case "InvalidRequest":
		message := strings.ToLower(response.Message)
		return strings.Contains(message, "copy source is larger than") || strings.Contains(message, "copy source too large")
	}
	return response.StatusCode == http.StatusNotImplemented || response.StatusCode == http.StatusRequestEntityTooLarge
}
