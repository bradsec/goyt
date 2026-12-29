package main

import (
	"os"
	"strings"

	"goyt/internal/api"
)

// artwork is the name above a download progress bar. The web wordmark.svg has
// the same pixels and the same diagonal blend of blues.
const artwork = ` ▄▄▄▄▄▄   ▄▄▄▄▄▄  ▄▄▄  ▄▄▄ ▄▄▄▄▄▄▄
▄██▀▀▀▀  ▄██▀▀██▄ ███  ███ ▀▀███▀▀
███ ▄▄▄▄ ███  ███ ▀██▄▄███   ███
███ ▀███ ███  ███  ▀▀▀▀███   ███
▀██▄▄███ ▀██▄▄██▀ ▄▄▄▄▄██▀   ███
 ▀▀▀▀▀▀▀  ▀▀▀▀▀▀  ▀▀▀▀▀▀▀    ▀▀▀
████████████████████████░░░░░░░░░░`

// blendEnd is the pixel column plus pixel row at the end of the blend.
const blendEnd = 44

// The middle two trueBlues are the web UI's --accent and --accent-bright, with a
// darker and a lighter step around them. paletteBlues are the closest in 256 colors.
var (
	trueBlues    = [4]string{"38;2;44;92;224", "38;2;59;115;247", "38;2;90;139;255", "38;2;123;163;255"}
	paletteBlues = [4]string{"38;5;26", "38;5;27", "38;5;69", "38;5;111"}
	basicBlues   = [4]string{"94", "94", "94", "94"}
)

func banner(terminal bool) string {
	var blues [4]string
	_, noColor := os.LookupEnv("NO_COLOR")
	term, colorTerm := os.Getenv("TERM"), os.Getenv("COLORTERM")
	colored := terminal && !noColor && term != "dumb"
	switch {
	case colorTerm == "truecolor" || colorTerm == "24bit":
		blues = trueBlues
	case strings.Contains(term, "256color"):
		blues = paletteBlues
	default:
		blues = basicBlues
	}

	var out strings.Builder
	row := 0
	for line := range strings.SplitSeq(artwork, "\n") {
		out.WriteString("\n ")
		active := ""
		for x, r := range []rune(line) {
			if colored && r != ' ' {
				step := min((x+2*row)*len(blues)/blendEnd, len(blues)-1)
				if code := blues[step]; code != active {
					out.WriteString("\x1b[" + code + "m")
					active = code
				}
			}
			out.WriteRune(r)
		}
		if active != "" {
			out.WriteString("\x1b[0m")
		}
		row++
	}
	return out.String() + "\n\n goyt " + api.Version + " - a web interface for yt-dlp\n"
}
