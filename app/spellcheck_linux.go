//go:build linux && desktop

package main

/*
#cgo linux pkg-config: gtk+-3.0
#cgo !webkit2_41 pkg-config: webkit2gtk-4.0
#cgo webkit2_41 pkg-config: webkit2gtk-4.1
#include <stdlib.h>
#include <glib.h>
#include <webkit2/webkit2.h>

// Runs once on the GTK main thread. Wails builds its view on webkit_web_context_get_default(), so this is
// the context the page uses. A missing dictionary only means nothing is underlined; WebKitGTK says nothing.
static gboolean glossa_spell_idle(gpointer data) {
	gchar *csv = (gchar *)data;
	gchar **langs = g_strsplit(csv, ",", -1);
	WebKitWebContext *ctx = webkit_web_context_get_default();
	webkit_web_context_set_spell_checking_languages(ctx, (const gchar * const *)langs);
	webkit_web_context_set_spell_checking_enabled(ctx, TRUE);
	g_strfreev(langs);
	g_free(csv);
	return G_SOURCE_REMOVE;
}

static void glossa_enable_spell(const char *csv) {
	g_idle_add(glossa_spell_idle, g_strdup(csv));
}

// The system's language names, comma separated (the caller frees it with g_free).
static gchar *glossa_language_names(void) {
	return g_strjoinv(",", (gchar **)g_get_language_names());
}
*/
import "C"

import (
	"strings"
	"unsafe"
)

// enableSpellChecking turns spell checking on in WebKitGTK, which leaves it off until the web context
// asks for it and which Wails v2.17.0 has no option for. It is called from OnStartup, a goroutine that is
// not the GTK thread, so the work goes through g_idle_add and runs on the main loop (which Wails starts
// right after OnStartup, as it loads the first page). The spellcheck attribute still decides per field,
// so the "Check spelling" switch keeps working. Languages follow the system.
func enableSpellChecking() {
	names := C.glossa_language_names()
	list := strings.Split(C.GoString(names), ",")
	C.g_free(C.gpointer(unsafe.Pointer(names)))
	csv := C.CString(strings.Join(spellLanguages(list), ","))
	defer C.free(unsafe.Pointer(csv))
	C.glossa_enable_spell(csv)
}
