package licence

import (
	"fmt"
	"strings"
)

// Kind is what the interface shows for a licence: one of four plain kinds, each with a sentence of
// what you may do. It only describes a licence. What a licence permits is still decided by its type,
// flags and limits (Check, and the assistant's gate), never by its kind.
type Kind string

const (
	KindFree     Kind = "free"     // Free to use: public domain, CC0, your own work
	KindOpen     Kind = "open"     // Open, with credit: CC BY, CC BY-SA, other open licences
	KindRead     Kind = "read"     // Free to read: read, quote and share as it is
	KindPersonal Kind = "personal" // Personal copy: for you only, quotes limited
)

// Kinds lists the four kinds, most open first.
var Kinds = []Kind{KindFree, KindOpen, KindRead, KindPersonal}

// Name is the kind in words.
func (k Kind) Name() string {
	switch k {
	case KindFree:
		return "Free to use"
	case KindOpen:
		return "Open, with credit"
	case KindRead:
		return "Free to read"
	}
	return "Personal copy"
}

// Sentence says what the kind lets you do.
func (k Kind) Sentence() string {
	switch k {
	case KindFree:
		return "Use it any way you like."
	case KindOpen:
		return "Share and change it; credit the source (and keep the same licence, if it says so)."
	case KindRead:
		return "Read, quote and share it as it is; don't sell it or change it."
	}
	return "For you only; quotes are limited."
}

// Tags names the conditions of a kind that apply to every licence of it, as the choosing screens
// show them before any particular licence is known.
func (k Kind) Tags() []string {
	switch k {
	case KindOpen:
		return []string{TagCredit}
	case KindRead:
		return []string{TagCredit, TagNoChanges, TagNotForSale}
	}
	return nil
}

// The small tags shown after a kind, only when they apply.
const (
	TagCredit      = "credit"
	TagSameLicence = "same licence"
	TagNoChanges   = "no changes"
	TagNotForSale  = "not for sale"
	TagAINone      = "AI never sent"
	TagAILocal     = "AI on this computer only"
)

// KindInfo is a licence's kind with its words, as the API returns it (field licence_kind).
type KindInfo struct {
	Kind     Kind     `json:"kind" enum:"free,open,read,personal" desc:"free: Free to use; open: Open, with credit; read: Free to read; personal: Personal copy"`
	Name     string   `json:"name" desc:"The kind's name, such as Free to use"`
	Sentence string   `json:"sentence" desc:"One sentence of what the kind lets you do"`
	Tags     []string `json:"tags" desc:"The conditions that apply, such as credit, same licence, no changes, not for sale, quote limit 5 pages, AI never sent"`

	AI          AIUse  `json:"ai" enum:"allowed,local,none" desc:"The rule for sending the text to an AI model: allowed, local (only a model on this computer) or none"`
	AILine      string `json:"ai_line" desc:"The AI rule in one line, such as AI: never sent"`
	AIWords     string `json:"ai_words,omitempty" desc:"The words about AI in the rights text or terms, word for word"`
	AIConfirmed string `json:"ai_confirmed,omitempty" desc:"The date the person confirmed permission from the rights holder"`

	AICapPercent float64 `json:"ai_cap_percent,omitempty" desc:"The most of the work, in percent, that may go to online AI models in ai_cap_days; left out for a work with no cap"`
	AICapDays    int     `json:"ai_cap_days,omitempty" desc:"The days the cap is counted over"`
}

// Info returns the licence's kind, its words and its tags.
func (l Licence) Info() KindInfo {
	k := l.Kind()
	ai := l.AI()
	info := KindInfo{Kind: k, Name: k.Name(), Sentence: k.Sentence(), Tags: l.Tags(),
		AI: ai, AILine: ai.Line(), AIWords: l.AIWords, AIConfirmed: l.AIConfirmed}
	if l.AICapped() {
		info.AICapPercent, info.AICapDays = l.AICap()
	}
	return info
}

// WorkInfo is Info for the text of a Bible or reference work. The gate has never held such text back as a personal copy:
// it goes to any model within the quoting limit unless the licence states a stricter AI rule (AIStated), so the line says that.
func (l Licence) WorkInfo() KindInfo {
	info := l.Info()
	info.AI = l.AIStated()
	info.AILine = info.AI.Line()
	return info
}

// personal is true for a licence that gives nothing beyond a personal copy: a purchase, a licence
// that states nothing, an unrecognised type, and another open licence that does not allow sharing.
// The assistant's gate and every other rule about personal copies use this one answer.
func (l Licence) personal() bool {
	switch l.Type {
	case PublicDomain, CreativeCommons, OwnWork:
		return false
	case OpenOther:
		return !l.Share
	}
	return true
}

// Kind works out which of the four kinds the licence is shown as. It is worked out each time, so
// records need no migration. When the licence does not say enough, the narrower kind is chosen: a
// licence is never shown as giving more than it does.
func (l Licence) Kind() Kind {
	if l.personal() {
		return KindPersonal
	}
	id := strings.ToUpper(l.SPDX)
	switch l.Type {
	case PublicDomain, OwnWork:
		return KindFree
	case CreativeCommons:
		switch {
		case strings.HasPrefix(id, "CC0"):
			return KindFree
		case strings.HasPrefix(id, "CC-BY") && !strings.Contains(id, "-NC") && !strings.Contains(id, "-ND"):
			return KindOpen
		}
		return KindRead // BY-NC, BY-ND, or no version named
	}
	return KindOpen // open_other that may be shared
}

// Tags lists the conditions of this licence, only those that apply.
func (l Licence) Tags() []string {
	k := l.Kind()
	id := strings.ToUpper(l.SPDX)
	tags := []string{}
	add := func(t string) { tags = append(tags, t) }
	if k == KindOpen || k == KindRead {
		add(TagCredit)
	}
	if k == KindOpen && strings.Contains(id, "-SA") {
		add(TagSameLicence)
	}
	if k == KindRead {
		add(TagNoChanges)
	}
	if (k == KindOpen || k == KindRead) && !l.Commercial {
		add(TagNotForSale)
	}
	switch l.AI() {
	case AINone:
		add(TagAINone)
	case AILocal:
		if k != KindPersonal { // a personal copy is local by its kind
			add(TagAILocal)
		}
	}
	if l.Export != nil {
		switch {
		case l.Export.Pages > 0:
			add(fmt.Sprintf("quote limit %d pages", l.Export.Pages))
		case l.Export.Percent > 0:
			add(fmt.Sprintf("quote limit %g%%", l.Export.Percent))
		}
	}
	return tags
}

// FromKind is the starting licence for choosing a kind: today's Defaults for the matching type, so
// choosing a kind never gives more than choosing that type did. spdx may name the exact licence;
// one that does not fit the kind is ignored.
func FromKind(k Kind, spdx string) (Licence, error) {
	id := strings.ToUpper(strings.TrimSpace(spdx))
	switch k {
	case KindFree:
		if strings.HasPrefix(id, "CC0") {
			return Defaults(CreativeCommons, spdx)
		}
		return Defaults(PublicDomain, "")
	case KindOpen:
		switch {
		case strings.HasPrefix(id, "CC-BY") && !strings.Contains(id, "-NC") && !strings.Contains(id, "-ND"):
			return Defaults(CreativeCommons, spdx)
		case id != "" && !strings.HasPrefix(id, "CC"):
			return Defaults(OpenOther, spdx)
		}
		return Defaults(CreativeCommons, "CC-BY-4.0")
	case KindRead:
		if strings.HasPrefix(id, "CC-BY") && (strings.Contains(id, "-NC") || strings.Contains(id, "-ND")) {
			return Defaults(CreativeCommons, spdx)
		}
		return Defaults(CreativeCommons, "CC-BY-NC-ND-4.0")
	case KindPersonal:
		return Defaults(PersonalPurchase, "")
	}
	return Licence{}, fmt.Errorf("licence: unknown kind %q", k)
}
