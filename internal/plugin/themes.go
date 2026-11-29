package plugin

import (
	"context"

	"github.com/Perlsowisdom/glossa/internal/command"
)

func checkTheme(dir string, m Manifest, r Report) Report { return r }

// ThemeInfo is an installed theme.
type ThemeInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	CSS  string `json:"css"`
}

// ThemesOut is plugin.themes' result.
type ThemesOut struct {
	Themes []ThemeInfo `json:"themes"`
}

func (m *Manager) themes(ctx context.Context, env *command.Env, _ struct{}) (ThemesOut, error) {
	return ThemesOut{Themes: []ThemeInfo{}}, nil
}
