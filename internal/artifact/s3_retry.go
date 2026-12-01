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
	"github.com/shruggietech/insonic/internal/contracts"
)

type transientS3Failure struct {
	public *contracts.Error
}

func (e transientS3Failure) Error() string { return e.public.Error() }
func (e transientS3Failure) Unwrap() error { return e.public }

// IsTransientS3Failure indicates a retryable transport or service failure
// without broadening the public error contract.
func IsTransientS3Failure(err error) bool {
	var transient transientS3Failure
	return errors.As(err, &transient)
}

func markTransientS3Failure(ctx context.Context, err error) error {
	if err != nil && ctx.Err() == nil && s3FailureMayRecover(err) {
		return transientS3Failure{contracts.Fail("unavailable")}
	}
	return err
}

func s3FailureMayRecover(err error) bool {
	response := minio.ToErrorResponse(err)
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusConflict, http.StatusPreconditionFailed:
		return false
	}
	switch response.Code {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch", "ExpiredToken",
		"ExpiredTokenException", "AuthorizationHeaderMalformed", "InvalidRequest",
		"InvalidArgument", "InvalidRange", "BadDigest", "MalformedXML":
		return false
	case "RequestError", "RequestTimeout", "Throttling", "ThrottlingException",
		"RequestLimitExceeded", "RequestThrottled", "InternalError",
		"SlowDown", "SlowDownWrite", "SlowDownRead":
		return true
	}
	switch response.StatusCode {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError,
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ECONNABORTED) {
		return true
	}
	var network net.Error
	return errors.As(err, &network) && network.Timeout()
}

// The SDK hands back the response body after its own request retry loop. A
// connection can still fail before the caller reads all acknowledged bytes.
type s3ResponseReader struct {
	ctx  context.Context
	body io.Reader
}

func (r s3ResponseReader) Read(p []byte) (int, error) {
	n, err := r.body.Read(p)
	if err == nil || err == io.EOF {
		return n, err
	}
	traceS3Failure(r.ctx, "get-body", err)
	if r.ctx.Err() != nil {
		return n, err
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "read" {
		return n, transientS3Failure{contracts.Fail("unavailable")}
	}
	return n, markTransientS3Failure(r.ctx, err)
}
