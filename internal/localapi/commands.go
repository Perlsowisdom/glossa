package localapi

import (
	"context"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// SettingsParams turns the API on or off.
type SettingsParams struct {
	Enable *bool `json:"enable,omitempty" desc:"Turn the local API on or off; leave out to just look"`
}

// AnswerParams is the person's answer to an app's request.
type AnswerParams struct {
	ID    string `json:"id" required:"true" desc:"The question's id, from localapi.pending or the localapi:ask event"`
	Allow bool   `json:"allow" desc:"true to allow, false to deny"`
}

// RemoveParams names an app to forget.
type RemoveParams struct {
	ID string `json:"id" required:"true" desc:"The app's id, from localapi.apps"`
}

// Register adds the commands the interface uses for Settings and the approval window. They are internal:
// no app can reach them through the API, MCP or run_command.
func Register(r *command.Registry, s *Service) {
	r.Add(
		command.Define("localapi.settings", "Show whether other apps on this computer may use the running Glossa, and where it listens; turn it on or off. Never uses the internet.", false,
			func(_ context.Context, _ *command.Env, p SettingsParams) (Status, error) {
				if p.Enable != nil {
					if err := s.SetEnabled(*p.Enable); err != nil {
						return Status{}, err
					}
				}
				return s.Status(), nil
			}),
		command.Define("localapi.apps", "List the apps that were allowed to use Glossa, with what each may do and when it connected.", false,
			func(context.Context, *command.Env, struct{}) ([]AppInfo, error) { return s.Apps(), nil }),
		command.Define("localapi.remove", "Remove a connected app: its token stops working at once.", false,
			func(_ context.Context, _ *command.Env, p RemoveParams) (struct{}, error) {
				return struct{}{}, s.Remove(p.ID)
			}),
		command.Define("localapi.pending", "List the apps waiting for the person to allow or deny them.", false,
			func(context.Context, *command.Env, struct{}) ([]ask, error) { return s.Pending(), nil }),
		command.Define("localapi.answer", "Allow or deny an app that asked to connect.", false,
			func(_ context.Context, _ *command.Env, p AnswerParams) (struct{}, error) {
				return struct{}{}, s.Answer(p.ID, p.Allow)
			}),
	)
}
