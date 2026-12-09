package command

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func dyn(id string) Command {
	return Dynamic(id, "a dynamic command", false, &Schema{Type: "object", Properties: map[string]*Schema{"n": {Type: "integer"}}},
		func(context.Context, *Env, json.RawMessage) (any, error) { return id, nil })
}

func TestReplaceAreaAddsAndRemovesCommandsWhileTheRegistryIsInUse(t *testing.T) {
	r := NewRegistry()
	r.Add(Define("note.list", "x", false, func(context.Context, *Env, struct{}) (int, error) { return 1, nil }))
	r.ReplaceArea("plugin.a.", dyn("plugin.a.one"), dyn("plugin.a.two"))
	r.ReplaceArea("plugin.b.", dyn("plugin.b.one"))
	if _, ok := r.Describe("plugin.a.two"); !ok {
		t.Fatal("not added")
	}
	if d, _ := r.Describe("plugin.a.one"); d.Params.Properties["n"].Type != "integer" {
		t.Fatalf("%+v", d.Params)
	}
	// Replacing one area leaves the others alone and drops what is no longer listed.
	r.ReplaceArea("plugin.a.", dyn("plugin.a.two"))
	if _, ok := r.Describe("plugin.a.one"); ok {
		t.Fatal("not removed")
	}
	if _, ok := r.Describe("plugin.b.one"); !ok {
		t.Fatal("another area lost a command")
	}
	if res, err := r.Run(context.Background(), &Env{}, "plugin.a.two", nil); err != nil || res != "plugin.a.two" {
		t.Fatal(res, err)
	}
	r.ReplaceArea("plugin.a.")
	if _, err := r.Run(context.Background(), &Env{}, "plugin.a.two", nil); err == nil {
		t.Fatal("a removed command ran")
	}
	// A command outside the area is a mistake.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic for a command outside the area")
			}
		}()
		r.ReplaceArea("plugin.a.", dyn("plugin.b.x"))
	}()
	// Using and changing it at the same time is safe (run with -race to see).
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				r.ReplaceArea("plugin.c.", dyn("plugin.c.x"))
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				r.List()
				_, _ = r.Run(context.Background(), &Env{}, "plugin.c.x", nil)
			}
		}()
	}
	wg.Wait()
}
