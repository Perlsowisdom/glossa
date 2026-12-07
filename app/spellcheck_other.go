//go:build !linux || !desktop

package main

// enableSpellChecking does nothing here. WebView2 (Windows) and WKWebView (macOS) check spelling by
// themselves once the page asks for it with the spellcheck attribute, and Linux builds without the
// desktop tag (go vet, go test) have no web view.
func enableSpellChecking() {}
