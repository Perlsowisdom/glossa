package plugin

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// A "loopback" settings field takes the address of a program on this computer, typed by the person (for
// example Any's, when it is not at one of its usual ports). Typing it is what allows the plugin to talk to
// that one port: the plugin must have asked for net:loopback:ask, nothing else on this computer opens, and an
// address on another computer is never accepted.

// Errors CleanLoopback gives, in plain words.
var (
	ErrNotAddress = errors.New("that is not an address. Enter it like 127.0.0.1:31310")
	ErrNotLocal   = errors.New("Glossa only talks to programs on this computer, and that address is not on this computer. Use 127.0.0.1 or localhost")
)

// CleanLoopback reads what was typed (127.0.0.1:31310, localhost:31310, http://127.0.0.1:31310) and returns
// "host:port" with the host 127.0.0.1 or localhost. A port is required. Anything not on this computer is
// refused, and so is a name or password in the address.
func CleanLoopback(s string) (string, int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", 0, ErrNotAddress
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", 0, ErrNotAddress
	}
	if p := strings.Trim(u.Path, "/"); p != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", 0, ErrNotAddress
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if host == "" || port == "" {
		return "", 0, ErrNotAddress
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", 0, ErrNotAddress
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", 0, ErrNotLocal
	}
	if host != "localhost" {
		host = "127.0.0.1" // every loopback address is this computer; plugins use plain 127.0.0.1
	}
	return host + ":" + strconv.Itoa(n), n, nil
}
