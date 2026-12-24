// SPDX-License-Identifier: Apache-2.0
package desktop

import (
	"context"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
)

// ApplicationMenu uses host-native labels without reserving a global shortcut.
// GTK's pinned adapter does not interpret Windows ampersand mnemonics.
func ApplicationMenu(host string, requestQuit func(), dispatch ...func(string)) *menu.Menu {
	label := func(title string) string {
		if host == "windows" {
			return "&" + title
		}
		return title
	}
	app := menu.NewMenu()
	file := app.AddSubmenu(label("File"))
	exit := "Exit"
	if host == "windows" {
		exit = "E&xit"
	}
	file.AddText(exit, nil, func(*menu.CallbackData) { requestQuit() })
	if len(dispatch) == 0 {
		return app
	}
	add := func(parent *menu.Menu, title, action string, shortcut *keys.Accelerator) {
		parent.AddText(title, shortcut, func(*menu.CallbackData) { dispatch[0](action) })
	}
	file.AddSeparator()
	add(file, "New Library…", "new", nil)
	add(file, "Open Library…", "open", keys.CmdOrCtrl("o"))
	add(file, "Recent Libraries…", "recent", nil)
	file.AddSeparator()
	add(file, "Import…", "import", nil)
	add(file, "Settings…", "settings", nil)
	edit := app.AddSubmenu(label("Edit"))
	for _, item := range []struct{ label, action string }{
		{"Undo", "undo"}, {"Redo", "redo"}, {"Cut", "cut"}, {"Copy", "copy"},
		{"Paste", "paste"}, {"Select All", "selectAll"},
	} {
		// Leave ordinary text shortcuts with the focused WebView control.
		add(edit, item.label, "edit:"+item.action, nil)
	}
	view := app.AddSubmenu(label("View"))
	for _, entry := range []struct{ title, route string }{
		{"Back", "back"}, {"Forward", "forward"},
		{"Library", "library"}, {"Explore", "explore"}, {"People & Terms", "people"}, {"Jobs", "jobs"},
		{"Library Overview", "overview"}, {"Library Timeline", "timeline"}, {"Library Recordings", "recordings"},
		{"Relationships", "relationships"}, {"Find Passages", "find"},
	} {
		title := entry.title
		if host == "windows" {
			// Wails uses ampersands for Win32 menu mnemonics.
			title = strings.ReplaceAll(title, "&", "&&")
		}
		add(view, title, entry.route, nil)
	}
	window := app.AddSubmenu(label("Window"))
	for _, item := range []struct{ label, action string }{
		{"Minimize", "minimize"}, {"Maximize", "maximize"}, {"Restore", "restore"},
	} {
		add(window, item.label, item.action, nil)
	}
	help := app.AddSubmenu(label("Help"))
	add(help, "Offline Help", "help", keys.Key("f1"))
	add(help, "About Insonic", "about", nil)
	return app
}

// QuitLifecycle queues a menu request until native startup provides its context.
// Wails creates menus before it invokes OnStartup asynchronously.
type QuitLifecycle struct {
	mu                    sync.Mutex
	ctx                   context.Context
	requested, dispatched bool
	quit                  func(context.Context)
}

func NewQuitLifecycle(quit func(context.Context)) *QuitLifecycle { return &QuitLifecycle{quit: quit} }

func (q *QuitLifecycle) Ready(ctx context.Context) {
	if ctx == nil {
		return
	}
	q.mu.Lock()
	if q.ctx == nil {
		q.ctx = ctx
	}
	dispatch := q.requested && !q.dispatched
	if dispatch {
		q.dispatched = true
	}
	selected := q.ctx
	q.mu.Unlock()
	if dispatch {
		q.quit(selected)
	}
}

func (q *QuitLifecycle) Request() {
	q.mu.Lock()
	q.requested = true
	dispatch := q.ctx != nil && !q.dispatched
	if dispatch {
		q.dispatched = true
	}
	selected := q.ctx
	q.mu.Unlock()
	if dispatch {
		q.quit(selected)
	}
}
