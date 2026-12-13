// Package cloudfolder recognises a folder that lives inside a cloud service's local folder (Google Drive for desktop,
// iCloud Drive, OneDrive, Dropbox) and finds files the cloud app has not downloaded yet. Glossa syncs and reads books
// through ordinary folders, so a cloud folder needs no sign-in: this package only tells the person which one they chose
// and what to set in that service's app. It reads well-known locations and environment variables, and Dropbox's own
// info.json, and nothing else: it never changes a cloud app's settings and never starts a download.
package cloudfolder

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Service is a cloud service whose local folder Glossa recognises.
type Service string

const (
	GoogleDrive Service = "google-drive"
	ICloud      Service = "icloud"
	OneDrive    Service = "onedrive"
	Dropbox     Service = "dropbox"
)

// OnlineOnlyMessage is what the person is told when a file is only in the cloud.
const OnlineOnlyMessage = "This file is only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app."

// Place says which cloud folder a path is in.
type Place struct {
	Service Service `json:"service"`
	Name    string  `json:"name"`
	Root    string  `json:"root"` // the cloud folder itself, as found
	Tip     string  `json:"tip"`  // one line for the person
}

// Env is everything detection looks at, so tests can describe any computer. OS is a GOOS name.
type Env struct {
	OS       string
	Home     string
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
}

// SystemEnv is this computer.
func SystemEnv() Env {
	home, _ := os.UserHomeDir()
	return Env{OS: runtime.GOOS, Home: home, Getenv: os.Getenv, ReadFile: os.ReadFile}
}

// Detect says whether p is inside a cloud folder on this computer.
func Detect(p string) (Place, bool) { return SystemEnv().Detect(p) }

type root struct {
	service Service
	segs    []string // lower-case path segments; a segment ending in * matches any name that starts that way
	as      string   // the root as written, for Place.Root
}

// Detect says whether p is inside a cloud folder. It looks at well-known places only: environment variables, folders
// under the home folder, the folders cloud apps mount, and Dropbox's info.json. It does not touch the folder itself.
func (e Env) Detect(p string) (Place, bool) {
	if strings.TrimSpace(p) == "" {
		return Place{}, false
	}
	have := e.split(p)
	// Google Drive for desktop shows "My Drive" (and "Shared drives") inside a drive letter or a mount, wherever it is.
	for i, s := range have {
		if l := strings.ToLower(s); l == "my drive" || l == "shared drives" {
			return e.place(GoogleDrive, join(have[:i+1])), true
		}
	}
	for _, r := range e.roots() {
		if len(r.segs) > 0 && under(have, r.segs) {
			return e.place(r.service, r.as), true
		}
	}
	return Place{}, false
}

func join(segs []string) string { return strings.Join(segs, "/") }

// split turns a path into lower-case segments, whichever slash it uses. Windows and macOS ignore case in names.
func (e Env) split(p string) []string {
	p = path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if e.OS != "linux" {
		p = strings.ToLower(p)
	}
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func under(have, want []string) bool {
	if len(have) < len(want) {
		return false
	}
	for i, w := range want {
		if strings.HasSuffix(w, "*") {
			if !strings.HasPrefix(have[i], strings.TrimSuffix(w, "*")) {
				return false
			}
		} else if have[i] != w {
			return false
		}
	}
	return true
}

// roots lists the cloud folders this computer is known to have.
func (e Env) roots() []root {
	var out []root
	add := func(s Service, p string) {
		if strings.TrimSpace(p) != "" {
			out = append(out, root{service: s, segs: e.split(p), as: p})
		}
	}
	env := func(k string) string {
		if e.Getenv == nil {
			return ""
		}
		return e.Getenv(k)
	}
	home := e.Home
	under := func(rel string) string {
		return strings.TrimRight(strings.ReplaceAll(home, "\\", "/"), "/") + "/" + rel
	}
	if home != "" {
		// OneDrive: "OneDrive", and "OneDrive - Company" for a work or school account.
		add(OneDrive, under("OneDrive*"))
		add(Dropbox, under("Dropbox*"))
		add(GoogleDrive, under("Google Drive*"))
		add(ICloud, under("iCloudDrive"))
		add(ICloud, under("iCloud Drive*"))
		if e.OS == "darwin" {
			add(ICloud, under("Library/Mobile Documents"))
			add(GoogleDrive, under("Library/CloudStorage/GoogleDrive-*"))
			add(OneDrive, under("Library/CloudStorage/OneDrive-*"))
			add(Dropbox, under("Library/CloudStorage/Dropbox*"))
		}
	}
	for _, k := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} {
		add(OneDrive, env(k))
	}
	for _, p := range e.dropboxFolders() {
		add(Dropbox, p)
	}
	return out
}

// dropboxFolders reads the folders Dropbox says it uses from its info.json. Nothing is written, and nothing else of
// Dropbox's is read.
func (e Env) dropboxFolders() []string {
	if e.ReadFile == nil {
		return nil
	}
	var files []string
	switch e.OS {
	case "windows":
		for _, k := range []string{"APPDATA", "LOCALAPPDATA"} {
			if d := e.Getenv(k); d != "" {
				files = append(files, strings.TrimRight(strings.ReplaceAll(d, "\\", "/"), "/")+"/Dropbox/info.json")
			}
		}
	default:
		if e.Home != "" {
			files = append(files, strings.TrimRight(e.Home, "/")+"/.dropbox/info.json")
		}
	}
	var out []string
	for _, f := range files {
		b, err := e.ReadFile(filepath.FromSlash(f))
		if err != nil {
			continue
		}
		var info map[string]struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(b, &info) != nil {
			continue
		}
		for _, v := range info {
			if v.Path != "" {
				out = append(out, v.Path)
			}
		}
	}
	return out
}

func (e Env) place(s Service, rootAs string) Place {
	name, tip := e.describe(s)
	return Place{Service: s, Name: name, Root: rootAs, Tip: tip}
}

// describe gives a service's name and the one line of advice that suits this computer.
func (e Env) describe(s Service) (name, tip string) {
	switch s {
	case GoogleDrive:
		return "Google Drive", "This folder is in Google Drive. In Google Drive for desktop, choose \"Mirror files\" (not streaming) so the files are kept on this computer."
	case OneDrive:
		return "OneDrive", "This folder is in OneDrive. In File Explorer, right-click it and choose \"Always keep on this device\", so its files are not only in the cloud."
	case Dropbox:
		return "Dropbox", "This folder is in Dropbox. Right-click it and choose \"Make available offline\" (or keep it local), so its files are not only in the cloud."
	case ICloud:
		if e.OS == "darwin" {
			return "iCloud Drive", "This folder is in iCloud Drive. If a file shows a cloud icon, choose Download Now, so its files are kept on this Mac."
		}
		return "iCloud Drive", "This folder is in iCloud Drive. In iCloud for Windows, right-click it and choose \"Always keep on this device\", so its files are not only in the cloud."
	}
	return string(s), ""
}
