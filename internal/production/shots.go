package production

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/radityaaa43/platform-video/internal/access"
	"github.com/radityaaa43/platform-video/internal/audit"
	"github.com/radityaaa43/platform-video/internal/catalog"
	"github.com/radityaaa43/platform-video/internal/db"
	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/provider"
)

// KeyframeCandidates is how many stills each Shot gets (Workflow V2 Step 08 asks for 2 to 4). TalkingCandidates is how
// many talking videos a Talking Shot gets from its locked audio (Step 10).
const (
	KeyframeCandidates = 2
	TalkingCandidates  = 2
)

// SpeechCharsPerSecond is the planning assumption behind a voice estimate: about 150 words a minute.
const SpeechCharsPerSecond = 15

// Step names of the Render Jobs of automatic production.
const (
	StepKeyframe       = "keyframe"
	StepImageToVideo   = "image_to_video"
	StepMotionTransfer = "motion_transfer"
	StepVoice          = "voice"
	StepTalkingVideo   = "talking_video"
	StepMasterPortrait = "master_portrait" // a Character Study's still: owned by a draft Character Version, not a Shot
	// The voice Character Studies of SOP Step 04: the voice description a vision model writes from the master portrait,
	// and one Voice Design preview of that description.
	StepVoiceDescription = "voice_description"
	StepVoiceDesign      = "voice_design"
)

// KeyframeProvider generates the stills of a Shot. Like every paid Provider it honors the idempotency key, so Find can
// tell whether a submit that timed out reached the vendor.
type KeyframeProvider interface {
	Name() string
	EstimateKeyframeMicros(provider.Keyframe) int64
	SubmitKeyframe(context.Context, provider.Keyframe) (string, error)
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
	Status(context.Context, string) (provider.VideoStatus, error)
	Download(context.Context, string) ([]byte, error)
}

// StillMaker is a KeyframeProvider whose vendor answers with the still itself (OpenAI Images): the Runner stores it as
// the Take in the same call, as it does speech, and never calls its queue methods. An uncertain call waits for an
// operator (Find has no lookup), never a second paid call.
type StillMaker interface {
	KeyframeProvider
	MakeKeyframe(context.Context, provider.Keyframe) (provider.Still, error)
}

// VoiceDesigner is a VoiceProvider that also designs voices (ElevenLabs Voice Design, SOP Step 04). A design answers
// with its preview in the same call, as speech does, so an uncertain call waits for an operator, never a second paid
// call. CreateVoice makes a chosen preview a voice of the vendor account.
type VoiceDesigner interface {
	VoiceProvider
	EstimateVoiceDesignMicros(provider.VoiceDesign) int64
	DesignVoice(context.Context, provider.VoiceDesign) (provider.VoicePreview, error)
	CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (voiceID string, err error)
}

// VoicePrompter writes the voice description of SOP Step 04 from the master portrait (Claude vision), in one call.
type VoicePrompter interface {
	Name() string
	EstimateVoicePromptMicros() int64
	WriteVoicePrompt(context.Context, provider.VoicePrompt) (provider.VoiceDescription, error)
}

// ActionProvider animates a keyframe: image-to-video, or Motion Transfer from source assets.
type ActionProvider interface {
	Name() string
	EstimateActionMicros(provider.ActionVideo) int64
	SubmitAction(context.Context, provider.ActionVideo) (string, error)
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
	Status(context.Context, string) (provider.VideoStatus, error)
	Download(context.Context, string) ([]byte, error)
}

// TalkingShotProvider is a TalkingVideoProvider that also says whether it holds the work of an idempotency key, so a
// submit that timed out is reconciled and never repeated.
type TalkingShotProvider interface {
	TalkingVideoProvider
	Find(ctx context.Context, idempotencyKey string) (externalID string, found bool, err error)
}

// Estimator prices the Render Jobs of a Shot. It makes no call: every method is arithmetic on a unit rate.
type Estimator interface {
	EstimateKeyframeMicros(provider.Keyframe) int64
	EstimateActionMicros(provider.ActionVideo) int64
	EstimateVoiceMicros(provider.Speech) int64
	EstimateVideoMicros(provider.TalkingVideo) int64
}

// ShotPlan is what a Shot needs from Providers: Keyframes stills, then one Action job (a step name, or "" for none). A
// Talking Shot has a Voice job instead, and Talking candidates once its audio and a still exist. A voice-over Shot has
// both a Voice job and its Action job.
type ShotPlan struct {
	Keyframes int
	Action    string
	Voice     bool
	Talking   int
}

// PlanFor decides the Render Jobs of a Shot by its Production Route (Workflow V2 Steps 08 to 10). Real Footage needs
// no stills or video, as an Editor imports a licensed clip as a Take; only its voice-over is made. A Talking Shot's clips
// are made from its locked audio (ADR 0009).
func PlanFor(route, audioMode string) ShotPlan {
	if route == "real_footage" {
		return ShotPlan{Voice: audioMode == "voice_over"} // a talking clip keeps its own sound
	}
	p := ShotPlan{Keyframes: KeyframeCandidates, Voice: audioMode == "talking" || audioMode == "voice_over"} // audio first (SOP Step 10)
	switch {
	case audioMode == "talking":
		p.Talking = TalkingCandidates
	case route == "motion_transfer":
		p.Action = StepMotionTransfer
	default:
		p.Action = StepImageToVideo
	}
	return p
}

// Jobs is how many Render Jobs the plan creates.
func (p ShotPlan) Jobs() int32 {
	n := int32(p.Keyframes + p.Talking)
	if p.Action != "" {
		n++
	}
	if p.Voice {
		n++
	}
	return n
}

// Micros is the information-only estimate of the plan for a Shot lasting seconds, in US$ micros.
func (p ShotPlan) Micros(e Estimator, seconds int) int64 {
	m := int64(p.Keyframes) * e.EstimateKeyframeMicros(provider.Keyframe{})
	if p.Action != "" {
		m += e.EstimateActionMicros(provider.ActionVideo{Route: p.Action, DurationSeconds: seconds})
	}
	if p.Voice {
		m += e.EstimateVoiceMicros(provider.Speech{Text: strings.Repeat("x", seconds*SpeechCharsPerSecond)})
	}
	m += int64(p.Talking) * e.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: int64(seconds) * 1000})
	return m
}

// KeyframeInput is what a keyframe Render Job is idempotent over: the pinned references it composes a still from.
type KeyframeInput struct {
	ShotID             int64  `json:"shot_id,omitempty"` // none for a Character Study
	Candidate          int    `json:"candidate"`
	Prompt             string `json:"prompt"`
	CharacterVersionID int64  `json:"character_version_id"`
	SceneVersionID     int64  `json:"scene_version_id,omitempty"`
	SKUAssetID         int64  `json:"sku_asset_id,omitempty"`
	StudySource        string `json:"study_source,omitempty"` // a Character Study's source, such as side_profile
	Size               string `json:"size,omitempty"`         // a Study still's, from its template settings; none is 9:16
	RenderLog
}

// StudyInput is what a Character Study's Render Job is idempotent over: a keyframe input with the Study's render log,
// and for a voice design the preview text and its language.
type StudyInput struct {
	KeyframeInput
	PreviewText string `json:"preview_text,omitempty"`
	Language    string `json:"language,omitempty"`
}

// ActionInput is what an action Render Job is idempotent over.
type ActionInput struct {
	ShotID          int64   `json:"shot_id"`
	KeyframeTakeID  int64   `json:"keyframe_take_id"`
	Prompt          string  `json:"prompt"`
	DurationSeconds int     `json:"duration_seconds"`
	SourceAssetIDs  []int64 `json:"source_asset_ids,omitempty"`
	RenderLog
}

// RenderLog is what a keyframe, action or talking job input records beside its rendered prompt, for the SOP's render log: the
// Prompt Template and its version, the model pin and its settings, and the files sent with their checksums.
type RenderLog struct {
	TemplateID      string      `json:"template_id"`
	TemplateVersion int         `json:"template_version"`
	Model           string      `json:"model"`
	Settings        string      `json:"settings"`
	References      []Reference `json:"references"`
}

// Reference is one file a job sends to its Provider, and the Storage key a live Provider reads it from.
type Reference struct {
	Kind   string `json:"kind"` // character_image, character_check, scene_version, sku_asset, source_asset, keyframe_take or audio_take
	ID     int64  `json:"id"`
	SHA256 string `json:"sha256"`
	Key    string `json:"key,omitempty"`
}

// VoiceInput is what a voice Render Job is idempotent over: the pinned Voice Version and the words to say.
type VoiceInput struct {
	provider.Speech
	ShotID         int64 `json:"shot_id,omitempty"` // none for a lip-sync Character Study
	VoiceVersionID int64 `json:"voice_version_id"`
}

// LipSyncInput is what the talking job of a lip-sync Character Study (Step 05) is idempotent over: the voice job whose
// audio speaks the test line, and the still it animates, sent with the Step 10 motion prompt as a talking Shot is. Its
// prompt is the test line, and its render log the step05.pilot Prompt Template and the still.
type LipSyncInput struct {
	CharacterVersionID int64  `json:"character_version_id"`
	Candidate          int    `json:"candidate"`
	StudySource        string `json:"study_source"`
	VoiceJobID         int64  `json:"voice_job_id"`
	Prompt             string `json:"prompt"`
	Expressiveness     string `json:"expressiveness"`
	MotionPrompt       string `json:"motion_prompt"`
	RenderLog
}

// TalkingShotInput is what a talking Render Job is idempotent over: the Shot's locked audio Take, the still the
// candidate animates, and the Avatar IV expressiveness and Step 10 motion prompt it is sent with. Jobs queued before it
// carried a render log have none.
type TalkingShotInput struct {
	ShotID         int64  `json:"shot_id"`
	Candidate      int    `json:"candidate"`
	AudioTakeID    int64  `json:"audio_take_id"`
	KeyframeTakeID int64  `json:"keyframe_take_id"`
	Expressiveness string `json:"expressiveness"`
	MotionPrompt   string `json:"motion_prompt"`
	RenderLog
}

// The talking expressiveness settings: the SOP's "Expressive" for every talking job, and its calmer "Stable" that
// Regenerate may ask for when gestures are too strong.
const (
	ExpressivenessHigh = "high"
	ExpressivenessLow  = "low"
)

// ErrInvalidExpressiveness means a regeneration asked for a talking setting other than high or low.
var ErrInvalidExpressiveness = errors.New("expressiveness must be high or low")

// talkingInput is one talking candidate's input, sent with expressiveness and the Step 10 motion prompt.
func talkingInput(ctx context.Context, q *db.Queries, shotID int64, candidate int, audio db.GetShotAudioTakeRow, stillID int64, expressiveness string) (TalkingShotInput, error) {
	still, err := q.GetTake(ctx, stillID)
	if err != nil {
		return TalkingShotInput{}, err
	}
	p, err := prompt.Render("step10.talking", prompt.Inputs{})
	return TalkingShotInput{ShotID: shotID, Candidate: candidate, AudioTakeID: audio.ID, KeyframeTakeID: stillID,
		Expressiveness: expressiveness, MotionPrompt: p.Text,
		RenderLog: RenderLog{TemplateID: p.TemplateID, TemplateVersion: p.Version, Model: p.Model, Settings: p.Settings, References: []Reference{
			{Kind: "audio_take", ID: audio.ID, SHA256: audio.Checksum}, {Kind: "keyframe_take", ID: still.ID, SHA256: still.Checksum}}}}, err
}

// RenderArgs is the River job of one Render Job. The job is idempotent: running it again finds the Render Job where the
// last run left it, so a retry never submits twice.
type RenderArgs struct {
	RenderJobID int64 `json:"render_job_id"`
}

func (RenderArgs) Kind() string { return "render_job" }

type shotRow = db.GetShotForProductionRow

// jobOwner is the Brand, Campaign and Variant a Render Job is attributed to, and the user whose lock asked for it.
type jobOwner struct{ brandID, campaignID, variantID, requestedBy int64 }

// framingWords are the Shot framings as the Prompt Templates say them.
var framingWords = map[string]string{"wide": "wide", "medium": "medium", "close_up": "close-up"}

// actionTemplates are the Step 09 Prompt Templates of the action steps.
var actionTemplates = map[string]string{StepImageToVideo: "step09.i2v", StepMotionTransfer: "step09.motion"}

// fill renders the Prompt Template templateID from the Shot, its Character Version, its SKU and its Scene. The render log
// lists refs, then the Shot's reference files whose kind is one of kinds: the files this job sends.
func fill(ctx context.Context, q *db.Queries, brandID int64, sh shotRow, templateID string, refs []Reference, kinds ...string) (string, RenderLog, error) {
	f, err := q.GetShotPromptFacts(ctx, db.GetShotPromptFactsParams{ID: sh.ID, BrandID: brandID})
	if err != nil {
		return "", RenderLog{}, err
	}
	files, err := q.ListShotReferences(ctx, db.ListShotReferencesParams{ID: sh.ID, BrandID: brandID})
	if err != nil {
		return "", RenderLog{}, err
	}
	refs = append([]Reference{}, refs...)
	identity := 0 // the Character images sent, which the Step 08 sentence numbers before the Scene and the SKU
	for _, r := range files {
		if slices.Contains(kinds, r.Kind) {
			refs = append(refs, Reference{Kind: r.Kind, ID: r.ID, SHA256: r.Sha256, Key: r.ObjectKey})
			if r.Kind == "character_image" {
				identity++
			}
		}
	}
	p, err := prompt.Render(templateID, prompt.Inputs{Subject: f.Subject, Pronouns: f.Pronouns, Product: f.SkuName, ProductState: f.ProductState.String,
		Action: sh.Action, Framing: framingWords[sh.Framing], NoScene: !sh.SceneVersionID.Valid, NoProduct: !sh.SkuAssetID.Valid,
		IdentityImages: identity})
	if err != nil {
		return "", RenderLog{}, fmt.Errorf("prompt of Shot %d: %w", sh.ID, err)
	}
	text := strings.Join(strings.Fields(p.Text), " ") // a Shot without framing leaves no double space
	return text, RenderLog{TemplateID: p.TemplateID, TemplateVersion: p.Version, Model: p.Model, Settings: p.Settings, References: refs}, nil
}

// keyframeInput is the input of a keyframe job of sh, filled from the Step 08 composition template; the caller sets the
// candidate.
func keyframeInput(ctx context.Context, q *db.Queries, brandID int64, sh shotRow) (KeyframeInput, error) {
	text, rl, err := fill(ctx, q, brandID, sh, "step08.composition", nil, "character_image", "scene_version", "sku_asset")
	return KeyframeInput{ShotID: sh.ID, Prompt: text, CharacterVersionID: sh.CharacterVersionID, SceneVersionID: sh.SceneVersionID.Int64,
		SKUAssetID: sh.SkuAssetID.Int64, RenderLog: rl}, err
}

// actionInput is the input of the action job step of sh animating the keyframe Take still, filled from its Step 09 template.
func actionInput(ctx context.Context, q *db.Queries, brandID int64, sh shotRow, step string, still int64) (ActionInput, error) {
	take, err := q.GetTake(ctx, still)
	if err != nil {
		return ActionInput{}, err
	}
	text, rl, err := fill(ctx, q, brandID, sh, actionTemplates[step], []Reference{{Kind: "keyframe_take", ID: take.ID, SHA256: take.Checksum}}, "source_asset")
	return ActionInput{ShotID: sh.ID, KeyframeTakeID: still, Prompt: text, DurationSeconds: int(sh.DurationSeconds), SourceAssetIDs: sh.SourceAssetIds, RenderLog: rl}, err
}

// StartVersion creates the keyframe Render Jobs of a locked Storyboard Version in the lock's own transaction, so a lock
// that commits always has its production queued and one that rolls back leaves nothing. A Shot already produced for
// another Variant has its jobs already: its operation IDs exist, so nothing is created or charged again.
func (r *Runner) StartVersion(ctx context.Context, tx pgx.Tx, brandID, versionID int64) error {
	q := db.New(tx)
	at, err := q.GetVersionAttribution(ctx, db.GetVersionAttributionParams{ID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	owner := jobOwner{brandID, at.CampaignID, at.VariantID, at.LockedBy.Int64}
	shots, err := q.ListVersionProductionShots(ctx, db.ListVersionProductionShotsParams{VersionID: versionID, BrandID: brandID})
	if err != nil {
		return err
	}
	for _, sh := range shots {
		plan := PlanFor(sh.ProductionRoute, sh.AudioMode)
		if plan.Voice {
			if err := r.startVoice(ctx, tx, owner, sh.ID, fmt.Sprintf("shot-%d-voice", sh.ID)); err != nil {
				return err
			}
		}
		if plan.Keyframes == 0 {
			continue // Real Footage: no still, so no prompt to fill (its speech is already queued above)
		}
		in, err := keyframeInput(ctx, q, brandID, shotRow(sh))
		if err != nil {
			return err
		}
		for c := 1; c <= plan.Keyframes; c++ {
			in.Candidate = c
			est := r.Keyframes.EstimateKeyframeMicros(provider.Keyframe{})
			if err := r.createJob(ctx, tx, owner, sh.ID, StepKeyframe, fmt.Sprintf("shot-%d-keyframe-%d", sh.ID, c), r.Keyframes.Name(), est, in); err != nil {
				return err
			}
		}
	}
	return nil
}

// startVoice queues the voice Render Job of a talking or voice-over Shot: its dialogue, in the Campaign's language,
// spoken with the ElevenLabs voice of the Voice Version the Character Version's gate pinned, by the pinned model.
// Talking jobs wait for the audio it makes.
func (r *Runner) startVoice(ctx context.Context, tx pgx.Tx, o jobOwner, shotID int64, op string) error {
	v, err := db.New(tx).GetShotVoice(ctx, db.GetShotVoiceParams{ID: shotID, BrandID: o.brandID})
	if err != nil {
		return fmt.Errorf("the Character Version of Shot %d has no locked Voice Version: %w", shotID, err)
	}
	if !v.ProviderVoiceID.Valid {
		return fmt.Errorf("the Voice Version of Shot %d has no ElevenLabs voice ID", shotID) // the lock's gate refuses this first
	}
	in := VoiceInput{Speech: provider.Speech{VoiceID: v.ProviderVoiceID.String, Model: provider.ElevenLabsModel, Language: v.Language, Text: strings.TrimSpace(v.Dialogue)},
		ShotID: shotID, VoiceVersionID: v.VoiceVersionID.Int64}
	return r.createJob(ctx, tx, o, shotID, StepVoice, op, r.Voice.Name(), r.Voice.EstimateVoiceMicros(in.Speech), in)
}

// createJob records one Render Job with its Cost Entry (the estimate, before any submit) and queues its River job. An
// operation ID that exists means the work is already planned or done, so it creates nothing.
func (r *Runner) createJob(ctx context.Context, tx pgx.Tx, o jobOwner, shotID int64, step, op, prov string, estimate int64, input any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return err
	}
	q := db.New(tx)
	job, err := q.CreateShotRenderJob(ctx, db.CreateShotRenderJobParams{OperationID: op, Step: step, Provider: prov, Input: raw,
		InputChecksum: checksum(raw), EstimatedMicros: estimate, BrandID: pgtype.Int8{Int64: o.brandID, Valid: true},
		CampaignID: pgtype.Int8{Int64: o.campaignID, Valid: true}, VariantID: pgtype.Int8{Int64: o.variantID, Valid: true},
		ShotID: pgtype.Int8{Int64: shotID, Valid: true}, RequestedBy: pgtype.Int8{Int64: o.requestedBy, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := q.InsertCostEntry(ctx, db.InsertCostEntryParams{RenderJobID: job.ID, BrandID: o.brandID, CampaignID: o.campaignID,
		VariantID: o.variantID, ShotID: shotID, EstimatedMicros: estimate}); err != nil {
		return err
	}
	_, err = r.Client.InsertTx(ctx, tx, RenderArgs{RenderJobID: job.ID}, nil)
	return err
}

// StudyEstimateMicros is the information-only estimate of one Character Study before its inputs are known: one 3:4
// portrait still, the larger of the two sizes, on the keyframe rate card.
func (r *Runner) StudyEstimateMicros() int64 {
	return r.Keyframes.EstimateKeyframeMicros(provider.Keyframe{Size: provider.PortraitStillSize})
}

// LipSyncEstimateMicros is the information-only estimate of one lip-sync Character Study: the Indonesian test line (the
// longer one) spoken, and a talking video as long as it takes to say.
func (r *Runner) LipSyncEstimateMicros() int64 {
	p, _ := prompt.Render("step05.pilot", prompt.Inputs{Language: "id"})
	voice, talking := r.lipSyncEstimates(p.Text)
	return voice + talking
}

// VoiceStudyEstimates are the information-only estimates of the voice Studies: one description, and a design per 1,000
// characters of preview text, which is all a design is priced by. Each is nil when no Provider can make it.
func (r *Runner) VoiceStudyEstimates() (description, designPerKChar *int64) {
	if r.Prompter != nil {
		e := r.Prompter.EstimateVoicePromptMicros()
		description = &e
	}
	if d, err := r.designer(); err == nil {
		e := d.EstimateVoiceDesignMicros(provider.VoiceDesign{Text: strings.Repeat("a", 1000)})
		designPerKChar = &e
	}
	return description, designPerKChar
}

// lipSyncEstimates are the estimates of a lip-sync Study's voice job and talking job for its test line.
func (r *Runner) lipSyncEstimates(line string) (voice, talking int64) {
	ms := int64(len([]rune(line))) * 1000 / SpeechCharsPerSecond
	return r.Voice.EstimateVoiceMicros(provider.Speech{Text: line}), r.Talking.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: ms})
}

// QueueStudy records the Render Job of one Character Study (ADR-0014) in tx: owned by the draft Character Version, with
// its Cost Entry attributed to the Character's Brand or, for an Agency-owned Character, to Agency Overhead. A master
// portrait is made on the keyframe still Provider, a voice description on the VoicePrompter and a voice design on the
// voice Provider, each priced by its own rate card. A lip-sync Study is two jobs (queueLipSync).
func (r *Runner) QueueStudy(ctx context.Context, tx pgx.Tx, s catalog.StudyRequest) (int64, error) {
	if s.Voice != nil {
		return r.queueLipSync(ctx, tx, s)
	}
	in := StudyInput{KeyframeInput: KeyframeInput{Candidate: s.Candidate, Prompt: s.Prompt.Text, CharacterVersionID: s.CharacterVersionID, StudySource: s.Source,
		Size:      prompt.StillSize(s.Prompt.Settings),
		RenderLog: RenderLog{TemplateID: s.Prompt.TemplateID, TemplateVersion: s.Prompt.Version, Model: s.Prompt.Model, Settings: s.Prompt.Settings}},
		PreviewText: s.PreviewText, Language: s.Language}
	if ref := s.Reference; ref != nil {
		in.References = []Reference{{Kind: "character_image", ID: ref.ID, SHA256: ref.SHA256, Key: ref.Key}}
	}
	if sc := s.Scene; sc != nil { // image 2 of a Scene placement
		in.SceneVersionID = sc.ID
		in.References = append(in.References, Reference{Kind: "scene_version", ID: sc.ID, SHA256: sc.SHA256, Key: sc.Key})
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	step, prov, est := StepMasterPortrait, r.Keyframes.Name(), r.Keyframes.EstimateKeyframeMicros(in.request())
	switch s.Source {
	case StepVoiceDescription:
		if r.Prompter == nil {
			return 0, errors.New("no VoicePrompter is set for voice description Studies")
		}
		step, prov, est = s.Source, r.Prompter.Name(), r.Prompter.EstimateVoicePromptMicros()
	case StepVoiceDesign:
		d, err := r.designer()
		if err != nil {
			return 0, err
		}
		step, prov, est = s.Source, d.Name(), d.EstimateVoiceDesignMicros(provider.VoiceDesign{Description: s.Prompt.Text, Text: s.PreviewText})
	}
	return r.queueCharacterJob(ctx, tx, s, step, s.Operation, prov, est, raw)
}

// queueLipSync records a lip-sync Study (Step 05): a voice job that speaks the test line with the Voice Version's
// ElevenLabs voice, and the talking job returned, which animates the still with that audio once it exists.
func (r *Runner) queueLipSync(ctx context.Context, tx pgx.Tx, s catalog.StudyRequest) (int64, error) {
	v := s.Voice
	voiceEst, talkingEst := r.lipSyncEstimates(s.Prompt.Text)
	raw, err := json.Marshal(VoiceInput{Speech: provider.Speech{VoiceID: v.ProviderVoiceID, Model: provider.ElevenLabsModel, Language: v.Language, Text: s.Prompt.Text},
		VoiceVersionID: v.VoiceVersionID})
	if err != nil {
		return 0, err
	}
	voiceJob, err := r.queueCharacterJob(ctx, tx, s, StepVoice, s.Operation+"-voice", r.Voice.Name(), voiceEst, raw)
	if err != nil {
		return 0, err
	}
	motion, err := prompt.Render("step10.talking", prompt.Inputs{})
	if err != nil {
		return 0, err
	}
	ref := s.Reference
	in := LipSyncInput{CharacterVersionID: s.CharacterVersionID, Candidate: s.Candidate, StudySource: s.Source, VoiceJobID: voiceJob, Prompt: s.Prompt.Text,
		Expressiveness: ExpressivenessHigh, MotionPrompt: motion.Text, RenderLog: RenderLog{TemplateID: s.Prompt.TemplateID, TemplateVersion: s.Prompt.Version,
			Model: s.Prompt.Model, Settings: s.Prompt.Settings, References: []Reference{{Kind: cmp.Or(ref.Kind, "character_image"), ID: ref.ID, SHA256: ref.SHA256, Key: ref.Key}}}}
	if raw, err = json.Marshal(in); err != nil {
		return 0, err
	}
	return r.queueCharacterJob(ctx, tx, s, StepTalkingVideo, s.Operation, r.Talking.Name(), talkingEst, raw)
}

// queueCharacterJob records one Render Job of the Study's Character Version with its Cost Entry, attributed to the
// Character's Brand or Agency Overhead, and queues its River job.
func (r *Runner) queueCharacterJob(ctx context.Context, tx pgx.Tx, s catalog.StudyRequest, step, op, prov string, est int64, raw []byte) (int64, error) {
	brand := pgtype.Int8{Int64: s.Owner.BrandID, Valid: !s.Owner.Agency}
	q := db.New(tx)
	id, err := q.CreateCharacterRenderJob(ctx, db.CreateCharacterRenderJobParams{OperationID: op, Step: step, Provider: prov,
		Input: raw, InputChecksum: checksum(raw), EstimatedMicros: est, BrandID: brand, CharacterVersionID: pgInt(s.CharacterVersionID), RequestedBy: pgInt(s.RequestedBy)})
	if err != nil {
		return 0, err
	}
	if err := q.InsertCharacterCostEntry(ctx, db.InsertCharacterCostEntryParams{RenderJobID: id, BrandID: brand, CharacterVersionID: pgInt(s.CharacterVersionID), EstimatedMicros: est}); err != nil {
		return 0, err
	}
	_, err = r.Client.InsertTx(ctx, tx, RenderArgs{RenderJobID: id}, nil)
	return id, err
}

// CreateVoice makes a voice-design Study's preview a voice of the vendor account and returns its voice ID.
func (r *Runner) CreateVoice(ctx context.Context, name, description, generatedVoiceID string) (string, error) {
	d, err := r.designer()
	if err != nil {
		return "", err
	}
	return d.CreateVoice(ctx, name, description, generatedVoiceID)
}

// designer is the voice Provider as a VoiceDesigner, which every voice Provider but a speech-only one is.
func (r *Runner) designer() (VoiceDesigner, error) {
	if d, ok := r.Voice.(VoiceDesigner); ok {
		return d, nil
	}
	return nil, fmt.Errorf("the voice Provider %s designs no voices", r.Voice.Name())
}

// afterKeyframe starts the action job, or the talking candidates, of a Shot from the first of its stills that passed Take
// QC; while none has passed it does nothing. It runs when a still or the voice job ends. A Character Study has no Shot.
func (r *Runner) afterKeyframe(ctx context.Context, job db.RenderJob) error {
	if !job.ShotID.Valid {
		return nil
	}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error { return r.animate(ctx, tx, job) })
}

// QueueAnimation starts the action job or talking candidates of the Shot whose keyframe Take just passed Take QC, in the
// transaction that records the PASS. Only the first still to pass is animated: the jobs' operation IDs exist after it.
func (r *Runner) QueueAnimation(ctx context.Context, tx pgx.Tx, brandID, takeID int64) error {
	q := db.New(tx)
	take, err := q.GetTake(ctx, takeID)
	if err != nil {
		return err
	}
	job, err := q.GetRenderJob(ctx, take.RenderJobID.Int64)
	if err != nil {
		return err
	}
	return r.animate(ctx, tx, job)
}

// animate is afterKeyframe in tx, for the Shot of job (a keyframe or voice Render Job, whose owner the new jobs keep).
func (r *Runner) animate(ctx context.Context, tx pgx.Tx, job db.RenderJob) error {
	q := db.New(tx)
	// A still's PASS and the end of the voice job may race: each waits for the other to commit, so the later one sees both.
	if _, err := q.LockShotForAttempt(ctx, db.LockShotForAttemptParams{ID: job.ShotID.Int64, BrandID: job.BrandID.Int64}); err != nil {
		return err
	}
	first, err := q.GetShotFirstPassedKeyframe(ctx, job.ShotID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no still has passed: nothing is animated from an unreviewed or failed one
	} else if err != nil {
		return err
	}
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: job.ShotID.Int64, BrandID: job.BrandID.Int64})
	if err != nil {
		return err
	}
	owner := jobOwner{job.BrandID.Int64, job.CampaignID.Int64, job.VariantID.Int64, job.RequestedBy.Int64}
	if PlanFor(sh.ProductionRoute, sh.AudioMode).Talking > 0 {
		return r.startTalking(ctx, tx, owner, sh, first)
	}
	step := PlanFor(sh.ProductionRoute, sh.AudioMode).Action
	if step == "" {
		return nil
	}
	in, err := actionInput(ctx, q, job.BrandID.Int64, sh, step, first)
	if err != nil {
		return err
	}
	est := r.Actions.EstimateActionMicros(provider.ActionVideo{Route: step, DurationSeconds: in.DurationSeconds})
	return r.createJob(ctx, tx, owner, sh.ID, step, fmt.Sprintf("shot-%d-%s", sh.ID, step), r.Actions.Name(), est, in)
}

// startTalking queues the talking candidates of a Shot from its locked audio and its passed still. It runs when the still
// passes or the voice job ends; whichever comes last finds both and creates the jobs, the other finds one missing and does
// nothing.
func (r *Runner) startTalking(ctx context.Context, tx pgx.Tx, owner jobOwner, sh shotRow, still int64) error {
	audio, err := db.New(tx).GetShotAudioTake(ctx, db.GetShotAudioTakeParams{ShotID: pgInt(sh.ID), BrandID: pgInt(owner.brandID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	est := r.Talking.EstimateVideoMicros(provider.TalkingVideo{AudioDurationMs: audio.DurationMs})
	for c := 1; c <= TalkingCandidates; c++ {
		in, err := talkingInput(ctx, db.New(tx), sh.ID, c, audio, still, ExpressivenessHigh)
		if err != nil {
			return err
		}
		if err := r.createJob(ctx, tx, owner, sh.ID, StepTalkingVideo, fmt.Sprintf("shot-%d-talking-%d", sh.ID, c), r.Talking.Name(), est, in); err != nil {
			return err
		}
	}
	return nil
}

// ImportFootage stores a licensed clip as a Take of a Real Footage Shot, in place of a Render Job. The clip is checked
// like every upload, the license note is required, and each import is a new immutable Take.
func (s *Service) ImportFootage(ctx context.Context, actor access.Actor, brandID, shotID int64, filename, license string, file io.Reader) (db.Take, error) {
	q := db.New(s.Pool)
	brand, err := q.GetBrandAccess(ctx, db.GetBrandAccessParams{UserID: actor.UserID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Take{}, access.ErrNotVisible
	} else if err != nil {
		return db.Take{}, err
	}
	if err := access.AuthorizeBrand(brand.HeldRoles, access.ManageStoryboards); err != nil {
		return db.Take{}, err
	}
	license = strings.TrimSpace(license)
	if license == "" || len(license) > 500 {
		return db.Take{}, catalog.ErrInvalidInput
	}
	if err := s.footageShot(ctx, q, brandID, shotID); err != nil {
		return db.Take{}, err
	}
	clip, err := s.Catalog.StageClip(ctx, brandID, "takes", file)
	if err != nil {
		return db.Take{}, err
	}
	var out db.Take
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		qt := db.New(tx)
		out, err = qt.InsertImportedTake(ctx, db.InsertImportedTakeParams{Uri: clip.Key, Checksum: clip.SHA256, DurationMs: clip.DurationMs, SizeBytes: clip.SizeBytes,
			BrandID: pgtype.Int8{Int64: brandID, Valid: true}, ShotID: pgtype.Int8{Int64: shotID, Valid: true}, LicenseNote: license,
			ImportedBy: pgtype.Int8{Int64: actor.UserID, Valid: true}, PosterUri: clip.Poster})
		if err != nil {
			return err
		}
		if err := s.queueTakeQC(ctx, tx, out); err != nil {
			return err
		}
		return audit.Record(ctx, qt, audit.Event{Actor: actor.UserID, Action: "take.imported", Brand: brandID, SubjectType: "take", SubjectID: out.ID,
			Metadata: map[string]string{"shot_id": fmt.Sprint(shotID), "filename": filename}})
	})
	return out, err
}

// footageShot checks the Shot exists in the Brand, is a Real Footage Shot and is used by a locked Storyboard Version.
func (s *Service) footageShot(ctx context.Context, q *db.Queries, brandID, shotID int64) error {
	sh, err := q.GetShotForProduction(ctx, db.GetShotForProductionParams{ID: shotID, BrandID: brandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return access.ErrNotVisible
	} else if err != nil {
		return err
	}
	locked, err := q.ShotIsInLockedVersion(ctx, db.ShotIsInLockedVersionParams{ShotID: shotID, BrandID: brandID})
	if err != nil {
		return err
	}
	if sh.ProductionRoute != "real_footage" || !locked {
		return ErrNotFootageShot
	}
	return nil
}

// ErrNotFootageShot means the Shot is not a Real Footage Shot of a locked Storyboard Version, so it takes no import.
var ErrNotFootageShot = errors.New("shot does not take an imported clip")
