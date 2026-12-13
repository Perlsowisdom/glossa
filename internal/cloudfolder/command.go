package cloudfolder

import (
	"context"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// Register adds cloud.check to r.
func Register(r *command.Registry) {
	r.Add(command.Define("cloud.check", "Say whether a folder is inside Google Drive, iCloud Drive, OneDrive or Dropbox, with a tip for keeping its files on this computer, and how many files in it are only in the cloud. Reads names and attributes only; nothing is downloaded or changed.", false, check))
}

// CheckParams is the folder to look at.
type CheckParams struct {
	Path string `json:"path" required:"true" desc:"Path of the folder"`
}

// CheckResult is what cloud.check found.
type CheckResult struct {
	Cloud      bool   `json:"cloud"`             // the folder is inside a cloud folder
	Service    string `json:"service,omitempty"` // google-drive, icloud, onedrive or dropbox
	Name       string `json:"name,omitempty"`    // the service's name for the person
	Tip        string `json:"tip,omitempty"`     // one line of advice
	OnlineOnly int    `json:"online_only"`       // files in the folder that are only in the cloud (the first 5000 entries)
	Message    string `json:"message,omitempty"` // what to tell the person: the tip, and a warning when files are only in the cloud
}

const scanLimit = 5000

func check(_ context.Context, _ *command.Env, p CheckParams) (CheckResult, error) {
	return CheckIn(SystemEnv(), p.Path), nil
}

// CheckIn is cloud.check for a described computer.
func CheckIn(e Env, dir string) CheckResult {
	out := CheckResult{}
	if pl, ok := e.Detect(dir); ok {
		out.Cloud, out.Service, out.Name, out.Tip, out.Message = true, string(pl.Service), pl.Name, pl.Tip, pl.Tip
	}
	if out.OnlineOnly = CountOnlineOnly(dir, scanLimit); out.OnlineOnly > 0 {
		if out.Message != "" {
			out.Message += " "
		}
		out.Message += OnlineOnlyMessage
	}
	return out
}
