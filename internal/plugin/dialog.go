package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/dop251/goja"
)

// A dialog is a small form a plugin asks Glossa to show: select, text, checkbox, date, and a field-mapping list.
// The plugin gives the form as data; Glossa draws it with its own controls.

// MapRow is one row of a mapping field: an outside field, and the Glossa field the person picks for it.
type MapRow struct {
	ID    string `json:"id"`
	Label string `json:"label"` // the outside field's name
	Value string `json:"value,omitempty"`
	// Options, when set, are the Glossa fields this row can be matched to, instead of the field's own list. It is
	// how a form offers each outside field only what fits it.
	Options []Option `json:"options,omitempty"`
}

// DialogField is one line of a dialog.
type DialogField struct {
	ID      string   `json:"id"`
	Type    string   `json:"type"` // select, text, checkbox, date, mapping
	Label   string   `json:"label"`
	Help    string   `json:"help,omitempty"`
	Options []Option `json:"options,omitempty"` // select; for mapping, the Glossa fields to pick from
	Rows    []MapRow `json:"rows,omitempty"`    // mapping
	// EmptyLabel is what a mapping row says for "match it to nothing" (default "Don’t use").
	EmptyLabel string `json:"emptyLabel,omitempty"`
	Default    any    `json:"default,omitempty"`
	Required   bool   `json:"required,omitempty"`
}

// DialogSpec is a whole dialog.
type DialogSpec struct {
	Title  string        `json:"title"`
	Intro  string        `json:"intro,omitempty"`
	Fields []DialogField `json:"fields"`
	OK     string        `json:"ok,omitempty"`
	Cancel string        `json:"cancel,omitempty"`
}

// DialogRequest is a question for the person, with the number to answer it by.
type DialogRequest struct {
	ID   int        `json:"id"`
	Spec DialogSpec `json:"spec"`
}

// ParseDialog reads and checks a dialog. The error is in plain words.
func ParseDialog(raw []byte) (DialogSpec, error) {
	var d DialogSpec
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, fmt.Errorf("the form is not valid: %v", err)
	}
	if msg := CheckWords("The form's title", d.Title, 60); msg != "" {
		return d, fmt.Errorf("%s", msg)
	}
	if d.Intro != "" {
		if msg := CheckWords("The form's introduction", d.Intro, 300); msg != "" {
			return d, fmt.Errorf("%s", msg)
		}
	}
	for _, s := range []string{d.OK, d.Cancel} {
		if s != "" {
			if msg := CheckWords("A button", s, 30); msg != "" {
				return d, fmt.Errorf("%s", msg)
			}
		}
	}
	if len(d.Fields) == 0 || len(d.Fields) > 12 {
		return d, fmt.Errorf("a form has from 1 to 12 fields")
	}
	seen := map[string]bool{}
	for _, f := range d.Fields {
		if !fieldIDRe.MatchString(f.ID) || seen[f.ID] {
			return d, fmt.Errorf("the form has a missing, bad or repeated field id %q", f.ID)
		}
		seen[f.ID] = true
		if msg := CheckWords("The field "+strconv.Quote(f.Label), f.Label, 60); msg != "" {
			return d, fmt.Errorf("%s", msg)
		}
		if f.Help != "" {
			if msg := CheckWords("The help for "+strconv.Quote(f.Label), f.Help, 300); msg != "" {
				return d, fmt.Errorf("%s", msg)
			}
		}
		switch f.Type {
		case "text", "checkbox", "date":
		case "select", "mapping":
			if len(f.Options) > 200 || len(f.Options) == 0 && f.Type == "select" {
				return d, fmt.Errorf("the choice %q needs from 1 to 200 options", f.Label)
			}
			if err := checkOptions(f.Options); err != nil {
				return d, err
			}
			if f.Type == "mapping" {
				if len(f.Rows) == 0 || len(f.Rows) > 60 {
					return d, fmt.Errorf("the mapping %q needs from 1 to 60 rows", f.Label)
				}
				if f.EmptyLabel != "" {
					if msg := CheckWords("The empty choice", f.EmptyLabel, 40); msg != "" {
						return d, fmt.Errorf("%s", msg)
					}
				}
				for _, row := range f.Rows {
					if row.ID == "" || CheckWords("A row", row.Label, 80) != "" {
						return d, fmt.Errorf("a row of %q has no id or no plain label", f.Label)
					}
					if len(row.Options) > 200 || len(row.Options) == 0 && len(f.Options) == 0 {
						return d, fmt.Errorf("the row %q needs from 1 to 200 options", row.Label)
					}
					if err := checkOptions(row.Options); err != nil {
						return d, err
					}
				}
			}
		default:
			return d, fmt.Errorf("the field %q has the type %q (use select, text, checkbox, date or mapping)", f.Label, f.Type)
		}
	}
	return d, nil
}

func checkOptions(list []Option) error {
	for _, o := range list {
		if msg := CheckWords("The option "+strconv.Quote(o.Label), o.Label, 80); msg != "" {
			return fmt.Errorf("%s", msg)
		}
	}
	return nil
}

const maxReplyBytes = 64 << 10

// uiDialog is glossa.ui.dialog. It runs on the plugin's goroutine.
func (r *Runtime) uiDialog(call goja.FunctionCall) goja.Value {
	promise, resolve, reject := r.vm.NewPromise()
	fail := func(msg string) goja.Value {
		_ = reject(r.vm.NewGoError(fmt.Errorf("%s", msg)))
		return r.vm.ToValue(promise)
	}
	raw, err := r.toJSON(call.Argument(0))
	if err != nil {
		return fail("the form could not be read")
	}
	spec, err := ParseDialog(raw)
	if err != nil {
		return fail(err.Error())
	}
	r.curMu.Lock()
	inv := r.cur
	r.curMu.Unlock()
	if inv == nil {
		return fail("a question can only be asked while the person is using the plugin")
	}
	r.mu.Lock()
	r.dlgID++
	id := r.dlgID
	r.dlg[id] = dialogWaiter{resolve, reject}
	r.mu.Unlock()
	select {
	case inv.events <- Event{Kind: "dialog", Dialog: &DialogRequest{ID: id, Spec: spec}}:
	default:
		r.takeDialog(id)
		return fail("too many things are waiting for the person")
	}
	time.AfterFunc(r.lim.DialogWait, func() { r.ReplyDialog(id, nil) })
	return r.vm.ToValue(promise)
}

func (r *Runtime) takeDialog(id int) (dialogWaiter, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.dlg[id]
	delete(r.dlg, id)
	return w, ok
}

// ReplyDialog answers a question the plugin asked. values is the form's answers as JSON, or nil when the
// person closed the form without answering (the plugin then gets null).
func (r *Runtime) ReplyDialog(id int, values json.RawMessage) {
	if len(values) > maxReplyBytes {
		values = nil
	}
	r.post(func() {
		w, ok := r.takeDialog(id)
		if !ok {
			return
		}
		v := goja.Null()
		if values != nil {
			if jv, err := r.toJS(values); err == nil {
				v = jv
			}
		}
		_ = w.resolve(v)
		_, _ = r.drain(goja.Undefined())
	})
}

// uiNotice is glossa.ui.notice.
func (r *Runtime) uiNotice(call goja.FunctionCall) goja.Value {
	text := call.Argument(0).String()
	if msg := CheckWords("The notice", text, 200); msg != "" {
		panic(r.vm.NewTypeError(msg))
	}
	r.curMu.Lock()
	inv := r.cur
	r.curMu.Unlock()
	if inv != nil {
		select {
		case inv.events <- Event{Kind: "notice", Text: text}:
		default: // notices never block
		}
		return goja.Undefined()
	}
	if r.svc.Notice != nil {
		r.svc.Notice(r.m.ID, text)
	}
	return goja.Undefined()
}
