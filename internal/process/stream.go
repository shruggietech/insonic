// SPDX-License-Identifier: Apache-2.0
package process

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

// Stream sends stdout directly to an owned writer without retaining decoded
// media in the process supervisor. The writer must honor the caller context
// when applying backpressure. Stderr remains bounded by Spec.MaxOutput.
func Stream(ctx context.Context, spec Spec, output io.Writer) (CaptureResult, error) {
	result := CaptureResult{ExitCode: -1}
	if !filepath.IsAbs(spec.Executable) || spec.MaxOutput < 1 || spec.MaxOutput > 16<<20 || output == nil {
		return result, contracts.Fail("invalid_request")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if ctx.Err() != nil {
		return result, contracts.Fail("cancelled")
	}
	command := exec.Command(spec.Executable, spec.Args...)
	command.Dir, command.Env, command.Stdin = spec.Directory, childEnvironment(spec), spec.Input
	command.WaitDelay = time.Second
	Hide(command, false)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return result, contracts.Fail("operation_failed")
	}
	defer stdout.Close()
	stderr := &bounded{limit: spec.MaxOutput, cancel: cancel}
	command.Stderr = stderr
	tree, err := startTree(command)
	if err != nil {
		// Windows job setup can fail before Cmd.Start takes ownership.
		command.Stdout.(io.Closer).Close()
		return result, contracts.Fail("operation_failed")
	}
	result.Started = true
	defer tree.Close()
	finished, supervised := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(supervised)
		select {
		case <-ctx.Done():
			tree.Kill()
			stdout.Close()
		case <-finished:
		}
	}()
	// Drain our stdout pipe before Wait can close it. A decoder can exit with
	// valid tail bytes while the consumer is paused for inference. WaitDelay
	// still bounds os/exec's owned stdin and stderr copiers.
	_, copyErr := io.Copy(output, stdout)
	copyFailed := copyErr != nil && ctx.Err() == nil
	if copyErr != nil {
		cancel()
	}
	err = command.Wait()
	close(finished)
	<-supervised
	result.Stderr, result.Truncated = stderr.bytes, stderr.exceeded
	if command.ProcessState != nil {
		result.ExitCode = command.ProcessState.ExitCode()
	}
	if copyFailed {
		return result, contracts.Fail("operation_failed")
	}
	if stderr.exceeded {
		return result, contracts.Fail("output_limit")
	}
	if ctx.Err() != nil {
		return result, contracts.Fail("cancelled")
	}
	if err == nil && spec.WaitForDescendants {
		observation, waitErr := waitDescendants(ctx, tree)
		result.Descendants = &observation
		err = waitErr
		if waitErr != nil {
			tree.Kill()
		}
	}
	if err != nil {
		return result, contracts.Fail("operation_failed")
	}
	return result, nil
}
