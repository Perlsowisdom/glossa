package localapi

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// ask is a connection request waiting for the person.
type ask struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Levels []string `json:"levels"`
	Wants  string   `json:"wants"`
	Since  int64    `json:"since"`
	once   sync.Once
	ch     chan bool
}

func (a *ask) answer(allow bool) { a.once.Do(func() { a.ch <- allow }) }

// Pending lists the questions waiting for the person, oldest first.
func (s *Service) Pending() []ask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ask, 0, len(s.pending))
	for _, a := range s.pending {
		out = append(out, ask{ID: a.ID, Name: a.Name, Levels: a.Levels, Wants: a.Wants, Since: a.Since})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since < out[j].Since })
	return out
}

// Answer is the person's answer to a question from Pending or the EventAsk event.
func (s *Service) Answer(id string, allow bool) error {
	s.mu.Lock()
	a, ok := s.pending[id]
	s.mu.Unlock()
	if !ok {
		return command.Errorf("not_found", "that question is no longer waiting")
	}
	a.answer(allow)
	return nil
}

// connect asks the person and, on Allow, makes a token. denied is true when the person said no or the
// question timed out or was cancelled.
func (s *Service) connect(ctx context.Context, name string, levels []string) (token string, app App, apiErr *apiError) {
	s.mu.Lock()
	if len(s.pending) >= maxPending {
		s.mu.Unlock()
		return "", App{}, &apiError{429, "busy", "Glossa is already asking about other apps. Try again in a moment."}
	}
	a := &ask{ID: store.NewID(), Name: name, Levels: levels, Wants: Wants(levels), Since: time.Now().UnixMilli(), ch: make(chan bool, 1)}
	s.pending[a.ID] = a
	emit, front := s.emit, s.front
	s.mu.Unlock()

	if emit != nil {
		emit(EventAsk, map[string]any{"id": a.ID, "name": a.Name, "levels": a.Levels, "wants": a.Wants})
	}
	if front != nil {
		front()
	}
	timer := time.NewTimer(s.approveTimeout())
	defer timer.Stop()
	allow, why := false, "timeout"
	select {
	case allow = <-a.ch:
		why = "denied"
	case <-timer.C:
	case <-ctx.Done():
		why = "gone"
	}
	s.mu.Lock()
	delete(s.pending, a.ID)
	s.mu.Unlock()
	if emit != nil {
		emit(EventAskDone, map[string]any{"id": a.ID})
	}
	if !allow {
		switch why {
		case "timeout":
			return "", App{}, &apiError{408, "timed_out", "Nobody answered in Glossa in time."}
		case "gone":
			return "", App{}, &apiError{499, "cancelled", "The request was cancelled."}
		}
		return "", App{}, &apiError{403, "denied", "The person said no."}
	}
	token, hash, err := newToken()
	if err != nil {
		return "", App{}, &apiError{500, "failed", "Could not make a token."}
	}
	app = App{ID: store.NewID(), Name: name, Levels: levels, Hash: hash, ConnectedAt: time.Now().UnixMilli()}
	s.mu.Lock()
	// An app that connects again under the same name replaces its earlier entry (and token).
	kept := s.st.Apps[:0:0]
	for _, x := range s.st.Apps {
		if x.Name != name {
			kept = append(kept, x)
		}
	}
	s.st.Apps = append(kept, app)
	err = saveState(s.Dir, s.st)
	s.mu.Unlock()
	if err != nil {
		return "", App{}, &apiError{500, "failed", "Could not save the approval."}
	}
	if emit != nil {
		emit(EventChanged, nil)
	}
	return token, app, nil
}
