package plugin

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"sort"
	"strings"
)

// Uploads: a request body that is a file Glossa holds (a handle), or a multipart body made of text and handles. The bytes
// are never turned into a JS string and never copied: the body is read from the held bytes in pieces as it is sent.

const maxMultipartParts = 16

// uploadKinds says how many of the body kinds a request uses.
func uploadKinds(in FetchInit) int {
	n := 0
	if in.Body != "" {
		n++
	}
	if in.BodyBytes != nil {
		n++
	}
	if in.Multipart != nil {
		n++
	}
	return n
}

// checkUpload refuses a request that mixes body kinds or sends a file with GET or HEAD.
func checkUpload(method string, in FetchInit) error {
	if uploadKinds(in) > 1 {
		return errors.New("a request can have a body, a bodyBytes or a multipart, not more than one")
	}
	if (in.BodyBytes != nil || in.Multipart != nil || in.bodyRaw != nil || in.parts != nil) && (method == "GET" || method == "HEAD") {
		return fmt.Errorf("a %s request can't send a file", method)
	}
	return nil
}

// resolveUpload looks up the handles of a request in the bytes this runtime holds, and checks the size. It is called before the
// request is made, on the plugin's own thread, so a handle from another call or a made-up one stops the call there.
func (r *Runtime) resolveUpload(in *FetchInit) error {
	method := strings.ToUpper(in.Method)
	if err := checkUpload(method, *in); err != nil {
		return err
	}
	get := func(b *Bytes) ([]byte, error) {
		raw, ok := r.held.get(b.Handle)
		if !ok {
			return nil, errors.New("that is not data Glossa gave this plugin")
		}
		return raw, nil
	}
	switch {
	case in.BodyBytes != nil:
		raw, err := get(in.BodyBytes)
		if err != nil {
			return err
		}
		if int64(len(raw)) > maxUpload {
			return errors.New("what was to be sent is too big")
		}
		in.bodyRaw = raw
		if raw == nil {
			in.bodyRaw = []byte{}
		}
	case in.Multipart != nil:
		mp := in.Multipart
		if len(mp.Parts) == 0 || len(mp.Parts) > maxMultipartParts {
			return fmt.Errorf("a multipart body has 1 to %d parts", maxMultipartParts)
		}
		var total int64
		for _, p := range mp.Parts {
			if (p.Text == nil) == (p.Bytes == nil) {
				return errors.New("each part has either text or bytes, not both and not neither")
			}
			part := mpPart{headers: p.Headers}
			if p.Text != nil {
				part.data = []byte(*p.Text)
			} else {
				raw, err := get(p.Bytes)
				if err != nil {
					return err
				}
				part.data = raw
			}
			total += int64(len(part.data))
			if total > maxUpload {
				return errors.New("what was to be sent is too big")
			}
			in.parts = append(in.parts, part)
		}
	}
	return nil
}

// uploadBody makes the body of one attempt: a reader over the held bytes, its length and its content type ("" to keep the plugin's).
// Each attempt (a retry, a redirect) gets a new reader.
func uploadBody(in FetchInit) (func() io.Reader, int64, string, error) {
	if in.bodyRaw != nil {
		raw := in.bodyRaw
		return func() io.Reader { return bytes.NewReader(raw) }, int64(len(raw)), "", nil
	}
	if in.parts == nil {
		return nil, 0, "", nil
	}
	kind := "related"
	boundary := ""
	if in.Multipart != nil {
		if t := strings.ToLower(in.Multipart.Type); t != "" {
			kind = t
		}
		boundary = in.Multipart.Boundary
	}
	if kind != "related" && kind != "form-data" && kind != "mixed" {
		return nil, 0, "", errors.New(`a multipart type is "related", "form-data" or "mixed"`)
	}
	if boundary == "" {
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return nil, 0, "", err
		}
		boundary = "glossa" + hex.EncodeToString(b)
	} else if err := multipart.NewWriter(io.Discard).SetBoundary(boundary); err != nil {
		return nil, 0, "", errors.New("that multipart boundary is not allowed")
	}
	delim := []byte("--" + boundary)
	var segs [][]byte
	for i, p := range in.parts {
		if bytes.Contains(p.data, delim) {
			return nil, 0, "", errors.New("a part contains the multipart boundary; choose another boundary")
		}
		var h bytes.Buffer
		if i > 0 {
			h.WriteString("\r\n")
		}
		h.Write(delim)
		h.WriteString("\r\n")
		names := make([]string, 0, len(p.headers))
		hdr := map[string]string{}
		for k, v := range p.headers {
			if strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(v, "\r\n") || strings.TrimSpace(k) == "" {
				return nil, 0, "", errors.New("a part header has a line break or a colon in it")
			}
			ck := textproto.CanonicalMIMEHeaderKey(k)
			hdr[ck] = v
			names = append(names, ck)
		}
		sort.Strings(names)
		for _, k := range names {
			h.WriteString(k + ": " + hdr[k] + "\r\n")
		}
		h.WriteString("\r\n")
		segs = append(segs, h.Bytes(), p.data)
	}
	segs = append(segs, []byte("\r\n--"+boundary+"--\r\n"))
	var n int64
	for _, s := range segs {
		n += int64(len(s))
	}
	if n > maxUpload+1<<20 {
		return nil, 0, "", errors.New("what was to be sent is too big")
	}
	ct := mime.FormatMediaType("multipart/"+kind, map[string]string{"boundary": boundary})
	return func() io.Reader {
		rs := make([]io.Reader, len(segs))
		for i, s := range segs {
			rs[i] = bytes.NewReader(s)
		}
		return io.MultiReader(rs...)
	}, n, ct, nil
}
