package licence

import (
	"fmt"
	"regexp"
	"strings"
)

// AIUse is a licence's rule for sending a work's text to an AI model (field ai_use).
type AIUse string

const (
	AIAllowed AIUse = "allowed" // may go to any model, within the quoting limit
	AILocal   AIUse = "local"   // only to a model on this computer
	AINone    AIUse = "none"    // never sent to a model
)

// AIUses lists the rules, most open first.
var AIUses = []AIUse{AIAllowed, AILocal, AINone}

// strictness orders the rules: a higher number sends less.
func (u AIUse) strictness() int {
	switch u {
	case AINone:
		return 2
	case AILocal:
		return 1
	}
	return 0
}

// Valid reports whether u is one of the three rules.
func (u AIUse) Valid() bool { return u == AIAllowed || u == AILocal || u == AINone }

// Line is the rule in one line for the licence details.
func (u AIUse) Line() string {
	switch u {
	case AINone:
		return "AI: never sent"
	case AILocal:
		return "AI: only to a model on this computer"
	}
	return "AI: may be sent"
}

// aiDefault is the rule a kind gives when the licence states none: Free to use, Open and Free to read
// may go to a model (within the quoting limit, which Export holds); a personal copy only to a model on
// this computer, as the gate always had it.
func (l Licence) aiDefault() AIUse {
	if l.Kind() == KindPersonal {
		return AILocal
	}
	return AIAllowed
}

// AI is the rule that holds for the licence's book, as the gate applies it. A rule that sends more
// than the kind gives (a personal copy marked "allowed") holds only when the person confirmed
// permission from the rights holder, or the work is their own; words read from a file never loosen.
func (l Licence) AI() AIUse {
	d := l.aiDefault()
	if !l.AIUse.Valid() {
		return d
	}
	if l.AIUse.strictness() >= d.strictness() || l.Type == OwnWork || l.AIConfirmed != "" {
		return l.AIUse
	}
	return d
}

// AIStated is the rule the licence states itself, for text of Bibles and reference works, which the gate
// has never held back as personal copies: only a stated rule that sends less than "allowed" counts, and
// an empty one gives "allowed".
func (l Licence) AIStated() AIUse {
	if l.AIUse == AINone || l.AIUse == AILocal {
		return l.AIUse
	}
	return AIAllowed
}

// AILine is the rule in one line.
func (l Licence) AILine() string { return l.AI().Line() }

// WithAI returns the licence with the person's rule. A rule that sends less than the one now holding
// can always be set. One that sends more is accepted for the person's own work, or when they confirm
// they have permission from the rights holder; the confirmation is recorded with its date (today,
// as 2006-01-02).
func (l Licence) WithAI(use AIUse, permission bool, today string) (Licence, error) {
	return l.withAI(l.AI(), use, permission, today)
}

// WithWorkAI is WithAI for a Bible or reference work, whose rule in force is AIStated.
func (l Licence) WithWorkAI(use AIUse, permission bool, today string) (Licence, error) {
	return l.withAI(l.AIStated(), use, permission, today)
}

func (l Licence) withAI(cur, use AIUse, permission bool, today string) (Licence, error) {
	if !use.Valid() {
		return l, fmt.Errorf("licence: ai_use must be allowed, local or none, not %q", use)
	}
	if use.strictness() < cur.strictness() {
		if l.Type != OwnWork && !permission {
			return l, fmt.Errorf("licence: the rule is %q; to send more than that, confirm you have permission from the rights holder", strings.TrimPrefix(cur.Line(), "AI: "))
		}
		l.AIConfirmed = today
	}
	l.AIUse = use
	return l, nil
}

// ---- reading the words ----

var (
	htmlTagRe  = regexp.MustCompile(`<[^>]*>`)
	sentenceRe = regexp.MustCompile(`[^.;!?\n]+(?:[.;!?]+|\n|$)`)

	// aiTermRe finds the words that speak of AI. "AI", "TDM" and "LLM" count only in capitals.
	aiTermRe = regexp.MustCompile(`(?i:\bartificial[- ]intelligence\b|\bmachine[- ]learning\b|\bgenerative\b|\blarge language models?\b|\bchat-?bots?\b|\bchatgpt\b|\btext[- ]and[- ]data[- ]mining\b|\bdata[- ]mining\b|\btext mining\b|\bneural networks?\b|\bmodel training\b)|\bA\.I\.|\bAIs?\b|\bTDM\b|\bLLMs?\b`)

	// aiAllowRe finds words that plainly allow it.
	aiAllowRe = regexp.MustCompile(`(?i)\b(?:without\s+(?:requesting|asking(?:\s+for)?|needing|seeking|any|prior)\s+(?:any\s+)?(?:permission|consent|approval)|(?:may|can|are\s+free\s+to|are\s+welcome\s+to|are\s+allowed\s+to|are\s+permitted\s+to|feel\s+free\s+to)\s+(?:freely\s+)?(?:send|feed|use|upload|submit|share|pass|give)|permitted|(?:is|are)\s+(?:allowed|welcome)|welcome\s+to|no\s+(?:permission|restriction)s?\s+(?:is\s+|are\s+)?(?:needed|required))`)

	// aiForbidRe finds words that forbid or reserve it.
	aiForbidRe = regexp.MustCompile(`(?i)\b(?:no|not|never|without|prohibit(?:s|ed|ion)?|forbid(?:s|den)?|disallow(?:s|ed)?|ban(?:s|ned)?|may\s+not|must\s+not|shall\s+not|cannot|can't|don't|do\s+not|does\s+not|reserve[sd]?|opt[- ]?out|exclud(?:e|es|ed|ing)|restrict(?:s|ed|ion|ions)?|unauthori[sz]ed|only\s+with\s+(?:written\s+)?permission)\b`)

	// aiPermissionRe is the "without requesting permission" kind of phrase, taken out before looking for a "no" or "without".
	aiPermissionRe = regexp.MustCompile(`(?i)\bwithout\s+(?:requesting|asking(?:\s+for)?|needing|seeking|any|prior)\s+(?:any\s+)?(?:permission|consent|approval)|\bno\s+(?:permission|restriction)s?\s+(?:is\s+|are\s+)?(?:needed|required)`)
)

// maxAIWords is the most of the quoted words kept in the record.
const maxAIWords = 600

// ReadAI looks in a rights statement or terms for words about AI: use of the text by AI, machine learning,
// training, or text and data mining (TDM). Words forbidding or reserving it give none; words plainly allowing
// it give allowed; any other mention gives local, until the person confirms. words holds the sentences that
// were read, word for word. use is empty when the text says nothing about AI.
func ReadAI(text string) (use AIUse, words string) {
	text = strings.ReplaceAll(htmlTagRe.ReplaceAllString(text, " "), "&nbsp;", " ")
	var forbid, allow, other []string
	seen := map[string]bool{}
	for _, s := range sentenceRe.FindAllString(text, -1) {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || !aiTermRe.MatchString(s) || seen[s] {
			continue
		}
		seen[s] = true
		allowed := aiAllowRe.MatchString(s)
		rest := aiPermissionRe.ReplaceAllString(s, " ")
		switch {
		case aiForbidRe.MatchString(rest):
			forbid = append(forbid, s)
		case allowed:
			allow = append(allow, s)
		default:
			other = append(other, s)
		}
	}
	pick := func(u AIUse, ss []string) (AIUse, string) {
		w := strings.Join(ss, " ")
		if len(w) > maxAIWords {
			w = strings.TrimSpace(w[:maxAIWords]) + " …"
		}
		return u, w
	}
	switch {
	case len(forbid) > 0:
		return pick(AINone, forbid)
	case len(allow) > 0 && len(other) == 0:
		return pick(AIAllowed, allow)
	case len(allow)+len(other) > 0:
		return pick(AILocal, append(allow, other...))
	}
	return "", ""
}

// WithAIWords adds what ReadAI finds in text to the licence. Words that allow it are kept as a record
// but never send more than the kind gives (see AI); a licence the person set is not changed.
func (l Licence) WithAIWords(text string) Licence {
	if l.AIConfirmed != "" || l.Origin == ByUser {
		return l
	}
	if use, words := ReadAI(text); use != "" {
		l.AIUse, l.AIWords = use, words
	}
	return l
}
