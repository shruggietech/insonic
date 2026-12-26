//go:build desktop && linux

// SPDX-License-Identifier: Apache-2.0
package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>

static gboolean notification_supported(void) {
    gpointer object_class = g_type_class_ref(ATK_TYPE_OBJECT);
    gboolean supported = g_signal_lookup("notification", ATK_TYPE_OBJECT) != 0;
    g_type_class_unref(object_class);
    return supported;
}

static gboolean announce_from_active_window(gpointer text) {
    GList *windows = gtk_window_list_toplevels();
    for (GList *item = windows; item != NULL; item = item->next) {
        GtkWindow *window = GTK_WINDOW(item->data);
        if (!gtk_window_is_active(window) || GTK_IS_DIALOG(window)) {
            continue;
        }
        AtkObject *accessible = gtk_widget_get_accessible(GTK_WIDGET(window));
        if (accessible != NULL) {
            // ATK Live Polite is 1. The signal lookup allows builds with
            // older ATK headers to use the web live region instead.
            g_signal_emit_by_name(accessible, "notification", text, 1);
        }
        break;
    }
    g_list_free(windows);
    return G_SOURCE_REMOVE;
}

static void queue_announcement(char *text) {
    g_idle_add_full(G_PRIORITY_DEFAULT_IDLE, announce_from_active_window, text, free);
}
*/
import "C"

func nativeLibraryCountAnnouncer() func(string) {
	if C.notification_supported() == 0 {
		return nil
	}
	return func(text string) {
		C.queue_announcement(C.CString(text))
	}
}
