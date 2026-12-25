// Package all builds the registry with every Glossa command, so the CLI, the MCP server and the
// desktop app offer exactly the same features.
package all

import (
	"path/filepath"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/atlas"
	"github.com/Perlsowisdom/glossa/internal/audio"
	"github.com/Perlsowisdom/glossa/internal/backup"
	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/bible/repos"
	"github.com/Perlsowisdom/glossa/internal/ccel"
	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/cloudfolder"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/csl"
	"github.com/Perlsowisdom/glossa/internal/document"
	"github.com/Perlsowisdom/glossa/internal/export"
	"github.com/Perlsowisdom/glossa/internal/folder"
	"github.com/Perlsowisdom/glossa/internal/gutenberg"
	"github.com/Perlsowisdom/glossa/internal/integrations/apibible"
	"github.com/Perlsowisdom/glossa/internal/integrations/dbl"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/lists"
	"github.com/Perlsowisdom/glossa/internal/localapi"
	"github.com/Perlsowisdom/glossa/internal/logosimport"
	"github.com/Perlsowisdom/glossa/internal/meaning"
	"github.com/Perlsowisdom/glossa/internal/picture"
	"github.com/Perlsowisdom/glossa/internal/plan"
	"github.com/Perlsowisdom/glossa/internal/plugin"
	"github.com/Perlsowisdom/glossa/internal/problems"
	"github.com/Perlsowisdom/glossa/internal/reader"
	"github.com/Perlsowisdom/glossa/internal/report"
	"github.com/Perlsowisdom/glossa/internal/search"
	foldersync "github.com/Perlsowisdom/glossa/internal/sync"
	"github.com/Perlsowisdom/glossa/internal/update"
)

// Registry returns every command. dataDir is the folder holding library.db; Bible modules live in
// its modules subfolder, Bible catalogues in catalogues and search indexes in index.
func Registry(dataDir string, s secrets.Store) *command.Registry {
	r, _ := RegistryWithPlugins(dataDir, s)
	return r
}

// RegistryWithPlugins is Registry that also returns the plugin manager, for the desktop app to hear of changes.
func RegistryWithPlugins(dataDir string, s secrets.Store) (*command.Registry, *plugin.Manager) {
	r, pm, _ := RegistryFull(dataDir, s)
	return r, pm
}

// RegistryFull is RegistryWithPlugins that also returns the local API's service (ADR 0019), which only the
// desktop app attaches and starts.
func RegistryFull(dataDir string, s secrets.Store) (*command.Registry, *plugin.Manager, *localapi.Service) {
	r := command.NewRegistry()
	core.Register(r)
	library.Register(r)
	library.RegisterCovers(r, dataDir)
	cloudfolder.Register(r)
	bibles := bible.NewLibrary(filepath.Join(dataDir, "modules"))
	r.OnClose(bibles.Close)
	bible.RegisterLibrary(r, bibles)
	repos.Register(r, filepath.Join(dataDir, "catalogues"), bibles)
	apibible.Register(r, s)
	dbl.Register(r, s)
	search.Register(r, dataDir)
	meaning.Register(r, dataDir, bibles)
	atlas.Register(r, dataDir)
	audio.Register(r, dataDir)
	backup.Register(r, dataDir)
	reader.Register(r)
	export.Register(r, dataDir, bibles)
	lists.Register(r)
	plan.Register(r)
	report.Register(r)
	document.Register(r)
	folder.Register(r)
	picture.Register(r)
	ccel.Register(r, filepath.Join(dataDir, "ccel"))
	gutenberg.Register(r, filepath.Join(dataDir, "gutenberg"))
	logosimport.Register(r)
	assistant.Register(r, s)
	pm := plugin.Register(r, filepath.Join(dataDir, "plugins"), s, plugin.BuiltIn())
	foldersync.Register(r, s, foldersync.Locations{BooksDir: filepath.Join(dataDir, "synced-books"),
		ModulesDir: filepath.Join(dataDir, "modules"), ReleaseModule: bibles.Release, Plugins: pm})
	svc := connect.Register(r, s)
	svc.AddSyncProvider(pm.SyncSources)
	svc.AddSyncPrepare(pm.Prepare)
	csl.Register(r, filepath.Join(dataDir, "styles"))
	cite.Register(r, filepath.Join(dataDir, "styles"))
	update.Register(r) // nothing in the Store build
	problems.Register(r, dataDir)
	api := localapi.New(dataDir)
	localapi.Register(r, api)
	// A plugin with text.read gets text only through the gate MCP and the local API use, and ui.open uses the local API's open.
	pm.TextGate = func(reg *command.Registry, env *command.Env) plugin.ResultGate {
		return plugin.ResultGate(assistant.TextGate(reg, env))
	}
	// A plugin with books.file gets a book's file only after the licence check for a whole file.
	pm.FileGate = func(reg *command.Registry, env *command.Env) plugin.FileGate {
		return plugin.FileGate(assistant.BookFileGate(reg, env))
	}
	pm.Open = api.OpenPlace
	applyPolicy(r)
	return r, pm, api
}
