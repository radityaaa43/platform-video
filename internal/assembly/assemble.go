// Package assembly turns the Selected Takes of a locked Storyboard Version into a Video Version with FFmpeg (Workflow V2
// Step 11): 9:16, 1080x1920, 30 fps, subtitles, the brief's CTA and an AI Disclosure marker and label. The render worker runs it; the API only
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
	"strconv"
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
	// Disclosure is the AI Disclosure marker written into the MP4's metadata (comment tag); DisclosureLabel is the visible one.
	Disclosure    = "AI Disclosure: this video contains AI-generated content"
	encodeTimeout = 8 * time.Minute
	// The SOP export target's loudness: -16 LUFS integrated, true peak at most -1 dBTP.
	LoudnessLUFS, TruePeakDBTP = -16, -1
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
	// Loudness is absent from Video Versions assembled before the SOP export target.
	Loudness *ManifestLoudness `json:"loudness,omitempty"`
	// Music is the Brand Kit track mixed under the dialogue; absent when no track was valid at the moment of assembly.
	Music *ManifestMusic `json:"music,omitempty"`
	// CTA is absent when no Shot has the CTA role, and from Video Versions assembled before the overlay.
	CTA *ManifestCTA `json:"cta,omitempty"`
}

// ManifestMusic is the licensed track a Video Version carries, and the licence it was used under.
type ManifestMusic struct {
	TrackID    int64     `json:"trackId"`
	Filename   string    `json:"filename"`
	Checksum   string    `json:"checksum"`
	License    string    `json:"license"`
	ValidFrom  time.Time `json:"validFrom"`
	ValidUntil time.Time `json:"validUntil"`
}

// ManifestCTA is the brief's CTA as burned onto the CTA Shot, from StartMs to EndMs of the video.
type ManifestCTA struct {
	Text    string `json:"text"`
	ShotID  int64  `json:"shotId"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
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

// ManifestLoudness is the loudness target and what a measure of the assembled file found. A measure is nil when the audio is
// silence throughout, which has no loudness to normalize.
type ManifestLoudness struct {
	TargetLUFS           float64  `json:"targetLufs"`
	TargetTruePeakDBTP   float64  `json:"targetTruePeakDbtp"`
	MeasuredLUFS         *float64 `json:"measuredLufs"`
	MeasuredTruePeakDBTP *float64 `json:"measuredTruePeakDbtp"`
}

type ManifestAIDisclosure struct {
	Marker string `json:"marker"`
	Text   string `json:"text"`
	// Label is the visible label burned onto every frame, absent from Video Versions assembled before it.
	Label string `json:"label,omitempty"`
}

// segment is one Shot as it is cut into the video.
type segment struct {
	row          db.ListVersionAssemblyShotsRow
	video, audio string // local files; audio is empty when the Shot has no locked audio Take
	videoSound   bool   // the Selected Take carries sound, used when the Shot has no audio Take
	startMs, ms  int64
}

// selectionKey names the Selected Takes and audio Takes of a Storyboard Version in order. ready is false while a Shot has
// no Selected Take or is still owed its speech.
func selectionKey(rows []db.ListVersionAssemblyShotsRow) (key string, ready bool) {
	if len(rows) == 0 {
		return "", false
	}
	parts := make([]string, len(rows))
	for i, r := range rows {
		if r.TakeID == 0 || r.SpeechOwed {
			return "", false
		}
		parts[i] = fmt.Sprintf("%d:%d", r.ShotID, r.TakeID)
		if r.AudioTakeID != 0 {
			parts[i] += fmt.Sprintf(":%d", r.AudioTakeID)
		}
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
	music, track, err := a.fetchMusic(work, q, dir, brandID)
	if err != nil {
		return err
	}
	ctaText, err := q.GetVersionBriefCTA(ctx, db.GetVersionBriefCTAParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	cta := ctaOf(segs, ctaText)
	draw, err := overlay(dir, cta)
	if err != nil {
		return err
	}
	vtt, srt, cues := subtitles(segs)
	subs, srtFile := filepath.Join(dir, "subtitles.vtt"), filepath.Join(dir, "subtitles.srt")
	if err := os.WriteFile(subs, vtt, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(srtFile, srt, 0o600); err != nil {
		return err
	}
	// Two-pass loudness: measure the joined audio, then encode it with a linear gain to the target.
	out := filepath.Join(dir, "out.mp4")
	in, err := measure(work, measureArgs(segs, music))
	if err == nil {
		err = run(work, ffmpegArgs(segs, music, normalize(in), draw, subs, out))
	}
	if err != nil {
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
	got, err := measure(work, []string{"-protocol_whitelist", "file", "-i", out, "-map", "0:a:0", "-af", "loudnorm=print_format=json", "-f", "null", "-"})
	if err != nil {
		return err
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
	manifest.CTA = cta
	manifest.Loudness = &ManifestLoudness{TargetLUFS: LoudnessLUFS, TargetTruePeakDBTP: TruePeakDBTP, MeasuredLUFS: finite(got.I), MeasuredTruePeakDBTP: finite(got.TP)}
	manifest.Music = track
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
		var srtURI string // a video without dialogue has no SRT
		if cues > 0 {
			srtSum := sha256.Sum256(srt)
			srtURI = fmt.Sprintf("brands/%d/video-versions/%s.srt", brandID, hex.EncodeToString(srtSum[:]))
		}
		if err := a.put(ctx, uri, out); err != nil {
			return err
		}
		if err := a.put(ctx, subsURI, subs); err != nil {
			return err
		}
		if srtURI != "" {
			if err := a.put(ctx, srtURI, srtFile); err != nil {
				return err
			}
		}
		if _, err := qt.DeleteAssemblyFailure(ctx, db.DeleteAssemblyFailureParams{VersionID: versionID, BrandID: brandID}); err != nil {
			return err
		}
		vv, err := qt.InsertVideoVersion(ctx, db.InsertVideoVersionParams{BrandID: brandID, VersionID: versionID, SelectionKey: key, Uri: uri,
			SubtitlesUri: subsURI, SrtUri: srtURI, Checksum: sum, SizeBytes: size, DurationMs: total, Manifest: raw, PosterUri: poster})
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

// fetchMusic copies the Brand Kit's newest music track whose licence covers this moment to dir. With none, the video has no music.
func (a *Assembler) fetchMusic(ctx context.Context, q *db.Queries, dir string, brandID int64) (string, *ManifestMusic, error) {
	row, err := q.GetAssemblyMusic(ctx, db.GetAssemblyMusicParams{BrandID: brandID, At: pgtype.Timestamptz{Time: time.Now(), Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, "music")
	if err := a.pull(ctx, row.ObjectKey, path); err != nil {
		return "", nil, fmt.Errorf("music track %d: %w", row.ID, err)
	}
	return path, &ManifestMusic{TrackID: row.ID, Filename: row.OriginalFilename, Checksum: row.Sha256, License: row.LicenseNote,
		ValidFrom: row.ValidFrom.Time, ValidUntil: row.ValidUntil.Time}, nil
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

// graph cuts every Shot to its actual duration (a short clip holds its last frame, a long one is trimmed), fits it to
// 1080x1920 at 30 fps and lays its sound under it (or silence): the inputs, and the filters that join the video into [v]
// and the audio into [a]. A music file, when given, loops under the joined sound and ducks while it speaks. Nothing from
// the database reaches the arguments except numbers: file names are ours.
func graph(segs []segment, music string) (inputs []string, n int, video, audio []string) {
	input := func(path string) int {
		inputs = append(inputs, "-protocol_whitelist", "file", "-i", path)
		n++
		return n - 1
	}
	var vs, as string
	var total int64
	for i, s := range segs {
		total += s.ms
		d := fmt.Sprintf("%.3f", float64(s.ms)/1000)
		v := input(s.video)
		video = append(video, fmt.Sprintf("[%d:v:0]fps=%d,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,tpad=stop_mode=clone:stop_duration=%s,trim=duration=%s,setpts=PTS-STARTPTS[v%d]",
			v, FPS, Width, Height, Width, Height, d, d, i))
		sound := ""
		switch {
		case s.audio != "":
			sound = fmt.Sprintf("[%d:a:0]", input(s.audio))
		case s.videoSound:
			sound = fmt.Sprintf("[%d:a:0]", v)
		}
		if sound != "" {
			audio = append(audio, fmt.Sprintf("%saresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,apad,atrim=duration=%s,asetpts=PTS-STARTPTS[a%d]", sound, d, i))
		} else {
			audio = append(audio, fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=duration=%s,asetpts=PTS-STARTPTS[a%d]", d, i))
		}
		vs += fmt.Sprintf("[v%d]", i)
		as += fmt.Sprintf("[a%d]", i)
	}
	video = append(video, fmt.Sprintf("%sconcat=n=%d:v=1:a=0[v]", vs, len(segs)))
	if music == "" {
		audio = append(audio, fmt.Sprintf("%sconcat=n=%d:v=0:a=1[a]", as, len(segs)))
		return inputs, n, video, audio
	}
	inputs = append(inputs, "-stream_loop", "-1", "-protocol_whitelist", "file", "-i", music)
	n++
	// The bed sits 12 dB under its own level, and the sidechain compressor lowers it by up to about 10 dB more while the
	// dialogue is above -34 dBFS: whenever someone speaks at a normal level.
	audio = append(audio, fmt.Sprintf("%sconcat=n=%d:v=0:a=1,asplit=2[dlg][key]", as, len(segs)),
		fmt.Sprintf("[%d:a:0]aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo,volume=0.25,atrim=duration=%.3f,asetpts=PTS-STARTPTS[bed]", n-1, float64(total)/1000),
		"[bed][key]sidechaincompress=threshold=0.02:ratio=8:attack=20:release=400[ducked]",
		"[dlg][ducked]amix=inputs=2:duration=first:normalize=0[a]")
	return inputs, n, video, audio
}

// measureArgs runs loudnorm's first pass over the joined audio alone.
func measureArgs(segs []segment, music string) []string {
	inputs, _, _, audio := graph(segs, music)
	return append(inputs, "-filter_complex", strings.Join(audio, ";")+";[a]loudnorm=print_format=json[m]", "-map", "[m]", "-f", "null", "-")
}

// ffmpegArgs encodes the joined Shots to the SOP export target, H.264 CRF 19 yuv420p with AAC 48 kHz stereo at 192 kbps,
// its audio through norm and its video through draw, and embeds the subtitles.
func ffmpegArgs(segs []segment, music, norm, draw, subs, out string) []string {
	inputs, n, video, audio := graph(segs, music)
	video = append(video, "[v]"+draw+"[vd]")
	args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}, inputs...)
	args = append(args, "-protocol_whitelist", "file", "-i", subs)
	return append(args, "-filter_complex", strings.Join(append(video, audio...), ";")+";[a]"+norm+"[an]",
		"-map", "[vd]", "-map", "[an]", "-map", fmt.Sprintf("%d:0", n),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "19", "-pix_fmt", "yuv420p", "-r", fmt.Sprint(FPS),
		"-c:a", "aac", "-b:a", "192k", "-ar", "48000", "-c:s", "mov_text", "-metadata:s:s:0", "language=und",
		"-metadata", "comment="+Disclosure, "-movflags", "+faststart", "-threads", "2", out)
}

// loudness is what loudnorm's first pass reports: integrated loudness, true peak, loudness range, threshold and the
// offset to the target. Silence measures -inf.
type loudness struct{ I, TP, LRA, Thresh, Offset float64 }

// measure runs FFmpeg on args, which end in loudnorm's first pass, and reads the JSON it prints.
func measure(ctx context.Context, args []string) (loudness, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-nostdin", "-hide_banner", "-nostats", "-loglevel", "info"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return loudness{}, fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	b := stderr.Bytes()
	at := bytes.LastIndex(b, []byte(`"input_i"`))
	if at < 0 {
		return loudness{}, errors.New("loudnorm printed no measure")
	}
	var raw struct {
		I      string `json:"input_i"`
		TP     string `json:"input_tp"`
		LRA    string `json:"input_lra"`
		Thresh string `json:"input_thresh"`
		Offset string `json:"target_offset"`
	}
	if err := json.NewDecoder(bytes.NewReader(b[bytes.LastIndexByte(b[:at], '{'):])).Decode(&raw); err != nil {
		return loudness{}, fmt.Errorf("loudnorm measure: %w", err)
	}
	var l loudness
	for _, f := range []struct {
		dst *float64
		src string
	}{{&l.I, raw.I}, {&l.TP, raw.TP}, {&l.LRA, raw.LRA}, {&l.Thresh, raw.Thresh}, {&l.Offset, raw.Offset}} {
		v, err := strconv.ParseFloat(f.src, 64) // accepts "-inf"
		if err != nil {
			return loudness{}, fmt.Errorf("loudnorm measure %q: %w", f.src, err)
		}
		*f.dst = v
	}
	return l, nil
}

// normalize is loudnorm's second pass for audio measured as m: a linear gain to the target. Silence (below the -70 LUFS
// gate) has no loudness and passes untouched. The true peak aims 0.5 dB under the target because AAC encoding overshoots.
func normalize(m loudness) string {
	if m.I <= -70 || math.IsInf(m.TP, 0) || math.IsInf(m.Thresh, 0) {
		return "anull"
	}
	return fmt.Sprintf("loudnorm=I=%d:TP=%.1f:LRA=11:measured_I=%.2f:measured_TP=%.2f:measured_LRA=%.2f:measured_thresh=%.2f:offset=%.2f:linear=true,aresample=48000,aformat=channel_layouts=stereo",
		LoudnessLUFS, TruePeakDBTP-0.5, m.I, m.TP, m.LRA, m.Thresh, m.Offset)
}

// finite is v, or nil when v is not a number JSON can hold (silence measures -inf).
func finite(v float64) *float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return nil
	}
	return &v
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

// subtitles is one cue per spoken Shot, timed by the actual durations, as WebVTT and as SRT. The WebVTT is embedded in the
// MP4 and kept as the sidecar the player loads; the SRT is the sidecar for channels that take SRT.
func subtitles(segs []segment) (vtt, srt []byte, cues int) {
	var b, r strings.Builder
	b.WriteString("WEBVTT\n")
	for _, s := range segs {
		text := strings.Join(strings.Fields(s.row.Dialogue), " ")
		if text == "" || s.row.AudioMode == "silent" {
			continue
		}
		cues++
		start, end := clock(s.startMs), clock(s.startMs+s.ms)
		fmt.Fprintf(&b, "\n%d\n%s --> %s\n%s\n", cues, start, end, html.EscapeString(text))
		fmt.Fprintf(&r, "%d\n%s --> %s\n%s\n\n", cues, strings.Replace(start, ".", ",", 1), strings.Replace(end, ".", ",", 1), text)
	}
	return []byte(b.String()), []byte(r.String()), cues
}

func manifestOf(segs []segment, cues int, vttChecksum string) (Manifest, int64) {
	m := Manifest{
		Format:       ManifestFormat{Container: "mp4", VideoCodec: "h264", AudioCodec: "aac", Width: Width, Height: Height, FPS: FPS},
		Subtitles:    ManifestSubtitles{Format: "webvtt", EmbeddedAs: "mov_text", Cues: cues, Checksum: vttChecksum},
		AIDisclosure: ManifestAIDisclosure{Marker: "metadata", Text: Disclosure, Label: DisclosureLabel},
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
