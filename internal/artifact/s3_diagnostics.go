// SPDX-License-Identifier: Apache-2.0
package artifact

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"

	"github.com/minio/minio-go/v7"
	"github.com/shruggietech/insonic/internal/diagnostics"
)

func traceS3Failure(ctx context.Context, stage string, err error) {
	if !diagnostics.BackupS3TraceEnabled(ctx) {
		return
	}
	response := minio.ToErrorResponse(err)
	status := response.StatusCode
	if status < 100 || status > 599 {
		status = 0
	}
	diagnostics.TraceBackupS3Failure(ctx, stage, s3FailureClass(ctx, err, response), status)
}

func s3FailureClass(ctx context.Context, err error, response minio.ErrorResponse) string {
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return "auth"
	case http.StatusNotFound:
		return "missing"
	case http.StatusConflict, http.StatusPreconditionFailed:
		return "conflict"
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return "timeout"
	case http.StatusTooManyRequests:
		return "throttled"
	}
	switch response.Code {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch",
		"ExpiredToken", "ExpiredTokenException", "AuthorizationHeaderMalformed":
		return "auth"
	case "NoSuchKey", "NoSuchVersion", "NoSuchBucket", "NoSuchUpload", "NotFound":
		return "missing"
	case "PreconditionFailed", "Conflict":
		return "conflict"
	case "InvalidRequest", "InvalidArgument", "InvalidRange", "BadDigest", "MalformedXML":
		return "request"
	case "RequestTimeout":
		return "timeout"
	case "SlowDown", "SlowDownRead", "SlowDownWrite", "Throttling", "ThrottlingException",
		"RequestLimitExceeded", "RequestThrottled":
		return "throttled"
	case "InternalError":
		if response.StatusCode == 0 {
			return "protocol" // The SDK uses this for invalid success metadata.
		}
	}
	if response.StatusCode >= 500 && response.StatusCode <= 599 {
		return "service"
	}
	if response.StatusCode >= 100 && response.StatusCode <= 599 {
		return "http"
	}
	if ctx.Err() != nil || errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) {
		return "interrupted"
	}
	var network net.Error
	if errors.As(err, &network) {
		if network.Timeout() {
			return "timeout"
		}
		return "network"
	}
	return "other"
}
