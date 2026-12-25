//go:build !windows

package main

import "log"

const hasBrowserWindow = false

// runBrowserWindow has no window of its own here yet (ADR 0033).
func runBrowserWindow(string) { log.Print("the web browser window is only on Windows so far") }
