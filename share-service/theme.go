package main

// The pages' colours, which ACCENT_COLOUR, BACKGROUND_COLOUR, TEXT_COLOUR and ERROR_COLOUR can
// change (as #rrggbb or #rgb). Previews are drawn in the background and text colours, and Discord
// edges their embeds with the accent.

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
)

type theme struct {
	Background, Text, Accent, Error color.RGBA
}

var defaultTheme = theme{
	Background: color.RGBA{0x0b, 0x0e, 0x13, 0xff},
	Text:       color.RGBA{0xe6, 0xed, 0xf3, 0xff},
	Accent:     color.RGBA{0x03, 0xf8, 0x07, 0xff},
	Error:      color.RGBA{0xf8, 0x51, 0x49, 0xff},
}

// themeMark stands in pageStyle for the theme's CSS.
const themeMark = "/* theme */"

// parseTheme reads the colours that are set (get returns "" for the others) over the defaults.
func parseTheme(get func(string) string) (theme, error) {
	t := defaultTheme
	for name, c := range map[string]*color.RGBA{
		"BACKGROUND_COLOUR": &t.Background, "TEXT_COLOUR": &t.Text, "ACCENT_COLOUR": &t.Accent, "ERROR_COLOUR": &t.Error,
	} {
		if v := get(name); v != "" {
			parsed, err := parseColour(v)
			if err != nil {
				return t, fmt.Errorf("%s: %v", name, err)
			}
			*c = parsed
		}
	}
	return t, nil
}

// parseColour reads #rrggbb or #rgb, the # optional.
func parseColour(s string) (color.RGBA, error) {
	hex := strings.TrimPrefix(s, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if len(hex) != 6 || err != nil {
		return color.RGBA{}, fmt.Errorf("%q is not a colour like #03f807", s)
	}
	return color.RGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 0xff}, nil
}

func colourHex(c color.RGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
func colourRGB(c color.RGBA) string { return fmt.Sprintf("%d, %d, %d", c.R, c.G, c.B) }

// css sets the pages' colour variables.
func (t theme) css() string {
	return fmt.Sprintf(":root { color-scheme: dark; --bg: %s; --fg: %s; --accent: %s; --accent-rgb: %s; --bad: %s; --line: rgba(%s, .3); }",
		colourHex(t.Background), colourHex(t.Text), colourHex(t.Accent), colourRGB(t.Accent), colourHex(t.Error), colourRGB(t.Text))
}

// palette is the 256 steps from the background to the text colour, which previews are drawn in.
func (t theme) palette() color.Palette {
	palette := make(color.Palette, 256)
	for i := range palette {
		mix := func(from, to uint8) uint8 { return uint8((int(from)*(255-i) + int(to)*i + 127) / 255) }
		b, f := t.Background, t.Text
		palette[i] = color.RGBA{mix(b.R, f.R), mix(b.G, f.G), mix(b.B, f.B), 0xff}
	}
	return palette
}

// videoKey tells videos in different colours apart, for their file names.
func (t theme) videoKey() string {
	return strings.TrimPrefix(colourHex(t.Background), "#") + strings.TrimPrefix(colourHex(t.Text), "#")
}
