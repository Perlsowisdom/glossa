package plugin

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// jargon is what the interface's own tests keep out of Glossa's words (command names, snake_case names,
// stray code values); plugin words get the same check.
var jargon = regexp.MustCompile(`[a-z]+_[a-z]+|\b[a-z]+\.[a-z_]+\(|\bundefined\b|\bnull\b|\bNaN\b|\[object|<[a-zA-Z/!]|&[a-z]+;`)

// CheckWords says what is wrong with a piece of text a plugin wants Glossa to show, or "" when it is fine:
// not empty, short enough, and in plain words (no markup, no code names).
func CheckWords(what, text string, max int) string {
	t := strings.TrimSpace(text)
	switch {
	case t == "":
		return what + " is empty."
	case utf8.RuneCountInString(t) > max:
		return fmt.Sprintf("%s is too long: %d characters, and %d is the most.", what, utf8.RuneCountInString(t), max)
	case jargon.MatchString(t):
		return what + " has code or markup in it. Use plain words."
	}
	return ""
}

// DescribePerms says each permission in plain words, in the order given. An unknown one is said plainly too.
func DescribePerms(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		out = append(out, DescribePerm(s))
	}
	return out
}

// DescribePerm is one permission in plain words, as the install screen shows it.
func DescribePerm(s string) string {
	p, err := ParsePerm(s)
	if err != nil {
		return "Something Glossa doesn't know (" + s + ")."
	}
	switch p.Kind {
	case PermItemsRead:
		return "Read your notes, sermons, documents and book highlights, and the titles and authors of your books."
	case PermItemsWrite:
		return "Read and change your notes and sermons. It can't delete anything."
	case PermLinks:
		return "Remember which of your items match which items outside Glossa."
	case PermFolder:
		return "Read and write files in one folder you choose. It can't delete or rename them."
	case PermFolderRead:
		return "Read the files in one folder you choose. It can't change, delete or rename them."
	case PermBooksAdd:
		return "Add books to your library from files it gets for you, the same way you add one yourself. It can't change or remove a book."
	case PermBooksFile:
		return "Read your books' files, to send them somewhere. A book whose licence lets it be shared goes as it is. A personal copy goes only after Glossa asks you, each time or once for good, and never if its licence forbids keeping a copy."
	case PermTextRead:
		return "Read Bible and book text in your library, within each book's licence."
	case PermFolderSync:
		return "Keep Glossa's encrypted sync files in one folder you choose: make, replace and delete them there. It sees only their names and scrambled contents, and nothing outside that folder."
	case PermSecret:
		return "Keep one key or password in your computer's password store."
	case PermSettings:
		return "Keep its own settings."
	case PermSync:
		return "Join \"Sync now\" and the sync when Glossa opens."
	case PermCite:
		return "Offer sources for you to cite in your writing. It tells Glossa about them and can't change anything else."
	case PermReading:
		return "See and set where you are in your books, and how long you read."
	case PermHighlightsEdit:
		return "Change the colour and the note of your highlights, and move a highlight to the bin, where you can bring it back. It can't erase one for good."
	case PermAuthOAuth:
		return "Sign you in to one online account, in your web browser, and act there only as the permissions below allow. It never sees your password or the sign-in keys, which stay in your computer's password store."
	case PermLoopbackAsk:
		return "Talk to one program on this computer, at an address you type in its settings."
	case "net":
		return "Talk to " + p.Host + "."
	case "net:loopback":
		return fmt.Sprintf("Talk to a program on this computer (port %d).", p.Port)
	}
	return s
}

// Words for the plugin's state in lists.
const (
	StatusStopped = "Stopped: took too long"
)
