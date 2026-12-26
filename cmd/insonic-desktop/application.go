//go:build desktop

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/shruggietech/insonic/desktop"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Production and native qualification use one menu, startup and shutdown path.
func applicationOptions(bridge *desktop.Bridge, startup, domReady func(context.Context), hidden bool, profile string) *options.App {
	quit := desktop.NewQuitLifecycle(wailsruntime.Quit)
	var viewContext context.Context
	var viewMu sync.Mutex
	navigate := func(view string) {
		viewMu.Lock()
		ctx := viewContext
		viewMu.Unlock()
		if ctx == nil {
			return
		}
		switch view {
		case "minimize":
			wailsruntime.WindowMinimise(ctx)
		case "maximize":
			wailsruntime.WindowMaximise(ctx)
		case "restore":
			wailsruntime.WindowUnminimise(ctx)
			wailsruntime.WindowUnmaximise(ctx)
		default:
			wailsruntime.EventsEmit(ctx, "library-view", view)
		}
	}
	requestQuit := quit.Request
	if profile != "" {
		requestQuit = func() { fmt.Fprintln(os.Stderr, "native-exit-stage=menu-request"); quit.Request() }
	}
	middleware := desktop.HelpAssetPolicy
	if profile != "" {
		middleware = observeQualificationAssets(middleware)
	}
	app := &options.App{
		Title: "insonic", Width: 1200, Height: 800, MinWidth: 720, MinHeight: 600, StartHidden: hidden,
		Menu: desktop.ApplicationMenu(runtime.GOOS, requestQuit, navigate),
		OnStartup: func(ctx context.Context) {
			desktop.SetLibraryCountAnnouncer(bridge, nativeLibraryCountAnnouncer())
			desktop.SetPicker(bridge, func(kind string) (string, error) {
				switch kind {
				case "workspace":
					return wailsruntime.OpenDirectoryDialog(ctx, wailsruntime.OpenDialogOptions{Title: "Choose library folder"})
				case "media":
					return wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{Title: "Choose audio or video"})
				case "subtitle":
					return wailsruntime.OpenFileDialog(ctx, wailsruntime.OpenDialogOptions{Title: "Choose subtitles", Filters: []wailsruntime.FileFilter{{DisplayName: "Subtitles", Pattern: "*.srt;*.vtt;*.ass;*.ssa;*.cueson;*.json"}}})
				case "output":
					return wailsruntime.SaveFileDialog(ctx, wailsruntime.SaveDialogOptions{Title: "Export subtitles"})
				case "original-output":
					return wailsruntime.SaveFileDialog(ctx, wailsruntime.SaveDialogOptions{Title: "Save original recording"})
				}
				return "", contracts.Fail("invalid_request")
			})
			if startup != nil {
				startup(ctx)
			}
			quit.Ready(ctx)
		},
		OnDomReady: func(ctx context.Context) {
			viewMu.Lock()
			viewContext = ctx
			viewMu.Unlock()
			if domReady != nil {
				domReady(ctx)
			}
		},
		OnShutdown:  func(context.Context) { desktop.ClosePlaybackHandles(bridge) },
		AssetServer: &assetserver.Options{Assets: desktop.Assets, Middleware: middleware, Handler: desktop.PlaybackServer{Bridge: bridge}},
		Bind:        []any{bridge},
	}
	desktop.SetQualificationMenu(bridge, func(label string) bool {
		switch label {
		case "Open Library…", "Find Passages", "Library Timeline", "Back", "Forward", "Offline Help":
		default:
			return false
		}
		for _, top := range app.Menu.Items {
			if top.SubMenu == nil {
				continue
			}
			for _, item := range top.SubMenu.Items {
				if item.Label == label && item.Click != nil {
					item.Click(nil)
					return true
				}
			}
		}
		return false
	})
	if profile != "" {
		app.Windows = &windows.Options{WebviewUserDataPath: profile}
	}
	return app
}

func runDesktopApplication(bridge *desktop.Bridge, startup, domReady func(context.Context), hidden bool) error {
	return runDesktopApplicationWithProfile(bridge, startup, domReady, hidden, "")
}

// Disposable native qualification supplies its owned profile explicitly. Normal
// application launches retain the persistent Wails default.
func runDesktopApplicationWithProfile(bridge *desktop.Bridge, startup, domReady func(context.Context), hidden bool, profile string) error {
	return runDesktopApplicationWithRunner(bridge, startup, domReady, hidden, profile, desktopApplicationRunner{
		launch: wails.Run, playback: desktop.StartPlaybackTransport, closeError: nativeWebviewCloseError,
	})
}

type desktopApplicationRunner struct {
	launch     func(*options.App) error
	playback   func(*desktop.Bridge) (func(), error)
	closeError func() error
}

func runDesktopApplicationWithRunner(bridge *desktop.Bridge, startup, domReady func(context.Context), hidden bool, profile string, runner desktopApplicationRunner) error {
	stopNativeMenu := configureNativeMenu(bridge, profile != "")
	defer stopNativeMenu()
	closePlayback, err := runner.playback(bridge)
	if err != nil {
		return startupFailure("playback-transport", err)
	}
	defer func() {
		if hidden {
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: playback")
		}
		closePlayback()
		if hidden {
			fmt.Fprintln(os.Stderr, "Desktop qualification cleanup: playback complete")
		}
	}()
	if err := runner.launch(applicationOptions(bridge, startup, domReady, hidden, profile)); err != nil {
		return startupFailure("desktop-window", err)
	}
	return startupFailure("desktop-close", runner.closeError())
}
