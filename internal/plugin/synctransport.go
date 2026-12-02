package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/sync/transport"
)

// SyncTransport turns a sync plugin into the transport internal/sync uses (ADR 0017). Everything that protects the
// library stays on Glossa's side of it: the encryption, the change records, the merge and the bin rules are in
// internal/sync, and a file's bytes reach the plugin as encrypted data it can only hold and pass on (see apis_syncfolder.go).
// This adapter also checks every name before the plugin sees it and every answer before the engine sees it, so a plugin that
// is careless or wrong cannot make the sync write outside the sync folder or take a made-up listing for the truth. The sync
// engine already refuses any file whose contents do not check out, so a lying plugin cannot put wrong text in the library.
//
// The plugin answers these handlers, in the words of the Transport interface (names are slash-separated, below the sync root):
//
//	list({dir})                 -> [{name, dir, size}]
//	read({name})                -> Bytes
//	create({name, data})        -> nothing; throws code "exists" when the file is there
//	replace({from, to})         -> nothing; throws code "not_exist" when from is missing
//	remove({name})              -> nothing; a file that is not there is not an error
//	removeAll({dir})            -> nothing
//
// An error it throws may carry a `code`: not_exist, exists, folder_missing or disk_full, which are mapped to the transport's
// own errors. Any other failure reaches the person worded by Glossa.
type SyncTransport struct {
	runtime func() (*Runtime, error)
	mu      sync.Mutex // one call at a time, so the held data of one cannot be mixed with another's
}

// NewSyncTransport makes a transport over one running sync plugin.
func NewSyncTransport(rt *Runtime) *SyncTransport {
	return &SyncTransport{runtime: func() (*Runtime, error) { return rt, nil }}
}

// SyncTransport makes the transport of an installed sync plugin that is turned on. It asks the manager for the plugin's runtime
// at every call, so a plugin that was turned off, or stopped, is seen as it is.
func (m *Manager) SyncTransport(env *command.Env, id string) transport.Transport {
	return &SyncTransport{runtime: func() (*Runtime, error) {
		e, err := m.load(id)
		if err != nil {
			return nil, command.Errorf("not_found", "The plugin that keeps your sync files is not installed. Add it back in Settings → Plugins, or set sync up again.")
		}
		if e.Manifest.Kind != KindSync {
			return nil, command.Errorf("bad_params", "%s is not a sync plugin", e.Manifest.Name)
		}
		return m.runtime(env, id)
	}}
}

// syncName checks a name the engine gives the transport: the same rules the folder transport has, so a plugin never
// receives one that leaves the sync root. It returns the name cleaned, with no leading slash ("" is the root).
func syncName(name string) (string, error) {
	clean := path.Clean("/" + name)
	if strings.ContainsAny(name, "\\\x00") || strings.Contains(name, "..") || clean == "/" && name != "" && name != "." {
		return "", fmt.Errorf("bad sync file name %q", name)
	}
	return strings.TrimPrefix(clean, "/"), nil
}

// call runs one handler and gives back its answer and the runtime. The caller lets go of what was held (rt.ReleaseHeld) when
// it has the answer.
func (t *SyncTransport) call(ctx context.Context, name string, arg any) (*Runtime, json.RawMessage, error) {
	rt, err := t.runtime()
	if err != nil {
		return nil, nil, err
	}
	raw, err := rt.Call(ctx, name, arg)
	if err != nil {
		rt.ReleaseHeld()
		return nil, nil, mapSyncError(err)
	}
	return rt, raw, nil
}

// mapSyncError gives a plugin's failure the transport error the engine acts on.
func mapSyncError(err error) error {
	var pe *Error
	if errors.As(err, &pe) {
		switch pe.Code {
		case CodeNotExist:
			return transport.ErrNotExist
		case CodeExists:
			return transport.ErrExists
		case CodeFolderMissing:
			return transport.ErrFolderMissing
		case CodeDiskFull:
			return transport.ErrDiskFull
		}
	}
	return pluginError(err)
}

func (t *SyncTransport) List(ctx context.Context, dir string) ([]transport.Entry, error) {
	dir, err := syncName(dir)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rt, raw, err := t.call(ctx, "list", map[string]any{"dir": dir})
	if err != nil {
		return nil, err
	}
	defer rt.ReleaseHeld()
	var list []struct {
		Name string `json:"name"`
		Dir  bool   `json:"dir"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, command.Errorf("failed", "the sync plugin's list of files is not what Glossa expects")
	}
	var out []transport.Entry
	for _, e := range list {
		if e.Name == "" || e.Name == "." || e.Name == ".." || strings.ContainsAny(e.Name, "/\\\x00") || e.Size < 0 {
			return nil, command.Errorf("failed", "the sync plugin listed a file name Glossa cannot use")
		}
		out = append(out, transport.Entry{Name: e.Name, Dir: e.Dir, Size: e.Size})
	}
	return out, nil
}

func (t *SyncTransport) Read(ctx context.Context, name string) ([]byte, error) {
	name, err := syncName(name)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rt, raw, err := t.call(ctx, "read", map[string]any{"name": name})
	if err != nil {
		return nil, err
	}
	defer rt.ReleaseHeld()
	var b Bytes
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, command.Errorf("failed", "the sync plugin's answer to a read is not what Glossa expects")
	}
	data, err := rt.Take(b)
	if err != nil {
		return nil, command.Errorf("failed", "%v", err)
	}
	return data, nil
}

func (t *SyncTransport) Create(ctx context.Context, name string, data []byte) error {
	name, err := syncName(name)
	if err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("bad sync file name %q", name)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	rt, err := t.runtime()
	if err != nil {
		return err
	}
	defer rt.ReleaseHeld()
	b, err := rt.Hold(data)
	if err != nil {
		return command.Errorf("failed", "%v", err)
	}
	_, _, err = t.call(ctx, "create", map[string]any{"name": name, "data": b})
	return err
}

func (t *SyncTransport) Replace(ctx context.Context, from, to string) error {
	from, err := syncName(from)
	if err != nil {
		return err
	}
	to, err = syncName(to)
	if err != nil {
		return err
	}
	if from == "" || to == "" {
		return fmt.Errorf("bad sync file name %q", from+to)
	}
	return t.plain(ctx, "replace", map[string]any{"from": from, "to": to})
}

func (t *SyncTransport) Remove(ctx context.Context, name string) error {
	name, err := syncName(name)
	if err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("bad sync file name %q", name)
	}
	return t.plain(ctx, "remove", map[string]any{"name": name})
}

func (t *SyncTransport) RemoveAll(ctx context.Context, dir string) error {
	dir, err := syncName(dir)
	if err != nil {
		return err
	}
	if dir == "" {
		return errors.New("refusing to remove the whole sync folder")
	}
	return t.plain(ctx, "removeAll", map[string]any{"dir": dir})
}

// plain runs a handler that answers nothing.
func (t *SyncTransport) plain(ctx context.Context, name string, arg any) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	rt, _, err := t.call(ctx, name, arg)
	if err != nil {
		return err
	}
	rt.ReleaseHeld()
	return nil
}
