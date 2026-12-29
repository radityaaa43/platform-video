// Package tiktok is the TikTok channel adapter until the Direct Post audit passes: it posts nothing. A due Publication Intent
// becomes an upload-ready package a person uploads by hand, and only that person's proof publishes it. A Direct Post adapter
// replaces Manual in the publisher's channel table without touching the Publication module.
package tiktok

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/radityaaa43/platform-video/internal/instagram"
)

// Manual is the manual-upload adapter. Send only acknowledges that the package is prepared; no call leaves the process.
type Manual struct{}

// Manual tells the Publication module that an accepted send is upload-ready, not sent: a person still has to post it.
func (Manual) Manual() bool { return true }

func (Manual) Send(_ context.Context, _ string, in instagram.PublishRequest) (string, error) {
	return "manual-upload-" + in.OperationID, nil
}

// Status always finds the operation and never says it is published: only a manual proof does that.
func (Manual) Status(_ context.Context, _, operationID string) (instagram.PostStatus, error) {
	return instagram.PostStatus{Found: true, Ref: "manual-upload-" + operationID}, nil
}

// WriteUploadPackage writes the upload-ready package as a zip: the video, the caption, its SRT subtitles (nil when the video has
// none), and the instructions with the cover frame, the AI label and the reminder to record proof. The instructions are product
// copy for the Publisher, so they are Indonesian.
func WriteUploadPackage(w io.Writer, video, srt io.Reader, caption string, coverMs int) error {
	zw := zip.NewWriter(w)
	for _, e := range []struct {
		name string
		body io.Reader
	}{{"video.mp4", video}, {"caption.txt", strings.NewReader(caption)}, {"video.srt", srt}, {"instructions.txt", strings.NewReader(instructions(coverMs, srt != nil))}} {
		if e.body == nil {
			continue
		}
		f, err := zw.Create(e.name)
		if err != nil {
			return err
		}
		if _, err := io.Copy(f, e.body); err != nil {
			return err
		}
	}
	return zw.Close()
}

func instructions(coverMs int, hasSRT bool) string {
	cover := "bingkai pertama video"
	if coverMs > 0 {
		cover = "bingkai pada detik " + strings.Replace(strconv.FormatFloat(float64(coverMs)/1000, 'f', -1, 64), ".", ",", 1)
	}
	subtitles := ""
	if hasSRT {
		subtitles = "\n6. Subtitel: bila TikTok meminta berkas teks, unggah video.srt."
	}
	return fmt.Sprintf(`Paket posting TikTok untuk diunggah manual

1. Unggah video.mp4 ke akun TikTok Brand.
2. Tempel isi caption.txt sebagai keterangan tanpa mengubahnya.
3. Sampul: pilih %s.
4. Label: aktifkan "Konten buatan AI" (AI-generated content) sebelum memposting.
5. Pengingat: setelah diposting, catat tautan dan waktu posting di halaman Publikasi. Postingan baru dianggap tayang setelah bukti dicatat.%s
`, cover, subtitles)
}
