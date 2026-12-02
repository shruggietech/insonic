// SPDX-License-Identifier: Apache-2.0
package runtime

import (
	"github.com/shruggietech/insonic/internal/contracts"
	"strings"
	"time"
)

// OperationTimeout gives bounded configuration, artifact, media and model work enough time for
// selected storage and tools while retaining each caller's ordinary timeout.
func OperationTimeout(operation string, ordinary time.Duration) time.Duration {
	switch operation {
	case "speakers.discover", "speakers.hypotheses", "speakers.resolve", "speakers.apply", "speakers.retract", "speakers.run":
		return 65 * time.Second
	case "answers.prepare":
		// Preserve the elected maximum of sixty seconds plus response cleanup.
		return 65 * time.Second
	case "answers.show", "answers.export", "answers.validate":
		return 25 * time.Second
	case "graph.publish", "graph.rebuild":
		// Full-library publication writes one atomic projection and can take minutes.
		return 10 * time.Minute
	}

	if operation == "query.run" || operation == "query.explain" {
		// Native engines allow twenty seconds, and the first read may also
		// publish the current projection. Keep both under one bounded RPC.
		return 25 * time.Second
	}
	if strings.HasPrefix(operation, "workers.") || operation == "processing.readiness" || operation == "setup.readiness" || operation == "doctor" {
		return 65 * time.Second
	}
	if operation == "query.services" {
		return 35 * time.Second
	}
	if operation == "query.assist" || operation == "query.assistance-test" {
		return 90 * time.Second
	}
	if contracts.ConfigurationOperation(operation) || contracts.DesktopOperation(operation) || strings.HasPrefix(operation, "recordings.") || strings.HasPrefix(operation, "artifacts.") || strings.HasPrefix(operation, "media.") || strings.HasPrefix(operation, "models.") {
		return 10 * time.Minute
	}
	return ordinary
}
