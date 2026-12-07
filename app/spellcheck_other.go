//go:build !linux || !desktop

package main

// enableSpellChecking does nothing here: WebView2 (Windows) and WKWebView (macOS) check spelling
// by themselves, and Linux builds without the desktop tag (go vet, go test) have no web view. Otherwise
// they check spelling
// once the page asks for it with the spellcheck attribute.
func enableSpellChecking() {}
