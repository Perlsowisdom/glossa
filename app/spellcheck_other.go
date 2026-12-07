//go:build !linux

package main

// enableSpellChecking does nothing here: WebView2 (Windows) and WKWebView (macOS) check spelling
// by themselves once the page asks for it with the spellcheck attribute.
func enableSpellChecking() {}
