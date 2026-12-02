// Package transport is what internal/sync asks of a place that keeps the encrypted sync files, and what
// it hears back (ADR 0005, ADR 0017). It is a package of its own so the plugin host can offer a sync
// plugin as a Transport without importing the sync engine, and so the engine's tests can run against it.
// A transport never sees a password, a key or plain text.
package transport

import (
	"context"
	"errors"
)

// Entry is one file or folder in a transport.
type Entry struct {
	Name string
	Dir  bool
	Size int64
}

// Errors a transport returns, and the engine acts on. Messages are in plain words because the interface
// shows them as they are.
var (
	ErrFolderMissing = errors.New("the sync folder can't be found; check that it is still there and that your sync service is running")
	ErrDiskFull      = errors.New("the disk is full")
	ErrNotExist      = errors.New("not found in the sync folder")
	ErrExists        = errors.New("already exists in the sync folder")
)

// Transport is where the encrypted files live. Names are slash-separated paths below the sync
// root ("Glossa Sync"). A transport never sees a password, a key or plain text.
type Transport interface {
	// List returns the entries of a folder. A folder that does not exist is empty, but a transport
	// whose whole location is gone returns ErrFolderMissing.
	List(ctx context.Context, dir string) ([]Entry, error)
	// Read returns a file, or ErrNotExist.
	Read(ctx context.Context, name string) ([]byte, error)
	// Create writes a new file all at once, so a reader never sees half of it, and refuses to
	// replace one that exists (ErrExists).
	Create(ctx context.Context, name string, data []byte) error
	// Replace renames a file in one step, replacing a file already at the new name, so a reader sees the
	// old file or the new one and never neither (ErrNotExist if from is missing).
	Replace(ctx context.Context, from, to string) error
	// Remove deletes a file. A file that is not there is not an error.
	Remove(ctx context.Context, name string) error
	// RemoveAll deletes a folder and everything in it.
	RemoveAll(ctx context.Context, dir string) error
}

// RootName is the folder Glossa makes inside the folder the user chose.
const RootName = "Glossa Sync"
