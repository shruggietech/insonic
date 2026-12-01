// SPDX-License-Identifier: Apache-2.0
package diagnostics

import "context"

// BackupS3Failure describes a failed request or transfer step using only
// generated context. It never carries an object identity or provider text.
type BackupS3Failure struct {
	Stage         string `json:"stage"`
	Side          string `json:"side,omitempty"`
	Class         string `json:"class"`
	HTTPStatus    int    `json:"http_status,omitempty"`
	ObjectOrdinal int    `json:"object_ordinal,omitempty"`
	Attempt       int    `json:"attempt,omitempty"`
}

func (f *BackupS3Failure) valid(operation string) bool {
	switch operation {
	case "backup.create", "backup.restore", "backup.show", "backup.verify":
	default:
		return false
	}
	switch f.Stage {
	case "head", "get", "get-body", "copy", "put", "multipart-list", "multipart-init",
		"multipart-part", "multipart-complete", "local-progress", "local-spool",
		"transfer-renew", "object":
	default:
		return false
	}
	switch f.Side {
	case "", "source", "destination", "bundle":
	default:
		return false
	}
	switch f.Class {
	case "auth", "missing", "conflict", "request", "throttled", "service", "http",
		"timeout", "interrupted", "network", "protocol", "cancelled", "local",
		"terminal", "exhausted", "other":
	default:
		return false
	}
	return (f.HTTPStatus == 0 || f.HTTPStatus >= 100 && f.HTTPStatus <= 599) &&
		f.ObjectOrdinal >= 0 && f.Attempt >= 0 && f.Attempt <= 3 &&
		(f.ObjectOrdinal == 0) == (f.Attempt == 0)
}

type backupS3TraceKey struct{}

type backupS3Trace struct {
	log     *Logger
	command Event
	detail  BackupS3Failure
}

func WithBackupS3Trace(ctx context.Context, log *Logger, command Event) context.Context {
	if log == nil || log.level != levels["debug"] {
		return ctx
	}
	command.DurationMS = 0
	return context.WithValue(ctx, backupS3TraceKey{}, backupS3Trace{log: log, command: command})
}

func WithBackupS3Object(ctx context.Context, ordinal, attempt int) context.Context {
	trace, ok := ctx.Value(backupS3TraceKey{}).(backupS3Trace)
	if !ok {
		return ctx
	}
	trace.detail.ObjectOrdinal, trace.detail.Attempt = ordinal, attempt
	return context.WithValue(ctx, backupS3TraceKey{}, trace)
}

func WithBackupS3Side(ctx context.Context, side string) context.Context {
	trace, ok := ctx.Value(backupS3TraceKey{}).(backupS3Trace)
	if !ok {
		return ctx
	}
	trace.detail.Side = side
	return context.WithValue(ctx, backupS3TraceKey{}, trace)
}

func BackupS3TraceEnabled(ctx context.Context) bool {
	_, ok := ctx.Value(backupS3TraceKey{}).(backupS3Trace)
	return ok
}

func TraceBackupS3Failure(ctx context.Context, stage, class string, status int) {
	trace, ok := ctx.Value(backupS3TraceKey{}).(backupS3Trace)
	if !ok {
		return
	}
	detail := trace.detail
	if stage == "head" && class == "missing" && (detail.Side == "" || detail.Side == "destination") {
		return // Conditional publication normally checks for an absent target.
	}
	detail.Stage, detail.Class, detail.HTTPStatus = stage, class, status
	trace.command.BackupS3 = &detail
	// An optional diagnostic must not alter publication, retries or acceptance.
	_ = trace.log.Write("debug", trace.command)
}
