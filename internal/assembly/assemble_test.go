package assembly

import (
	"strings"
	"testing"
)

// FFmpeg 5.1, which the Docker image installs, refuses to encode when nothing after loudnorm names a channel layout. The newer
// FFmpeg in CI picks one by itself, so the assembly tests pass there without it.
func TestNormalizedAudioNamesItsChannelLayoutForTheEncoder(t *testing.T) {
	filters := normalize(loudness{I: -20, TP: -5, LRA: 3, Thresh: -30})
	if _, after, ok := strings.Cut(filters, "aresample="); !ok || !strings.Contains(after, "channel_layouts=stereo") {
		t.Errorf("normalize ends without a stereo layout: %s", filters)
	}
}
