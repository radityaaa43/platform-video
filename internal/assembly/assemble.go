// Package assembly turns the Selected Takes of a locked Storyboard Version into a Video Version with FFmpeg (Workflow V2
// Step 11): 9:16, 1080x1920, 30 fps, subtitles and an AI Disclosure marker. The render worker runs it; the API only
// queues it, in the transaction that sets the last Selected Take. A Video Version is only ever inserted, so a changed
// Selected Take makes the next version and leaves the earlier ones as they were.
package assembly

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/storage"
)

// The master format of the pilot (ENGINEERING.md): MP4, H.264, 1080x1920, constant 30 fps, AAC.
const (
	Width, Height, FPS = 1080, 1920, 30
	// Disclosure is the AI Disclosure marker written into the MP4's metadata (comment tag).
	// shortcut: a metadata marker, not a burned-in overlay: a visible label needs a bundled font, so it comes with the Publication Package.
	Disclosure    = "AI Disclosure: this video contains AI-generated content"
	encodeTimeout = 8 * time.Minute
)

// Error is an assembly that failed, with the code the page shows and the Take at fault (0 when none). Err is the detail
// for the log: a response never carries it, because FFmpeg's messages name files.
type Error struct {
	Code   string
	TakeID int64
	Err    error
}

func (e *Error) Error() string { return e.Code + ": " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// unreadable says a Take could not be read as media. A missing FFprobe is not the Take's fault, so it is "unexpected".
func unreadable(takeID int64, err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &Error{Code: "unreadable_take", TakeID: takeID, Err: err}
	}
	return &Error{Code: "unexpected", Err: err}
}

// Args is the River job of one assembly. It names no Takes: the job reads the Selected Takes when it runs, so a retry or
// a stale job still assembles what is selected now, and never assembles the same selection twice.
type Args struct {
	BrandID             int64 `json:"brand_id"`
	StoryboardVersionID int64 `json:"storyboard_version_id"`
}

func (Args) Kind() string { return "assemble" }

// Assembler builds Video Versions. It needs FFmpeg and FFprobe on PATH.
type Assembler struct {
	Pool    *pgxpool.Pool
	Storage storage.Storage
	FinalQC FinalQCQueue // queues Automated QC of each Video Version made; nil queues none
}

// FinalQCQueue inserts the Automated QC job of a Video Version in tx; production.Runner does. The job decides whether
// anything is due.
type FinalQCQueue interface {
	QueueFinalQC(ctx context.Context, tx pgx.Tx, brandID, videoVersionID int64) error
}

// Manifest is what a Video Version records of how it was made.
type Manifest struct {
	Format       ManifestFormat       `json:"format"`
	Shots        []ManifestShot       `json:"shots"`
	Subtitles    ManifestSubtitles    `json:"subtitles"`
	AIDisclosure ManifestAIDisclosure `json:"aiDisclosure"`
	DurationMs   int64                `json:"durationMs"`
}

type ManifestFormat struct {
	Container  string `json:"container"`
	VideoCodec string `json:"videoCodec"`
	AudioCodec string `json:"audioCodec"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	FPS        int    `json:"fps"`
}

type ManifestShot struct {
	Position             int           `json:"position"`
	ShotID               int64         `json:"shotId"`
	Role                 string        `json:"role"`
	SelectedTakeID       int64         `json:"selectedTakeId"`
	SelectedTakeChecksum string        `json:"selectedTakeChecksum"`
	Audio                ManifestAudio `json:"audio"`
	TargetDurationMs     int64         `json:"targetDurationMs"`
	ActualDurationMs     int64         `json:"actualDurationMs"`
	StartMs              int64         `json:"startMs"`
}

// ManifestAudio says where a Shot's sound came from: its locked audio Take, the sound of the Selected Take, or silence.
type ManifestAudio struct {
	Source   string `json:"source"`
	TakeID   *int64 `json:"takeId,omitempty"`
	Checksum string `json:"checksum,omitempty"`
}

type ManifestSubtitles struct {
	Format     string `json:"format"`
	EmbeddedAs string `json:"embeddedAs"`
	Cues       int    `json:"cues"`
	Checksum   string `json:"checksum"`
}

type ManifestAIDisclosure struct {
	Marker string `json:"marker"`
	Text   string `json:"text"`
}

// segment is one Shot as it is cut into the video.
type segment struct {
	row          db.ListVersionAssemblyShotsRow
	video, audio string // local files; audio is empty when the Shot has no locked audio Take
	videoSound   bool   // the Selected Take carries sound, used when the Shot has no audio Take
	startMs, ms  int64
}

// selectionKey names the Selected Takes of a Storyboard Version in order. ready is false while a Shot has none.
func selectionKey(rows []db.ListVersionAssemblyShotsRow) (key string, ready bool) {
	if len(rows) == 0 {
		return "", false
	}
	parts := make([]string, len(rows))
	for i, r := range rows {
		if r.TakeID == 0 {
			return "", false
		}
		parts[i] = fmt.Sprintf("%d:%d", r.ShotID, r.TakeID)
	}
	return strings.Join(parts, ","), true
}

func latestIs(ctx context.Context, q *db.Queries, brandID, versionID int64, key string) (bool, error) {
	latest, err := q.GetLatestVideoSelection(ctx, db.GetLatestVideoSelectionParams{VersionID: versionID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && latest.SelectionKey == key, err
}

// Assemble makes the next Video Version of a Storyboard Version from its Selected Takes, unless a Shot has none yet or
// the latest Video Version was already made from these. It is safe to repeat and to run twice at once.
func (a *Assembler) Assemble(ctx context.Context, brandID, versionID int64) error {
	q := db.New(a.Pool)
	rows, err := q.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	key, ready := selectionKey(rows)
	if !ready {
		return nil
	}
	if done, err := latestIs(ctx, q, brandID, versionID, key); done || err != nil {
		return err
	}

	dir, err := os.MkdirTemp("", "assemble-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	work, cancel := context.WithTimeout(ctx, encodeTimeout)
	defer cancel()
	segs, err := a.fetch(work, dir, rows)
	if err != nil {
		return err
	}
	vtt, cues := subtitles(segs)
	subs := filepath.Join(dir, "subtitles.vtt")
	if err := os.WriteFile(subs, vtt, 0o600); err != nil {
		return err
	}
	out := filepath.Join(dir, "out.mp4")
	if err := run(work, ffmpegArgs(segs, subs, out)); err != nil {
		if errors.Is(work.Err(), context.DeadlineExceeded) {
			return &Error{Code: "timeout", Err: err}
		}
		return &Error{Code: "encode_failed", Err: err}
	}
	info, err := Probe(work, out)
	if err != nil {
		return err
	}
	if _, w, h, ok := info.Stream("video"); !ok || w != Width || h != Height {
		return fmt.Errorf("assembled video is %dx%d, want %dx%d", w, h, Width, Height)
	}
	sum, size, err := checksumOf(out)
	if err != nil {
		return err
	}
	var poster string
	if f, err := os.Open(out); err == nil {
		poster = catalog.StorePoster(work, a.Storage, brandID, sum, f)
		f.Close()
	}
	vttSum := sha256.Sum256(vtt)
	manifest, total := manifestOf(segs, cues, hex.EncodeToString(vttSum[:]))
	raw, err := json.Marshal(manifest)
	if err != nil {
		return err
	}

	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		if _, err := qt.LockVersionForAssembly(ctx, db.LockVersionForAssemblyParams{ID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		// A Selected Take may have changed while FFmpeg ran: the job that change queued assembles the new selection.
		now, err := qt.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
		if err != nil {
			return err
		}
		if nowKey, ok := selectionKey(now); !ok || nowKey != key {
			return nil
		}
		if done, err := latestIs(ctx, qt, brandID, versionID, key); done || err != nil {
			return err
		}
		uri := fmt.Sprintf("brands/%d/video-versions/%s.mp4", brandID, sum)
		subsURI := fmt.Sprintf("brands/%d/video-versions/%s.vtt", brandID, hex.EncodeToString(vttSum[:]))
		if err := a.put(ctx, uri, out); err != nil {
			return err
		}
		if err := a.put(ctx, subsURI, subs); err != nil {
			return err
		}
		if _, err := qt.DeleteAssemblyFailure(ctx, db.DeleteAssemblyFailureParams{VersionID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		vv, err := qt.InsertVideoVersion(ctx, db.InsertVideoVersionParams{BrandID: brandID, VersionID: versionID, SelectionKey: key, Uri: uri,
			SubtitlesUri: subsURI, Checksum: sum, SizeBytes: size, DurationMs: total, Manifest: raw, PosterUri: poster})
		if err != nil {
			return err
		}
		if a.FinalQC != nil {
			if err := a.FinalQC.QueueFinalQC(ctx, tx, brandID, vv.ID); err != nil {
				return err
			}
		}
		return audit.Record(ctx, qt, audit.Event{Action: "video_version.assembled", Brand: brandID, SubjectType: "video_version", SubjectID: vv.ID,
			Metadata: map[string]string{"storyboard_version_id": fmt.Sprint(versionID), "version": fmt.Sprint(vv.Version), "checksum": sum}})
	})
}

// RecordFailure keeps why the assembly of the Storyboard Version's current Selected Takes gave up, for the page to show.
// The worker calls it on a job's last attempt.
func (a *Assembler) RecordFailure(ctx context.Context, brandID, versionID int64, cause error) error {
	failure := &Error{Code: "unexpected"} // what an error that is not an *Error comes to
	errors.As(cause, &failure)
	return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		rows, err := q.ListVersionAssemblyShots(ctx, db.ListVersionAssemblyShotsParams{VersionID: versionID, BrandID: brandID})
		if err != nil {
			return err
		}
		key, ready := selectionKey(rows)
		if !ready {
			return nil
		}
		if err := q.UpsertAssemblyFailure(ctx, db.UpsertAssemblyFailureParams{VersionID: versionID, BrandID: brandID, SelectionKey: key, Code: failure.Code,
			TakeID: pgtype.Int8{Int64: failure.TakeID, Valid: failure.TakeID != 0}}); err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: "video_version.assembly_failed", Brand: brandID, SubjectType: "storyboard_version", SubjectID: versionID,
			Metadata: map[string]string{"code": failure.Code}})
	})
}

func (a *Assembler) put(ctx context.Context, key, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = a.Storage.Put(ctx, key, f)
	return err
}

// pull copies a stored object to a local file: FFmpeg needs seekable input.
func (a *Assembler) pull(ctx context.Context, key, path string) error {
	r, err := a.Storage.Open(ctx, key, 0, -1)
	if err != nil {
		return err
	}
	defer r.Close()
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// fetch copies each Shot's Takes to dir and measures them: the actual duration of a Shot is its locked audio when it
// has some (natural speech timing, ADR 0009), so speech is never cut, else its target duration.
func (a *Assembler) fetch(ctx context.Context, dir string, rows []db.ListVersionAssemblyShotsRow) ([]segment, error) {
	segs := make([]segment, len(rows))
	var start int64
	for i, r := range rows {
		s := segment{row: r, video: filepath.Join(dir, fmt.Sprintf("v%d", i)), startMs: start}
		if err := a.pull(ctx, r.Uri, s.video); err != nil {
			return nil, fmt.Errorf("Take %d: %w", r.TakeID, err)
		}
		vi, err := Probe(ctx, s.video)
		if err != nil {
			return nil, unreadable(r.TakeID, err)
		}
		if _, _, _, ok := vi.Stream("video"); !ok {
			return nil, &Error{Code: "unreadable_take", TakeID: r.TakeID, Err: errors.New("no video stream")}
		}
		_, _, _, s.videoSound = vi.Stream("audio")
		seconds := float64(r.DurationSeconds)
		if r.AudioTakeID != 0 {
			s.audio = filepath.Join(dir, fmt.Sprintf("a%d", i))
			if err := a.pull(ctx, r.AudioUri, s.audio); err != nil {
				return nil, fmt.Errorf("audio Take %d: %w", r.AudioTakeID, err)
			}
			ai, err := Probe(ctx, s.audio)
			if err != nil {
				return nil, unreadable(r.AudioTakeID, err)
			}
			seconds = ai.Seconds()
		}
		if s.ms = int64(math.Round(seconds * 1000)); s.ms <= 0 {
			return nil, fmt.Errorf("Shot %d has no duration", r.ShotID)
		}
		start += s.ms
		segs[i] = s
	}
	return segs, nil
}

// ffmpegArgs cuts every Shot to its actual duration (a short clip holds its last frame, a long one is trimmed), fits it to
// 1080x1920 at 30 fps, lays its sound under it (or silence) and joins them. Nothing from the database reaches the
// arguments except numbers: file names are ours.
func ffmpegArgs(segs []segment, subs, out string) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	var filters, joined []string
	next := 0
	input := func(path string) int {
		args = append(args, "-protocol_whitelist", "file", "-i", path)
		next++
		return next - 1
	}
	for i, s := range segs {
		d := fmt.Sprintf("%.3f", float64(s.ms)/1000)
		v := input(s.video)
		filters = append(filters, fmt.Sprintf("[%d:v:0]fps=%d,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,tpad=stop_mode=clone:stop_duration=%s,trim=duration=%s,setpts=PTS-STARTPTS[v%d]",
			v, FPS, Width, Height, Width, Height, d, d, i))
		sound := ""
		switch {
		case s.audio != "":
			sound = fmt.Sprintf("[%d:a:0]", input(s.audio))
		case s.videoSound:
			sound = fmt.Sprintf("[%d:a:0]", v)
		}
		if sound != "" {
			filters = append(filters, fmt.Sprintf("%saresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad,atrim=duration=%s,asetpts=PTS-STARTPTS[a%d]", sound, d, i))
		} else {
			filters = append(filters, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s,asetpts=PTS-STARTPTS[a%d]", d, i))
		}
		joined = append(joined, fmt.Sprintf("[v%d][a%d]", i, i))
	}
	filters = append(filters, fmt.Sprintf("%sconcat=n=%d:v=1:a=1[v][a]", strings.Join(joined, ""), len(segs)))
	sub := input(subs)
	return append(args, "-filter_complex", strings.Join(filters, ";"),
		"-map", "[v]", "-map", "[a]", "-map", fmt.Sprintf("%d:0", sub),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-r", fmt.Sprint(FPS),
		"-c:a", "aac", "-b:a", "128k", "-ar", "48000", "-c:s", "mov_text", "-metadata:s:s:0", "language=und",
		"-metadata", "comment="+Disclosure, "-movflags", "+faststart", "-threads", "2", out)
}

func run(ctx context.Context, args []string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func checksumOf(path string) (sum string, size int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	size, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), size, err
}

func clock(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3_600_000, ms/60_000%60, ms/1000%60, ms%1000)
}

// subtitles is one WebVTT cue per spoken Shot, timed by the actual durations. The same file is embedded in the MP4 and
// kept as the sidecar the player loads.
func subtitles(segs []segment) (vtt []byte, cues int) {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for _, s := range segs {
		text := html.EscapeString(strings.Join(strings.Fields(s.row.Dialogue), " "))
		if text == "" || s.row.AudioMode == "silent" {
			continue
		}
		cues++
		fmt.Fprintf(&b, "\n%d\n%s --> %s\n%s\n", cues, clock(s.startMs), clock(s.startMs+s.ms), text)
	}
	return []byte(b.String()), cues
}

func manifestOf(segs []segment, cues int, vttChecksum string) (Manifest, int64) {
	m := Manifest{
		Format:       ManifestFormat{Container: "mp4", VideoCodec: "h264", AudioCodec: "aac", Width: Width, Height: Height, FPS: FPS},
		Subtitles:    ManifestSubtitles{Format: "webvtt", EmbeddedAs: "mov_text", Cues: cues, Checksum: vttChecksum},
		AIDisclosure: ManifestAIDisclosure{Marker: "metadata", Text: Disclosure},
		Shots:        make([]ManifestShot, len(segs)),
	}
	var total int64
	for i, s := range segs {
		audio := ManifestAudio{Source: "silence"}
		switch {
		case s.audio != "":
			audio = ManifestAudio{Source: "audio_take", TakeID: &s.row.AudioTakeID, Checksum: s.row.AudioChecksum}
		case s.videoSound:
			audio = ManifestAudio{Source: "take"}
		}
		m.Shots[i] = ManifestShot{Position: int(s.row.Position), ShotID: s.row.ShotID, Role: s.row.Role, SelectedTakeID: s.row.TakeID, SelectedTakeChecksum: s.row.Checksum,
			Audio: audio, TargetDurationMs: int64(s.row.DurationSeconds) * 1000, ActualDurationMs: s.ms, StartMs: s.startMs}
		total += s.ms
	}
	m.DurationMs = total
	return m, total
}
