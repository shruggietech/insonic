//go:build desktop

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/shruggietech/insonic/desktop"
	"github.com/shruggietech/insonic/internal/assistance"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/diagnostics"
	"github.com/shruggietech/insonic/internal/qualificationtiming"
	local "github.com/shruggietech/insonic/internal/runtime"
	"github.com/shruggietech/insonic/internal/workspace"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
)

func startWebviewFixture(w *workspace.Workspace) (context.CancelFunc, <-chan error, error) {
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- local.Serve(ctx, w, local.Options{Idle: qualificationtiming.Duration("fixture_idle_seconds"), Ready: ready,
			AnswerFixture: desktop.QualificationAnswer,
			AssistanceFixture: func(context.Context, assistance.Request, assistance.Config) (assistance.Proposal, error) {
				return assistance.Proposal{ContractVersion: "1", Explanation: "Deterministic current media suggestion", Query: contracts.QueryInput{Title: "Qualification assistance", Definition: contracts.QueryDefinition{Mode: "normalized", Operation: "media-list", Pagination: &contracts.QueryPagination{Limit: 5}}}}, nil
			}})
	}()
	select {
	case <-ready:
		return cancel, done, nil
	case err := <-done:
		cancel()
		if err == nil {
			err = contracts.Fail("unavailable")
		}
		return nil, nil, err
	case <-time.After(qualificationtiming.Duration("readiness_seconds")):
		cancel()
		<-done
		return nil, nil, contracts.Fail("unavailable")
	}
}

func main() {
	code := run()
	if err := nativeCOMCleanup(); err != nil {
		fmt.Fprintln(os.Stderr, "Desktop COM cleanup failed:", err)
		if code == 0 {
			code = 1
		}
	}
	if len(os.Args) == 2 && os.Args[1] == "--webview-qualification" {
		fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: process exit")
	}
	os.Exit(code)
}

func run() (exitCode int) {
	if len(os.Args) == 2 && os.Args[1] == "--native-wait-query" {
		return qualifyNativeWait()
	}
	if len(os.Args) == 2 && os.Args[1] == "--exit-qualification" {
		return qualifyNativeExit()
	}
	if len(os.Args) == 3 && os.Args[1] == "--startup-failure-qualification-child" {
		return qualifyStartupFailureChild(os.Args[2])
	}
	if len(os.Args) == 3 && os.Args[1] == "--exit-qualification-child" {
		return qualifyNativeExitChild(os.Args[2])
	}
	if len(os.Args) == 2 && os.Args[1] == "--help-qualification" {
		return qualifyHelpOnly()
	}
	smoke := len(os.Args) == 2 && os.Args[1] == "--webview-qualification"
	profile := ""
	if smoke {
		var err error
		profile, err = qualificationWebviewProfile()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	var smokePassed atomic.Bool
	var smokeTimedOut atomic.Bool
	if smoke {
		// Register first: success is emitted only after every later cleanup has
		// returned, including runtime cancellation and fixture removal.
		defer func() {
			if exitCode == 0 && smokePassed.Load() {
				json.NewEncoder(os.Stdout).Encode(map[string]any{"schema_version": contracts.Version, "native_webview": "passed", "frontend_bridge_ipc": "passed", "desktop_journeys": "passed", "ui_model_references": "passed", "audio_video_playback": "passed", "model_execution": "not-run", "ui_compact_density": "passed", "ui_daily_find": "passed", "ui_daily_answer": "passed", "ui_daily_originals": "passed", "ui_daily_import_outcome": "passed", "ui_visual_library": "passed", "ui_relationships": "passed", "ui_library_switching": "passed", "ui_jobs_recovery": "passed", "ui_management_views": "passed", "ui_modernized_views": "passed", "answer_synthesis": "deterministic-fixture"})
			}
		}()
	}
	if err := workspace.RequireSupportedHost(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if len(os.Args) == 2 && os.Args[1] == "--qualification" {
		result, err := desktop.Qualify()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		json.NewEncoder(os.Stdout).Encode(result)
		return 0
	}
	bridge := &desktop.Bridge{CLIExecutable: desktop.SiblingCLI()}
	if smoke {
		defer func() { desktop.RecordQualificationTerminal(bridge, exitCode == 0 && smokePassed.Load()) }()
	}
	var startup func(context.Context)
	var domReady func(context.Context)
	var smokeContext context.Context
	if smoke {
		directory, err := os.MkdirTemp("", "insonic-webview-*")
		if err != nil {
			return 1
		}
		defer func() {
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: fixtures")
			if err := os.RemoveAll(directory); err != nil {
				fmt.Fprintln(os.Stderr, "Desktop qualification fixture cleanup failed.")
				exitCode = 1
			}
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: fixtures complete")
		}()
		seed, err := workspace.Init(filepath.Join(directory, "seed"), "Webview qualification seed")
		if err != nil {
			return 1
		}
		bridge.Workspace = seed
		if err := desktop.ConfigureQualificationTools(seed); err != nil {
			fmt.Fprintln(os.Stderr, "Qualification companions unavailable.")
			return 1
		}
		stopSeed, seedDone, err := startWebviewFixture(seed)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Desktop seed runtime unavailable:", err)
			return 1
		}
		seedErr := desktop.PrepareWebviewQualification(bridge)
		stopSeed()
		if runtimeErr := <-seedDone; seedErr != nil || runtimeErr != nil {
			fmt.Fprintln(os.Stderr, "Desktop media qualification preparation failed:", seedErr, runtimeErr)
			return 1
		}
		restoreCtx, finishRestore := context.WithTimeout(context.Background(), qualificationtiming.Duration("admission_seconds"))
		w, err := desktop.RestoreWebviewQualification(restoreCtx, bridge, directory)
		finishRestore()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Desktop qualification restore failed:", err)
			return 1
		}
		cancel, done, err := startWebviewFixture(w)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Restored qualification runtime unavailable:", err)
			return 1
		}
		defer func() {
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: runtime")
			cancel()
			if err := <-done; err != nil {
				fmt.Fprintln(os.Stderr, "Desktop qualification runtime cleanup failed.")
				exitCode = 1
			}
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: runtime complete")
		}()
		alternate, err := workspace.Init(filepath.Join(directory, "alternate"), "Webview qualification seed alternate recording archive")
		if err != nil || desktop.ConfigureQualificationTools(alternate) != nil {
			fmt.Fprintln(os.Stderr, "Desktop alternate library setup failed.")
			return 1
		}
		stopAlternate, alternateDone, err := startWebviewFixture(alternate)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Desktop alternate library runtime unavailable:", err)
			return 1
		}
		defer func() {
			stopAlternate()
			if err := <-alternateDone; err != nil {
				fmt.Fprintln(os.Stderr, "Desktop alternate library cleanup failed.")
				exitCode = 1
			}
		}()
		switchCtx, finishSwitch := context.WithTimeout(context.Background(), qualificationtiming.Duration("admission_seconds"))
		err = desktop.PrepareSwitchQualification(switchCtx, bridge, alternate)
		finishSwitch()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Desktop alternate library fixture failed:", err)
			return 1
		}
		startup = func(ctx context.Context) {
			smokeContext = ctx
			go func() {
				select {
				case <-ctx.Done():
				case <-time.After(qualificationtiming.Duration("gui_watchdog_seconds")):
					smokeTimedOut.Store(true)
					bridge.QualificationStep("watchdog-timeout")
					wailsruntime.Quit(ctx)
				}
			}()
		}
		domReady = func(ctx context.Context) { wailsruntime.EventsEmit(ctx, "qualification") }
		bridge.SmokeResult = func(response contracts.Response) {
			if response.Error != nil {
				fmt.Fprintln(os.Stderr, response.Error.Message)
			}
			passed := response.Error == nil && response.WorkspaceID == w.Config.WorkspaceID && contracts.ValidID(response.SessionID)
			raw, _ := json.Marshal(response.Result)
			var result map[string]any
			json.Unmarshal(raw, &result)
			for _, name := range []string{"ui_library_import", "ui_metadata_date", "ui_current_assembly", "ui_audio_playback", "ui_video_source_audio_playback", "ui_cue_seek", "ui_terms", "ui_speakers", "ui_pipelines", "ui_jobs", "ui_settings", "ui_model_references", "ui_keyboard_help", "ui_offline_help_activation", "ui_explore_calendar", "ui_explore_query", "ui_explore_graph", "ui_query_assistance", "ui_compact_density"} {
				passed = passed && result[name] == "passed"
			}
			for _, name := range []string{"ui_daily_find", "ui_daily_answer", "ui_daily_originals", "ui_daily_import_outcome", "ui_visual_library", "ui_relationships", "ui_library_switching", "ui_jobs_recovery", "ui_management_views", "ui_modernized_views"} {
				passed = passed && result[name] == "passed"
			}
			smokePassed.Store(passed && !smokeTimedOut.Load())
			wailsruntime.Quit(smokeContext)
		}
	}
	if len(os.Args) == 3 && os.Args[1] == "--workspace" {
		w, err := workspace.Open(os.Args[2])
		if err != nil {
			reportDesktopStartupFailure(startupFailure("workspace", err), true, os.Stderr, saveDesktopStartupEvent, presentStartupFailure)
			return 1
		}
		bridge.Workspace = w
	}
	startHidden := desktop.QualificationStartsHidden(smoke)
	// GTK applies resize requests to the mapped window. Map the qualification
	// window only when its runner gives it an isolated virtual display.
	if smoke && runtime.GOOS == "linux" && os.Getenv("INSONIC_QUALIFICATION_XVFB") == "1" {
		startHidden = false
	}
	if err := runDesktopApplicationWithProfile(bridge, startup, domReady, startHidden, profile); err != nil {
		var record func(diagnostics.Event) (string, error) = saveDesktopStartupEvent
		if smoke {
			record = nil
		}
		reportDesktopStartupFailure(err, !smoke, os.Stderr, record, presentStartupFailure)
		return 1
	}
	if smoke {
		if !smokePassed.Load() {
			fmt.Fprintln(os.Stderr, "Native webview qualification failed.")
			return 1
		}
	}
	return 0
}
