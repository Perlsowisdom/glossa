package main

import (
	"errors"
	"os"
	"os/exec"

	"github.com/Perlsowisdom/glossa/internal/windowlink"
)

// OpenWebBrowser opens the web browser (ADR 0033). On Windows it is a Glossa window in its own process;
// elsewhere it is, for now, the computer's usual browser.
func (a *App) OpenWebBrowser() error {
	if a.mode != windowlink.Main {
		return errors.New("the web browser opens from the main window")
	}
	if !hasBrowserWindow {
		return openExternal(a.ctx, "https://duckduckgo.com/", false)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--window", string(windowlink.Browser))
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap it; the window outlives this call
	return nil
}
