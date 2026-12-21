package assembly

import (
	"os"
	"strings"
	"testing"
)

func TestTheOverlayFontShipsWithItsOpenFontLicence(t *testing.T) {
	licence, err := os.ReadFile("fonts/OFL.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(licence), "SIL OPEN FONT LICENSE Version 1.1") || !strings.Contains(string(licence), "The Noto Project Authors") {
		t.Errorf("fonts/OFL.txt is not the font's SIL Open Font License")
	}
	if len(font) == 0 {
		t.Error("no font embedded")
	}
}

func TestACTAIsWrappedAtSpacesToLinesThatFitTheFrame(t *testing.T) {
	for in, want := range map[string]string{
		"Beli sekarang di toko resmi":               "Beli sekarang di toko\nresmi",
		"  Klik   link di bio  ":                    "Klik link di bio",
		"Kunjungi www.contohtokoresmi-sekali.co.id": "Kunjungi\nwww.contohtokoresmi-sekali.co.id",
	} {
		if got := wrap(in, ctaLine); got != want {
			t.Errorf("wrap(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestALongCTAIsSetSmallerSoItStaysInTheBottomOfTheFrame(t *testing.T) {
	if text, size := ctaText("Beli sekarang di toko resmi"); size != 60 || text != "Beli sekarang di toko\nresmi" {
		t.Errorf("short CTA: %q at %d px", text, size)
	}
	long := strings.Repeat("Diskon besar hari ini ", 14)[:300] // the longest CTA a brief allows
	text, size := ctaText(long)
	if lines := strings.Split(text, "\n"); size != 36 || len(lines) > 10 {
		t.Errorf("300-character CTA: %d lines at %d px, want at most 10 at 36 px", len(lines), size)
	}
}
