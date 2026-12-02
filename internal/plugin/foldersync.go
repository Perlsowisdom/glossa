package plugin

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// FolderSyncID is the built-in sync plugin (plugins/foldersync): folder sync as a plugin (ADR 0017, T52a).
const FolderSyncID = "foldersync"

// The names the sync commands keep this device's sync state under (internal/sync/commands.go). They are written here too, as
// the Obsidian migration does, so this package need not import the sync engine.
const (
	syncStateFolder    = "folder"
	syncStateTransport = "transport"
)

// SyncLocation is the folder a sync plugin was told to use ("" when it has none). It reads the plugin's own folder setting on this
// device, so the person choosing another folder in the plugin's settings changes where the next sync looks.
func (m *Manager) SyncLocation(ctx context.Context, env *command.Env, id string) (string, error) {
	if env == nil || env.Store == nil {
		return "", nil
	}
	return managerFolder{m, StoreSettings{Store: env.Store}}.Path(ctx, id)
}

// UseFolderSync makes the built-in folder-sync plugin the one that keeps this device's sync files, pointed at folder and turned
// on. It returns the plugin's id, the folder as the plugin keeps it and a function that puts the settings and the switch back as
// they were. Without the plugin on this device (the person removed it) the id is empty and nothing changes.
func (m *Manager) UseFolderSync(ctx context.Context, env *command.Env, folder string) (string, string, func(), error) {
	nothing := func() {}
	if env == nil || env.Store == nil {
		return "", "", nothing, nil
	}
	e, err := m.load(FolderSyncID)
	if err != nil {
		return "", "", nothing, nil
	}
	abs := folder
	if a, err := filepath.Abs(folder); err == nil {
		abs = a
	}
	st := StoreSettings{Store: env.Store}
	prev, err := st.Load(ctx, FolderSyncID, "device")
	if err != nil {
		return "", "", nothing, err
	}
	next := map[string]json.RawMessage{}
	for k, v := range prev {
		next[k] = v
	}
	next["folder"], _ = json.Marshal(abs)
	if err := st.Save(ctx, FolderSyncID, "device", next); err != nil {
		return "", "", nothing, err
	}
	wasOn := e.State.Enabled
	undo := func() {
		_ = st.Save(ctx, FolderSyncID, "device", prev)
		if !wasOn {
			_, _ = m.setEnabled(ctx, env, FolderSyncID, false)
		}
		m.invalidate(FolderSyncID)
	}
	if !wasOn {
		if _, err := m.setEnabled(ctx, env, FolderSyncID, true); err != nil {
			undo()
			return "", "", nothing, err
		}
	}
	m.invalidate(FolderSyncID)
	return FolderSyncID, abs, undo, nil
}

// migrateFolderSync moves a device whose folder sync was set up before sync plugins over to the built-in folder-sync plugin, once:
// the plugin gets the same folder and is turned on, and the sync goes on with no action: the same folder, password, device id and
// history, and no file is uploaded again. It only changes where this device's sync reads its settings from, so it is safe on
// every device and safe to run twice. A folder that is not there at that moment is kept as it is, and sync shows its usual "folder
// missing" state; nothing is ever reset. A device whose plugin was removed keeps syncing through the folder directly.
func (m *Manager) migrateFolderSync(ctx context.Context, env *command.Env) error {
	var done map[string]bool
	if !settingJSON(ctx, env.Store, migrationsKey, &done) {
		done = map[string]bool{}
	}
	if done[FolderSyncID] {
		return nil
	}
	if _, err := m.load(FolderSyncID); err != nil {
		return nil // removed on this device: sync stays as it is; tried again if the plugin is added back
	}
	folder, _, err := env.Store.SyncState(ctx, syncStateFolder)
	if err != nil {
		return err
	}
	tid, _, err := env.Store.SyncState(ctx, syncStateTransport)
	if err != nil {
		return err
	}
	if folder != "" && tid == "" {
		id, _, _, err := m.UseFolderSync(ctx, env, folder)
		if err != nil {
			return err
		}
		if id == "" {
			return nil
		}
		if err := env.Store.SetSyncState(ctx, syncStateTransport, id); err != nil { // last, so a run cut short is run again
			return err
		}
	}
	done[FolderSyncID] = true
	return saveSettingJSON(ctx, env.Store, migrationsKey, done)
}
