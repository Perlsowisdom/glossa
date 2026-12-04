package annotations

import (
	"math"
	"strconv"
	"strings"
)

// Colours are the six the format allows, and the looks.
var Colours = []string{"pink", "orange", "yellow", "green", "blue", "purple"}
var Looks = []string{"solid", "underline", "strikethrough", "outline"}

var colourRGB = map[string][3]float64{
	"yellow": {255, 212, 0}, "orange": {241, 152, 55}, "pink": {229, 110, 238}, "green": {95, 178, 54},
	"blue": {46, 168, 229}, "purple": {162, 138, 229},
}

// Names other programs write instead of a hex colour.
var colourNames = map[string]string{
	"red": "#ff6666", "magenta": "#e56eee", "violet": "#a28ae5", "cyan": "#2ea8e5", "lime": "#5fb236",
	"gold": "#ffd400", "brown": "#f19837", "grey": "#aaaaaa", "gray": "#aaaaaa", "black": "#000000", "white": "#ffffff",
}

// NearestColour maps any colour to one of the six: a name from the list, a hex colour ("#ffd400"), or a CSS
// colour name it knows. A colour it cannot read becomes yellow, the format's default.
func NearestColour(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, c := range Colours {
		if s == c {
			return c
		}
	}
	if h, ok := colourNames[s]; ok {
		s = h
	}
	r, g, b, ok := parseHex(s)
	if !ok {
		return "yellow"
	}
	best, bestD := "yellow", math.MaxFloat64
	for _, c := range Colours {
		p := colourRGB[c]
		d := math.Pow(p[0]-r, 2) + math.Pow(p[1]-g, 2) + math.Pow(p[2]-b, 2)
		if d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

func parseHex(s string) (r, g, b float64, ok bool) {
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v >> 16 & 255), float64(v >> 8 & 255), float64(v & 255), true
}

// Look maps a highlight style from a file to one of the four looks; anything else is solid.
func Look(s string) string {
	for _, l := range Looks {
		if s == l {
			return l
		}
	}
	return "solid"
}

// StyleName is Glossa's stored style for a colour and a look: "green", "green-underline" and so on.
func StyleName(colour, look string) string {
	if look == "" || look == "solid" {
		return colour
	}
	return colour + "-" + look
}

// SplitStyle reads a Glossa style: the colour and the look ("solid" for none). The older plain "underline" is a
// yellow underline.
func SplitStyle(style string) (colour, look string) {
	if style == "underline" {
		return "yellow", "underline"
	}
	for _, l := range Looks[1:] {
		if strings.HasSuffix(style, "-"+l) {
			return NearestColour(strings.TrimSuffix(style, "-"+l)), l
		}
	}
	return NearestColour(style), "solid"
}
