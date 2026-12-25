// Package webaddr reads what a person types in the web browser's address bar (ADR 0033).
package webaddr

import (
	"net"
	"net/url"
	"strings"
)

// Search is the search page used for words that are not an address.
const Search = "https://duckduckgo.com/?q="

// Resolve turns typed text into the address to open: a web address as it is, a bare host such as
// "faith.tools" with https in front, and anything else as a search. Only http and https addresses are
// returned, so the address bar cannot open files or run scripts. Empty input gives "".
func Resolve(typed string) string {
	s := strings.TrimSpace(typed)
	if s == "" {
		return ""
	}
	if IsWeb(s) {
		return s
	}
	if !strings.Contains(s, "://") && !strings.ContainsAny(s, " \t\r\n") {
		if u, err := url.Parse("https://" + s); err == nil && u.User == nil && isHost(u.Hostname()) {
			return u.String()
		}
	}
	return Search + url.QueryEscape(s)
}

// IsWeb reports whether s is a complete http or https address.
func IsWeb(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// isHost says whether a name typed without a scheme is meant as a host: localhost, an IP address, or
// dotted labels ending in letters, so that "3.16" and "John" are searched for.
func isHost(h string) bool {
	if h == "localhost" || net.ParseIP(h) != nil {
		return true
	}
	dot := strings.LastIndexByte(h, '.')
	if dot <= 0 || len(h)-dot < 3 {
		return false
	}
	for _, r := range h[dot+1:] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return true
}
