package assembly

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// font is Noto Sans Bold, under the SIL Open Font License 1.1 in fonts/OFL.txt. It is compiled into the binary, so every
// worker that assembles has it.
//
//go:embed fonts/NotoSans-Bold.ttf
var font []byte

// DisclosureLabel is the visible AI Disclosure burned onto every frame, in the wording of the channels' own AI label.
const DisclosureLabel = "Konten buatan AI"

const (
	// The safe area of the 1080x1920 frame: overlays stay below the top margin and above the bottom one, clear of the
	// channels' own buttons and captions, and away from the faces, hands and product in the middle of the frame.
	safeTop, safeBottom = 160, 420
	// A CTA of up to 4 lines of 24 characters is set at 60 px; a longer one at 36 px, 40 characters a line, so even the
	// 300 characters a brief allows stay between the bottom margin and the middle of the frame.
	ctaLine, ctaLines, ctaLongLine = 24, 4, 40
)

// ctaText is the CTA broken into lines, and the font size it is set at.
func ctaText(s string) (string, int) {
	if text := wrap(s, ctaLine); strings.Count(text, "\n") < ctaLines {
		return text, 60
	}
	return wrap(s, ctaLongLine), 36
}

// ctaOf is the brief's CTA on the first Shot whose role is CTA, nil when no Shot has that role.
func ctaOf(segs []segment, text string) *ManifestCTA {
	for _, s := range segs {
		if s.row.Role == "cta" {
			return &ManifestCTA{Text: text, ShotID: s.row.ShotID, StartMs: s.startMs, EndMs: s.startMs + s.ms}
		}
	}
	return nil
}

// overlay writes the font and the texts to dir and returns the filters that burn the AI Disclosure label onto the whole
// video and the CTA, when there is one, onto its Shot. Text reaches FFmpeg only through files, never the filter string,
// and expansion=none keeps drawtext from reading '%' in a CTA as a function.
func overlay(dir string, cta *ManifestCTA) (string, error) {
	files := map[string][]byte{"font.ttf": font, "disclosure.txt": []byte(DisclosureLabel)}
	var size int
	if cta != nil {
		var text string
		text, size = ctaText(cta.Text)
		files["cta.txt"] = []byte(text)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return "", err
		}
	}
	text := func(name string, size, border int) string {
		return fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:expansion=none:fontsize=%d:line_spacing=12:fontcolor=white:box=1:boxcolor=black@0.6:boxborderw=%d:x=(w-text_w)/2",
			filterPath(filepath.Join(dir, "font.ttf")), filterPath(filepath.Join(dir, name)), size, border)
	}
	draw := text("disclosure.txt", 40, 12) + fmt.Sprintf(":y=%d", safeTop+12)
	if cta != nil {
		draw += "," + text("cta.txt", size, 20) + fmt.Sprintf(":y=h-%d-text_h:enable='gte(t,%.3f)*lt(t,%.3f)'", safeBottom+20, float64(cta.StartMs)/1000, float64(cta.EndMs)/1000)
	}
	return draw, nil
}

// filterPath quotes a path for a filter option: FFmpeg reads ':' as an option separator, and a Windows drive has one.
func filterPath(p string) string {
	return "'" + strings.ReplaceAll(filepath.ToSlash(p), ":", `\:`) + "'"
}

// wrap breaks s into lines of at most width characters at spaces; a longer word keeps a line of its own.
func wrap(s string, width int) string {
	var lines []string
	for _, w := range strings.Fields(s) {
		if n := len(lines); n > 0 && utf8.RuneCountInString(lines[n-1])+1+utf8.RuneCountInString(w) <= width {
			lines[n-1] += " " + w
		} else {
			lines = append(lines, w)
		}
	}
	return strings.Join(lines, "\n")
}
