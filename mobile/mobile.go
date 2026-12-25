// Package mobile is the Go core as a phone app sees it (ADR 0008): the native shell starts it once and
// passes the interface's Run(command, json) calls through. gomobile builds it, so the exported API uses
// only types gomobile can carry.
package mobile

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/all"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
	foldersync "github.com/Perlsowisdom/glossa/internal/sync"
)

// Events carries what the core tells the interface; data is JSON.
type Events interface {
	Emit(name, data string)
}

// Core is the running core.
type Core struct {
	ctx  context.Context
	stop context.CancelFunc
	reg  *command.Registry
	env  *command.Env
	wg   sync.WaitGroup
}

// memoryLimit is lower than the desktop's, because a phone ends apps that grow large (ADR 0008).
const memoryLimit = 200 << 20

// Start opens the library in dataDir. timeZone is the phone's zone name, such as "America/Chicago":
// Go on Android does not find it by itself. events may be nil.
//
// Keys for online services are kept in memory only, until the shell offers the Android keystore.
func Start(dataDir, timeZone string, events Events) (*Core, error) {
	debug.SetMemoryLimit(memoryLimit)
	if loc, err := time.LoadLocation(timeZone); err == nil && timeZone != "" {
		time.Local = loc
	}
	s, err := store.Open(filepath.Join(dataDir, "library.db"))
	if err != nil {
		return nil, err
	}
	reg, plugins, _ := all.RegistryFull(dataDir, secrets.NewMemory())
	emit := func(name string, data any) {
		if events == nil {
			return
		}
		b, err := json.Marshal(data)
		if err != nil {
			log.Printf("event %s: %v", name, err)
			return
		}
		events.Emit(name, string(b))
	}
	if plugins != nil {
		plugins.Emit = emit
	}
	ctx, stop := context.WithCancel(foldersync.WithEmitter(assistant.WithEmitter(context.Background(), emit), emit))
	c := &Core{ctx: ctx, stop: stop, reg: reg, env: &command.Env{Store: s}}
	// Books added before the app was last closed may still need indexing.
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		if _, err := c.run("search.index", nil); err != nil && ctx.Err() == nil {
			log.Printf("search.index: %v", err)
		}
	}()
	return c, nil
}

// Commands describes every command, as a JSON list.
func (c *Core) Commands() (string, error) {
	b, err := json.Marshal(c.reg.List())
	return string(b), err
}

// Run runs a command with JSON parameters and returns its JSON result.
func (c *Core) Run(id, params string) (string, error) {
	res, err := c.run(id, json.RawMessage(params))
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(res)
	return string(b), err
}

// run turns a panic into an error: in a phone app it would otherwise end the whole process.
func (c *Core) run(id string, params json.RawMessage) (res any, err error) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("command %s: %v\n%s", id, p, debug.Stack())
			err = fmt.Errorf("something went wrong in %s", id)
		}
	}()
	return c.reg.Run(c.ctx, c.env, id, params)
}

// Close ends background work and closes the library.
func (c *Core) Close() {
	c.stop()
	c.wg.Wait()
	if _, err := c.reg.Run(context.Background(), c.env, "search.cancel", nil); err != nil {
		log.Printf("search.cancel: %v", err)
	}
	c.reg.Close()
	if err := c.env.Store.Close(); err != nil {
		log.Printf("close library: %v", err)
	}
}
