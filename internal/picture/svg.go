package picture

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// An SVG is a program as much as a picture: it can hold scripts, event handlers, links to other sites and
// references to other files. Glossa never keeps one as it came. sanitiseSVG reads it as XML and writes a new
// one from an allow-list: only the drawing elements and presentation attributes below survive, and anything that
// could run code or reach outside the file is dropped. What is stored (and so hashed and synced) is the clean copy.
//
// Dropped for good: script, style (a style sheet can import and fetch), foreignObject, animation (set, animate
// ...: they can rewrite an attribute into a link), feImage, any element in another namespace (editor extras
// such as inkscape:), every on* attribute, every attribute not listed, comments, processing instructions and
// DOCTYPE. A link (href, xlink:href) is kept only as "#id" inside the file, or as an embedded raster picture
// (data:image/png, jpeg, gif or webp, base64). url(...) in a value is kept only as url(#id). A "javascript:" or
// "data:" anywhere else drops the attribute. <a> is unwrapped: its children stay, the link goes.

const (
	svgNS   = "http://www.w3.org/2000/svg"
	xlinkNS = "http://www.w3.org/1999/xlink"
	xmlNS   = "http://www.w3.org/XML/1998/namespace"

	maxSVGDepth    = 64
	maxSVGElements = 50000
)

var svgElements = setOf("svg", "g", "defs", "symbol", "use", "title", "desc", "path", "rect", "circle", "ellipse", "line", "polyline",
	"polygon", "text", "tspan", "textPath", "image", "linearGradient", "radialGradient", "stop", "clipPath", "mask", "pattern", "marker",
	"filter", "feBlend", "feColorMatrix", "feComposite", "feFlood", "feGaussianBlur", "feMerge", "feMergeNode", "feOffset",
	"feDropShadow", "feComponentTransfer", "feFuncR", "feFuncG", "feFuncB", "feFuncA", "feMorphology", "feTurbulence")

var svgAttrs = setOf("id", "class", "d", "x", "y", "x1", "x2", "y1", "y2", "cx", "cy", "r", "rx", "ry", "fx", "fy", "width", "height",
	"points", "transform", "viewBox", "preserveAspectRatio", "version", "fill", "fill-opacity", "fill-rule", "stroke", "stroke-width",
	"stroke-opacity", "stroke-linecap", "stroke-linejoin", "stroke-miterlimit", "stroke-dasharray", "stroke-dashoffset", "opacity",
	"color", "display", "visibility", "overflow", "clip-path", "clip-rule", "mask", "filter", "marker-start", "marker-mid", "marker-end",
	"font-family", "font-size", "font-style", "font-weight", "font-variant", "text-anchor", "text-decoration", "dominant-baseline",
	"alignment-baseline", "baseline-shift", "letter-spacing", "word-spacing", "writing-mode", "dx", "dy", "rotate", "textLength",
	"lengthAdjust", "startOffset", "method", "spacing", "offset", "stop-color", "stop-opacity", "gradientUnits", "gradientTransform",
	"spreadMethod", "patternUnits", "patternContentUnits", "patternTransform", "clipPathUnits", "maskUnits", "maskContentUnits",
	"markerWidth", "markerHeight", "markerUnits", "refX", "refY", "orient", "filterUnits", "primitiveUnits", "in", "in2", "result",
	"mode", "type", "values", "stdDeviation", "dx2", "flood-color", "flood-opacity", "operator", "k1", "k2", "k3", "k4", "radius",
	"baseFrequency", "numOctaves", "seed", "slope", "intercept", "amplitude", "exponent", "tableValues", "style", "space",
	"vector-effect", "paint-order", "shape-rendering", "text-rendering", "image-rendering", "color-interpolation-filters", "lang",
	"mix-blend-mode", "isolation", "href", "xlink:href", "xml:space")

func setOf(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

var (
	urlRE       = regexp.MustCompile(`(?i)url\(\s*([^)]*)\)`)
	rasterURI   = regexp.MustCompile(`^data:image/(?:png|jpeg|gif|webp);base64,[A-Za-z0-9+/=\s]+$`)
	badScheme   = regexp.MustCompile(`(?i)(?:javascript|vbscript|data|file|https?|ftp)\s*:`)
	badStyleKey = regexp.MustCompile(`(?i)expression|behaviou?r|-moz-binding|@import|javascript|\\`)
)

// ErrBadSVG is returned for a file that is not a usable SVG.
var ErrBadSVG = errors.New("this is not a valid SVG picture")

// sanitiseSVG returns a clean copy of an SVG, and its width and height (from the viewBox, else width and height).
func sanitiseSVG(data []byte) ([]byte, int, int, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var out bytes.Buffer
	out.WriteString(xml.Header)
	type frame struct {
		name string
		skip bool // this element is dropped with everything inside it
		wrap bool // this element is unwrapped: only its children are kept
	}
	var stack []frame
	var w, h, elements int
	rootSeen := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, 0, ErrBadSVG
		}
		skipping := len(stack) > 0 && stack[len(stack)-1].skip
		switch t := tok.(type) {
		case xml.StartElement:
			elements++
			if elements > maxSVGElements || len(stack) >= maxSVGDepth {
				return nil, 0, 0, errors.New("this SVG is too complicated")
			}
			if skipping {
				stack = append(stack, frame{name: t.Name.Local, skip: true})
				continue
			}
			ns := t.Name.Space
			okNS := ns == "" || ns == svgNS
			name := t.Name.Local
			if !rootSeen {
				if !okNS || name != "svg" {
					return nil, 0, 0, ErrBadSVG
				}
			}
			if name == "a" && okNS {
				stack = append(stack, frame{name: name, wrap: true})
				continue
			}
			if !okNS || !svgElements[name] {
				stack = append(stack, frame{name: name, skip: true})
				continue
			}
			attrs := cleanAttrs(t.Attr, name)
			if !rootSeen {
				rootSeen = true
				w, h = svgSize(t.Attr)
				attrs = append([]string{`xmlns="` + svgNS + `"`, `xmlns:xlink="` + xlinkNS + `"`}, attrs...)
			}
			out.WriteString("<" + name)
			for _, a := range attrs {
				out.WriteString(" " + a)
			}
			out.WriteString(">")
			stack = append(stack, frame{name: name})
		case xml.EndElement:
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !f.skip && !f.wrap {
				out.WriteString("</" + f.name + ">")
			}
		case xml.CharData:
			if skipping || len(stack) == 0 {
				continue
			}
			f := stack[len(stack)-1]
			if f.name == "style" || f.name == "script" {
				continue
			}
			xml.EscapeText(&out, t)
		}
		// comments, directives (DOCTYPE) and processing instructions fall through: they are not copied.
	}
	if !rootSeen || len(stack) != 0 {
		return nil, 0, 0, ErrBadSVG
	}
	return out.Bytes(), w, h, nil
}

func cleanAttrs(in []xml.Attr, element string) []string {
	var out []string
	for _, a := range in {
		var name string
		switch a.Name.Space {
		case "":
			name = a.Name.Local
		case svgNS:
			name = a.Name.Local
		case xlinkNS, "xlink":
			name = "xlink:" + a.Name.Local
		case xmlNS:
			name = "xml:" + a.Name.Local
		default:
			continue // xmlns declarations and other namespaces
		}
		if name == "xmlns" || strings.HasPrefix(name, "xmlns:") || strings.HasPrefix(strings.ToLower(name), "on") || !svgAttrs[name] {
			continue
		}
		v := a.Value
		switch name {
		case "href", "xlink:href":
			v = strings.TrimSpace(v)
			if !(strings.HasPrefix(v, "#") && !strings.ContainsAny(v, " \t\r\n")) && !(element == "image" && rasterURI.MatchString(v)) {
				continue
			}
		case "style":
			if v = cleanStyle(v); v == "" {
				continue
			}
		default:
			if v = cleanValue(v); v == "" && a.Value != "" {
				continue
			}
		}
		out = append(out, name+`="`+escapeAttr(v)+`"`)
	}
	return out
}

// cleanValue keeps a plain attribute value, or "" when it names a script or a place outside the file. url(#id)
// is kept; any other url(...) drops the value.
func cleanValue(v string) string {
	if badScheme.MatchString(v) {
		return ""
	}
	for _, m := range urlRE.FindAllStringSubmatch(v, -1) {
		ref := strings.Trim(strings.TrimSpace(m[1]), `"'`)
		if !strings.HasPrefix(ref, "#") {
			return ""
		}
	}
	return v
}

// cleanStyle keeps the declarations of a style attribute that are safe.
func cleanStyle(s string) string {
	var keep []string
	for _, d := range strings.Split(s, ";") {
		d = strings.TrimSpace(d)
		if d == "" || !strings.Contains(d, ":") || badStyleKey.MatchString(d) {
			continue
		}
		if cleanValue(d) == "" {
			continue
		}
		keep = append(keep, d)
	}
	return strings.Join(keep, ";")
}

func escapeAttr(v string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(v))
	return strings.NewReplacer(`"`, "&#34;", "\n", "&#10;", "\r", "&#13;", "\t", "&#9;").Replace(b.String())
}

// svgSize reads the picture's size: the viewBox's, else width and height without units. 0 when it says none.
func svgSize(attrs []xml.Attr) (int, int) {
	var vb, wa, ha string
	for _, a := range attrs {
		switch a.Name.Local {
		case "viewBox":
			vb = a.Value
		case "width":
			wa = a.Value
		case "height":
			ha = a.Value
		}
	}
	if f := strings.Fields(strings.ReplaceAll(vb, ",", " ")); len(f) == 4 {
		w, e1 := strconv.ParseFloat(f[2], 64)
		h, e2 := strconv.ParseFloat(f[3], 64)
		if e1 == nil && e2 == nil && w > 0 && h > 0 && w < 1e6 && h < 1e6 {
			return int(w + 0.5), int(h + 0.5)
		}
	}
	px := func(s string) int {
		s = strings.TrimSuffix(strings.TrimSpace(s), "px")
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f <= 0 || f >= 1e6 {
			return 0
		}
		return int(f + 0.5)
	}
	return px(wa), px(ha)
}
