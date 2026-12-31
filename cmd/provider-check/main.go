// Command provider-check validates Voice, Voice Design (ElevenLabs), Talking Video, action (fal.ai Wan 2.2), keyframe
// (OpenAI Images) and Claude (planner, Automated QC, traits, voice prompt) Providers.
// It uses the Fake Provider unless --live is given; live runs need --max-cost <= 5 USD
// and stop before submit when the estimate is above it or above PROVIDER_MAX_CALL_USD.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/radityaaa43/platform-video/db/migrations"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/production"
	"github.com/radityaaa43/platform-video/internal/provider"
)

const runCapUSD = 5.0

const usage = `usage: provider-check <command> [flags]

commands:
  voice    --op ID --voice-id V --text "..." [--model eleven_v3] [--lang id]
  talking  --op ID --audio-take N --image path [--wait 20m]
  poll     --op ID [--wait 20m]
  plan     --message "..." [--variants 2]   (Claude script planner: drafts a storyboard for a fictitious brief)
  auto-qc  --frames a.jpg,b.jpg [--portrait master.jpg] [--product sku.jpg] [--aspects identity,anatomy] [--transcript "..."]   (Claude Automated QC: live only, records nothing)
  traits   --image photo.jpg [--subject woman]   (Claude, Step 02 trait extraction; live only; licensed reference photo)
  voice-prompt --image portrait.png   (Claude, Step 04 voice prompt from a master portrait; live only)
  action   --route image_to_video|motion_transfer --image-url U [--video-url U] [--replace] [--prompt "..."]
           [--seconds 5] [--out clip.mp4] [--wait 20m]   (fal.ai Wan 2.2: saves nothing but the clip; pass URLs
           you presigned to expire within 15 minutes)
  keyframe --refs a.png,b.jpg,c.png --prompt "..." [--out keyframe.png]   (OpenAI gpt-image-2.6-sunburst edit, 9:16
           2K, quality medium; reference files in Prompt Template order, at most 16; live only, saves nothing but the still)
           --text-to-image instead of --refs makes a 3:4 master portrait on the generation endpoint
  voice-design --description "..." --text "..." [--name N] [--out preview.mp3]   (ElevenLabs Voice Design eleven_ttv_v3:
           preview text 100-1000 characters; --name also creates the voice; live only, saves nothing but the preview)
  qc       --take N --aspect pronunciation|identity|lip_sync|artifacts --result PASS|FAIL --reviewer NAME [--notes "..."]
  resolve  --op ID (--external-id X | --failed [--cost-usd N]) --notes "what the vendor shows"
  report

Paid calls: add --live --max-cost <USD> (at most 5). A call estimated above it, or above PROVIDER_MAX_CALL_USD
(default 5), is not sent. Without --live the Fake Provider is used.`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	loadDotEnv(".env")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", redact(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context, cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	fs.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	live := fs.Bool("live", false, "call the real Provider (paid)")
	maxCost := fs.Float64("max-cost", 0, "USD cap for this run, required with --live")
	op := fs.String("op", "", "operation ID, stable for one intent")
	voiceID := fs.String("voice-id", "", "Provider voice ID (the locked Voice Version)")
	model := fs.String("model", "eleven_v3", "voice model")
	lang := fs.String("lang", "id", "language code")
	text := fs.String("text", "", "script line")
	fs.StringVar(text, "message", "", "core message of the Ad, for plan")
	fs.StringVar(text, "prompt", "", "action prompt, for action")
	fs.StringVar(text, "transcript", "", "line spoken on camera, for auto-qc")
	route := fs.String("route", "image_to_video", "image_to_video or motion_transfer, for action")
	imageURL := fs.String("image-url", "", "presigned URL of the keyframe, for action")
	videoURL := fs.String("video-url", "", "presigned URL of the motion clip, for motion_transfer")
	replace := fs.Bool("replace", false, "Motion Transfer on animate/replace instead of animate/move")
	seconds := fs.Int("seconds", 5, "Shot length in seconds, for action")
	out := fs.String("out", "", "where action writes the clip (action.mp4) or keyframe the still (keyframe.png)")
	refs := fs.String("refs", "", "comma-separated reference image files in Prompt Template order, for keyframe")
	textToImage := fs.Bool("text-to-image", false, "3:4 master portrait from --prompt alone, for keyframe")
	variants := fs.Int("variants", 2, "number of Variants, for plan")
	audioTake := fs.Int64("audio-take", 0, "audio Take ID with pronunciation QC PASS")
	image := fs.String("image", "", "Character still (png/jpeg)")
	frames := fs.String("frames", "", "comma-separated JPEG frames in order, for auto-qc")
	portrait := fs.String("portrait", "", "master portrait JPEG the frames must match, for auto-qc; without it identity is never PASS")
	product := fs.String("product", "", "SKU reference JPEG the frames must match, for auto-qc; without it sku_colour_logo is never PASS")
	aspects := fs.String("aspects", "", "comma-separated critical aspects, for auto-qc")
	subject := fs.String("subject", "woman", "the Character's subject, for traits")
	wait := fs.Duration("wait", 20*time.Minute, "how long to poll a talking video")
	take := fs.Int64("take", 0, "Take ID")
	aspect := fs.String("aspect", "", "QC aspect")
	result := fs.String("result", "", "PASS or FAIL")
	reviewer := fs.String("reviewer", "", "QC reviewer")
	notes := fs.String("notes", "", "notes")
	externalID := fs.String("external-id", "", "vendor job ID found during reconciliation")
	failed := fs.Bool("failed", false, "close an ambiguous job as failed")
	costUSD := fs.Float64("cost-usd", -1, "what the vendor charged for a failed job, if known")
	description := fs.String("description", "", "voice description, for voice-design")
	name := fs.String("name", "", "voice name; voice-design then also creates the voice")
	fs.Parse(args)

	if *live && (*maxCost <= 0 || *maxCost > runCapUSD) {
		return fmt.Errorf("--live needs --max-cost greater than 0 and at most %.0f USD", runCapUSD)
	}
	capUSD := *maxCost
	if capUSD <= 0 {
		capUSD = runCapUSD
	}
	maxMicros := usdToMicros(capUSD)
	if *live && os.Getenv("PROVIDER_MAX_CALL_USD") != "" {
		perCall, err := envUSDMicros("PROVIDER_MAX_CALL_USD")
		if err != nil {
			return err
		}
		maxMicros = min(maxMicros, perCall)
	}

	if cmd == "plan" { // writes nothing, so it needs no database
		return plan(ctx, *live, maxMicros, *text, *variants)
	}
	switch cmd { // the other Claude commands write nothing either
	case "auto-qc":
		return autoQC(ctx, *live, maxMicros, strings.FieldsFunc(*frames, isComma), *portrait, *product, *aspects, *text)
	case "traits":
		return traits(ctx, *live, maxMicros, *image, *subject)
	case "voice-prompt":
		return voicePrompt(ctx, *live, maxMicros, *image)
	}
	if cmd == "action" { // writes only the clip, so it needs no database
		return action(ctx, *live, maxMicros, provider.ActionVideo{Route: *route, Prompt: *text, KeyframeURI: *imageURL,
			MotionURI: *videoURL, DurationSeconds: *seconds, IdempotencyKey: *op}, *replace, cmp.Or(*out, "action.mp4"), *wait)
	}
	if cmd == "keyframe" { // writes only the still, so it needs no database
		k := provider.Keyframe{Prompt: *text, IdempotencyKey: *op, References: strings.FieldsFunc(*refs, isComma)}
		if *textToImage {
			if len(k.References) > 0 {
				return errors.New("--text-to-image takes no --refs")
			}
			k.TextToImage, k.Size = true, provider.PortraitStillSize
		}
		return keyframe(ctx, *live, maxMicros, k, cmp.Or(*out, "keyframe.png"))
	}
	if cmd == "voice-design" { // writes only the preview, so it needs no database
		return voiceDesign(ctx, *live, maxMicros, provider.VoiceDesign{Description: *description, Text: *text}, *name, cmp.Or(*out, "preview.mp3"))
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set (copy .env.example to .env)")
	}
	if err := migrations.Up(ctx, url); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	svc := &production.Service{Pool: pool, MediaDir: envOr("MEDIA_DIR", "var/media")}
	q := db.New(pool)

	voice, talking, err := providers(*live)
	if err != nil {
		return err
	}

	switch cmd {
	case "voice":
		job, err := svc.EnqueueVoice(ctx, *op, voice, *live, maxMicros, provider.Speech{
			VoiceID: *voiceID, Model: *model, Language: *lang, Text: *text})
		if err != nil {
			return err
		}
		if err := refuseOverCap(job, maxMicros); err != nil {
			return err
		}
		job, err = svc.RunVoice(ctx, job.ID, voice)
		printJob(ctx, q, job)
		return err
	case "talking":
		job, err := svc.EnqueueTalking(ctx, *op, talking, *live, maxMicros, *audioTake, *image)
		if err != nil {
			return err
		}
		if err := refuseOverCap(job, maxMicros); err != nil {
			return err
		}
		if job, err = svc.SubmitTalking(ctx, job.ID, talking); err != nil {
			printJob(ctx, q, job)
			return err
		}
		return pollUntilDone(ctx, svc, q, job, talking, *wait)
	case "poll":
		job, err := q.GetRenderJobByOperation(ctx, *op)
		if err != nil {
			return err
		}
		return pollUntilDone(ctx, svc, q, job, talking, *wait)
	case "qc":
		if err := svc.RecordQC(ctx, *take, *aspect, *result, *reviewer, *notes); err != nil {
			return err
		}
		fmt.Printf("take %d %s=%s recorded\n", *take, *aspect, *result)
		return nil
	case "resolve":
		job, err := q.GetRenderJobByOperation(ctx, *op)
		if err != nil {
			return err
		}
		switch {
		case *externalID != "":
			job, err = svc.AttachExternalID(ctx, job.ID, *externalID)
		case *failed:
			var cost *int64
			if *costUSD >= 0 {
				c := usdToMicros(*costUSD)
				cost = &c
			}
			job, err = svc.ResolveFailed(ctx, job.ID, cost, *notes)
		default:
			return errors.New("resolve needs --external-id or --failed")
		}
		printJob(ctx, q, job)
		return err
	case "report":
		return report(ctx, q)
	default:
		fs.Usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// action runs one image-to-video or Motion Transfer and writes the clip to out. Live, it calls fal.ai once, after the
// estimate is checked against --max-cost; provider-check has no Storage, so the URLs given are sent as they are.
func action(ctx context.Context, live bool, maxMicros int64, a provider.ActionVideo, replace bool, out string, wait time.Duration) error {
	var p production.ActionProvider = provider.NewFakeActions()
	if live {
		rate, err := envUSDMicros("FAL_USD_PER_SECOND")
		if err != nil {
			return err
		}
		if os.Getenv("FAL_KEY") == "" {
			return errors.New("--live needs FAL_KEY in .env")
		}
		p = &provider.Fal{APIKey: os.Getenv("FAL_KEY"), HTTP: &http.Client{Timeout: 2 * time.Minute}, MicrosPerSecond: rate, Replace: replace,
			Presign: func(_ context.Context, u string, _ time.Duration) (string, error) { return u, nil }}
	}
	est := p.EstimateActionMicros(a)
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	id, err := p.SubmitAction(ctx, a)
	if errors.Is(err, provider.ErrAmbiguous) {
		return fmt.Errorf("%w: %s may hold the request; find it in its dashboard before another run. Do not resubmit", err, p.Name())
	} else if err != nil {
		return err
	}
	model := "fake"
	if f, ok := p.(*provider.Fal); ok {
		model = f.Model(a.Route)
	}
	fmt.Printf("submitted %s %s model=%s request=%s estimate=$%.4f\n", p.Name(), a.Route, model, id, usd(est))
	deadline, delay := time.Now().Add(wait), 10*time.Second
	for {
		st, err := p.Status(ctx, id)
		if err != nil {
			fmt.Fprintln(os.Stderr, "poll:", redact(err.Error()))
		}
		switch st.State {
		case provider.VideoCompleted:
			clip, err := p.Download(ctx, st.VideoURL)
			if err != nil {
				return fmt.Errorf("download: %w; poll request %s again for a fresh URL", err, id)
			}
			if err := os.WriteFile(out, clip, 0o600); err != nil {
				return err
			}
			fmt.Printf("done request=%s clip=%s (%d bytes) cost=$%.4f (estimate)\n", id, out, len(clip), usd(est))
			return nil
		case provider.VideoFailed:
			return fmt.Errorf("request %s failed: %s: %s", id, st.FailureCode, redact(st.FailureMessage))
		}
		if time.Now().Add(delay).After(deadline) {
			return fmt.Errorf("request %s still %s after %s; check it in the dashboard", id, st.State, wait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}

// keyframe makes one still on OpenAI Images from reference files and writes it to out. It has no fake: only --live runs
// it, once, after the estimate is checked against --max-cost. The cost printed is the usage OpenAI reported.
func keyframe(ctx context.Context, live bool, maxMicros int64, k provider.Keyframe, out string) error {
	if !live {
		return errors.New("keyframe has no fake: add --live --max-cost <USD>")
	}
	if os.Getenv("OPENAI_API_KEY") == "" {
		return errors.New("--live needs OPENAI_API_KEY in .env")
	}
	p := &provider.OpenAI{APIKey: os.Getenv("OPENAI_API_KEY"), HTTP: &http.Client{Timeout: 2 * time.Minute}}
	est := p.EstimateKeyframeMicros(k)
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	still, err := p.MakeKeyframe(ctx, k)
	if errors.Is(err, provider.ErrAmbiguous) {
		return fmt.Errorf("%w: OpenAI may have made and charged the still; check its usage dashboard before another run. Do not resend", err)
	} else if err != nil {
		return err
	}
	if err := os.WriteFile(out, still.PNG, 0o600); err != nil {
		return err
	}
	fmt.Printf("done model=%s still=%s (%d bytes) cost=$%.4f (provider) estimate=$%.4f\n", provider.OpenAIImageModel, out, len(still.PNG), usd(still.CostMicros), usd(est))
	return nil
}

// voiceDesign designs one voice preview on ElevenLabs and writes it to out; with name it also creates the voice from it.
// It has no fake: only --live runs it, once, after the estimate is checked against --max-cost.
func voiceDesign(ctx context.Context, live bool, maxMicros int64, d provider.VoiceDesign, name, out string) error {
	if !live {
		return errors.New("voice-design has no fake: add --live --max-cost <USD>")
	}
	rate, err := envUSDMicros("ELEVENLABS_USD_PER_1K_CHARS")
	if err != nil {
		return err
	}
	if os.Getenv("ELEVENLABS_API_KEY") == "" {
		return errors.New("--live needs ELEVENLABS_API_KEY in .env")
	}
	p := &provider.ElevenLabs{APIKey: os.Getenv("ELEVENLABS_API_KEY"), HTTP: &http.Client{Timeout: 2 * time.Minute}, MicrosPerKChars: rate, MaxCallMicros: maxMicros}
	est := p.EstimateVoiceDesignMicros(d)
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	preview, err := p.DesignVoice(ctx, d)
	if errors.Is(err, provider.ErrAmbiguous) {
		return fmt.Errorf("%w: ElevenLabs may have designed and charged the preview; check its usage before another run. Do not resend", err)
	} else if err != nil {
		return err
	}
	if err := os.WriteFile(out, preview.Audio, 0o600); err != nil {
		return err
	}
	fmt.Printf("done model=%s preview=%s generated_voice_id=%s cost=$%.4f (%s) estimate=$%.4f\n", provider.ElevenLabsDesignModel, out, preview.GeneratedVoiceID,
		usd(preview.CostMicros), preview.CostSource, usd(est))
	if name == "" {
		return nil
	}
	voiceID, err := p.CreateVoice(ctx, name, d.Description, preview.GeneratedVoiceID)
	if err != nil {
		return err
	}
	fmt.Printf("created voice_id=%s\n", voiceID)
	return nil
}

func providers(live bool) (production.VoiceProvider, production.TalkingVideoProvider, error) {
	if !live {
		f := &provider.Fake{}
		return f, f, nil
	}
	httpc := &http.Client{Timeout: 2 * time.Minute}
	voiceRate, err := envUSDMicros("ELEVENLABS_USD_PER_1K_CHARS")
	if err != nil {
		return nil, nil, err
	}
	videoRate, err := envUSDMicros("HEYGEN_USD_PER_SECOND")
	if err != nil {
		return nil, nil, err
	}
	keyEL, keyHG := os.Getenv("ELEVENLABS_API_KEY"), os.Getenv("HEYGEN_API_KEY")
	if keyEL == "" || keyHG == "" {
		return nil, nil, errors.New("--live needs ELEVENLABS_API_KEY and HEYGEN_API_KEY in .env")
	}
	return &provider.ElevenLabs{APIKey: keyEL, HTTP: httpc, MicrosPerKChars: voiceRate},
		&provider.HeyGen{APIKey: keyHG, BaseURL: heygenURL, HTTP: httpc, MicrosPerSecond: videoRate}, nil
}

// overCap refuses a call before it is sent. maxMicros is the lower of --max-cost and PROVIDER_MAX_CALL_USD.
func overCap(est, maxMicros int64) error {
	if est <= maxMicros {
		return nil
	}
	return fmt.Errorf("estimate $%.4f exceeds the ceiling $%.4f (the lower of --max-cost and PROVIDER_MAX_CALL_USD); nothing was submitted",
		usd(est), usd(maxMicros))
}

// refuseOverCap also covers a job an earlier run queued under a higher ceiling.
func refuseOverCap(job db.RenderJob, maxMicros int64) error {
	if job.Status == "awaiting_budget_override" {
		return overCap(job.EstimatedCostMicros, min(maxMicros, job.MaxCostMicros))
	}
	if job.Status == "queued" {
		return overCap(job.EstimatedCostMicros, maxMicros)
	}
	return nil
}

var signedQuery = regexp.MustCompile(`(https?://[^\s"?]+)\?[^\s"]*`)

// redact cuts URL queries, where signatures live, and the Provider keys from text a vendor or the HTTP client wrote.
func redact(s string) string {
	s = signedQuery.ReplaceAllString(s, "$1?<redacted>")
	for _, k := range []string{"ANTHROPIC_API_KEY", "ELEVENLABS_API_KEY", "HEYGEN_API_KEY", "FAL_KEY", "OPENAI_API_KEY"} {
		if v := os.Getenv(k); v != "" {
			s = strings.ReplaceAll(s, v, "<redacted>")
		}
	}
	return s
}

func isComma(r rune) bool { return r == ',' }

// pollUntilDone polls with backoff (10s doubling to 60s) until a terminal state or the deadline.
func pollUntilDone(ctx context.Context, svc *production.Service, q *db.Queries, job db.RenderJob, p production.TalkingVideoProvider, wait time.Duration) error {
	deadline, delay := time.Now().Add(wait), 10*time.Second
	for {
		var err error
		if job, err = svc.PollTalking(ctx, job.ID, p); err != nil {
			fmt.Fprintln(os.Stderr, "poll:", redact(err.Error()))
		}
		if job.Status != "pending_provider" && job.Status != "processing" {
			printJob(ctx, q, job)
			return nil
		}
		if time.Now().Add(delay).After(deadline) {
			printJob(ctx, q, job)
			return fmt.Errorf("still %s after %s; run `provider-check poll --op %s` later", job.Status, wait, job.OperationID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}

func printJob(ctx context.Context, q *db.Queries, job db.RenderJob) {
	if job.ID == 0 {
		return
	}
	fmt.Printf("job %d op=%s step=%s provider=%s model=%s status=%s estimate=$%.4f", job.ID, job.OperationID,
		job.Step, job.Provider, job.Model, job.Status, usd(job.EstimatedCostMicros))
	if job.ActualCostMicros.Valid {
		fmt.Printf(" actual=$%.4f (%s)", usd(job.ActualCostMicros.Int64), job.CostSource.String)
	}
	if job.ExternalJobID.Valid {
		fmt.Printf(" external=%s", job.ExternalJobID.String)
	}
	if job.FailureCode.Valid {
		fmt.Printf(" failure=%s: %s", job.FailureCode.String, redact(job.FailureMessage.String))
	}
	if t, err := q.GetTakeByRenderJob(ctx, job.ID); err == nil {
		fmt.Printf("\ntake %d %s %dms %s", t.ID, t.Kind, t.DurationMs, t.Uri)
	}
	fmt.Println()
	if job.Status == "needs_reconciliation" {
		fmt.Println("outcome unknown: check the vendor dashboard, then `provider-check resolve --op " +
			job.OperationID + " --external-id ...` or `--failed --cost-usd ...`. Do not resubmit.")
	}
}

func report(ctx context.Context, q *db.Queries) error {
	rows, err := q.ReportRenderJobs(ctx)
	if err != nil {
		return err
	}
	fmt.Println("| Operation | Step | Provider / model | Live | Status | Estimate USD | Actual USD | Attempts | Latency s | Take | QC | Failure |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|---|---|")
	var liveTotal int64
	for _, r := range rows {
		actual, take := "-", "-"
		if r.ActualCostMicros.Valid {
			actual = fmt.Sprintf("%.4f (%s)", usd(r.ActualCostMicros.Int64), r.CostSource.String)
			if r.Live {
				liveTotal += r.ActualCostMicros.Int64
			}
		}
		if r.TakeID.Valid {
			take = strconv.FormatInt(r.TakeID.Int64, 10)
		}
		fmt.Printf("| %s | %s | %s %s | %t | %s | %.4f | %s | %d | %.1f | %s | %s | %s |\n",
			r.OperationID, r.Step, r.Provider, r.Model, r.Live, r.Status, usd(r.EstimatedCostMicros), actual,
			r.Attempts, float64(r.LatencyMs)/1000, take, r.Qc, r.FailureCode.String)
	}
	fmt.Printf("\nLive actual cost recorded: US$%.4f\n", usd(liveTotal))
	return nil
}

func usd(micros int64) float64    { return float64(micros) / 1e6 }
func usdToMicros(v float64) int64 { return int64(math.Round(v * 1e6)) }
func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envUSDMicros(k string) (int64, error) {
	v, err := strconv.ParseFloat(os.Getenv(k), 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s must be a positive USD price in .env (it drives the pre-submit estimate)", k)
	}
	return usdToMicros(v), nil
}

// loadDotEnv sets KEY=VALUE lines from path without overriding the real environment.
func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		if _, set := os.LookupEnv(strings.TrimSpace(k)); !set {
			os.Setenv(strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"`))
		}
	}
}
