package production

import (
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// The size a job carries is the one its template's settings state; a job queued without one keeps the 9:16 still, and
// only a portrait from a description goes without references.
func TestStillSizeAndReferencesFollowTheJob(t *testing.T) {
	templates := []prompt.Prompt{prompt.Portrait("d")}
	for _, id := range prompt.IDs() {
		p, err := prompt.Render(id, prompt.Inputs{Subject: "woman", Pronouns: "she_her", Language: "id", IdentityImages: 1})
		if err != nil {
			t.Fatal(err)
		}
		templates = append(templates, p)
	}
	for _, p := range templates {
		want := ""
		switch {
		case strings.Contains(p.Settings, "3:4, 2K"):
			want = provider.PortraitStillSize
		case strings.Contains(p.Settings, "9:16, 2K"):
			want = "1152x2048"
		}
		if got := prompt.StillSize(p.Settings); got != want {
			t.Errorf("%s %q: size %q, want %q", p.TemplateID, p.Settings, got, want)
		}
	}
	queued := KeyframeInput{RenderLog: RenderLog{Settings: prompt.Portrait("d").Settings}, StudySource: "description"}.request()
	if queued.Size != "" || !queued.TextToImage {
		t.Errorf("a job queued without a size: %q, text to image %v", queued.Size, queued.TextToImage)
	}
	if (KeyframeInput{ShotID: 1}).request().TextToImage {
		t.Error("a Shot keyframe needs its identity reference")
	}
}
