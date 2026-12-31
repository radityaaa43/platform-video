package main

// The Claude commands: script planner, Automated QC, trait extraction and voice-prompt writing. None needs a database,
// and each saves nothing.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/radityaaa43/platform-video/internal/prompt"
	"github.com/radityaaa43/platform-video/internal/provider"
	"github.com/radityaaa43/platform-video/internal/qc"
)

// Tests point these at httptest; empty is the vendor.
var anthropicURL, heygenURL string

// claudeOnly is claudeAdapter for the commands with no Fake: only --live runs them.
func claudeOnly(cmd string, live bool) (*provider.Claude, error) {
	if !live {
		return nil, fmt.Errorf("%s has no fake: add --live --max-cost <USD>", cmd)
	}
	return claudeAdapter()
}

func claudeAdapter() (*provider.Claude, error) {
	if os.Getenv("ANTHROPIC_API_KEY") == "" {
		return nil, errors.New("--live needs ANTHROPIC_API_KEY in .env")
	}
	return &provider.Claude{APIKey: os.Getenv("ANTHROPIC_API_KEY"), BaseURL: anthropicURL, HTTP: &http.Client{Timeout: 10 * time.Minute}}, nil
}

// explainAmbiguous words the error of a paid call whose outcome is unknown.
func explainAmbiguous(err error) error {
	if errors.Is(err, provider.ErrAmbiguous) {
		return fmt.Errorf("%w: Anthropic may have charged this call; check its usage console before another run. Do not resend", err)
	}
	return err
}

func printCost(est, cost int64) {
	fmt.Printf("model=%s estimate=$%.4f cost=$%.4f (provider)\n", provider.ClaudeModel, usd(est), usd(cost))
}

// plan asks the script planner to draft a storyboard for the core message, for a fictitious brief, and prints it.
func plan(ctx context.Context, live bool, maxMicros int64, message string, variants int) error {
	var p interface {
		EstimateScriptMicros(provider.ScriptRequest) int64
		PlanScript(context.Context, provider.ScriptRequest) (provider.Script, error)
	} = &provider.Fake{}
	if live {
		c, err := claudeAdapter()
		if err != nil {
			return err
		}
		p = c
	}
	req := provider.ScriptRequest{CoreMessage: message, Variants: variants, Goal: "Awareness", Audience: "Dewasa muda",
		Language: "id", Tone: "Santai", CTA: "Beli sekarang", Target: 30, Category: "sunscreen", Character: "Sari",
		Subject: "woman", Persona: "Beauty reviewer fiktif", Description: "A fictional 27-year-old with short black hair",
		SKUs: []string{"Sunscreen Contoh - 30 ml"}}
	est := p.EstimateScriptMicros(req)
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	sc, err := p.PlanScript(ctx, req)
	if err != nil {
		return explainAmbiguous(err)
	}
	if live {
		printCost(est, sc.CostMicros)
	} else {
		fmt.Printf("model=%s estimate=$%.4f cost=$%.4f (%s)\n", sc.Model, usd(est), usd(sc.CostMicros), sc.CostSource)
	}
	if len(sc.Shared) == 0 && len(sc.Variants) == 0 {
		return errors.New("the answer holds no storyboard")
	}
	show := func(s provider.ScriptShot) { fmt.Printf("  %-14s %2ds %s\n", s.Role, s.Seconds, s.Dialogue) }
	for _, s := range sc.Shared {
		show(s)
	}
	for i, v := range sc.Variants {
		fmt.Printf("variant %d\n", i+1)
		show(v.Hook)
		show(v.CTA)
	}
	return nil
}

// autoQC judges JPEG frames on the critical aspects, without recording a verdict. Like the worker, it asks a Take's
// aspects or a Video Version's, never a mix.
func autoQC(ctx context.Context, live bool, maxMicros int64, frames []string, portrait, product, aspects, transcript string) error {
	c, err := claudeOnly("auto-qc", live)
	if err != nil {
		return err
	}
	r := provider.QCRequest{Subject: provider.QCTake, Aspects: strings.FieldsFunc(aspects, isComma)}
	if len(r.Aspects) == 0 {
		r.Aspects = slices.DeleteFunc(slices.Clone(qc.Aspects), func(a string) bool { return a == "lip_sync" && transcript == "" })
	}
	only := func(list []string) bool {
		return !slices.ContainsFunc(r.Aspects, func(a string) bool { return !slices.Contains(list, a) })
	}
	switch {
	case only(qc.Aspects):
	case only(qc.FinalAspects):
		r.Subject = provider.QCVideoVersion
	default:
		return fmt.Errorf("--aspects must all be Take aspects (%s) or all Video Version aspects (%s)",
			strings.Join(qc.Aspects, ","), strings.Join(qc.FinalAspects, ","))
	}
	m := provider.QCMedia{Transcript: transcript}
	jpeg := func(f string) ([]byte, error) {
		b, err := os.ReadFile(f)
		if err == nil && http.DetectContentType(b) != "image/jpeg" {
			err = fmt.Errorf("%s is not a JPEG", f)
		}
		return b, err
	}
	for _, f := range frames {
		b, err := jpeg(f)
		if err != nil {
			return err
		}
		m.Frames = append(m.Frames, b)
	}
	if portrait != "" {
		if m.Portrait, err = jpeg(portrait); err != nil {
			return err
		}
	}
	if product != "" {
		if m.Product, err = jpeg(product); err != nil {
			return err
		}
	}
	if len(m.Frames) == 0 {
		return errors.New("auto-qc needs --frames a.jpg,b.jpg")
	}
	r.Media = func(context.Context) (provider.QCMedia, error) { return m, nil }
	var est int64
	r.Sending = func(_ context.Context, e int64) error {
		est = e
		return overCap(e, maxMicros)
	}
	v, err := provider.ClaudeQC{Claude: c}.Review(ctx, r)
	if err != nil {
		if v.CostMicros > 0 {
			printCost(est, v.CostMicros)
		}
		return explainAmbiguous(err)
	}
	printCost(est, v.CostMicros)
	for _, a := range r.Aspects {
		switch {
		case slices.Contains(v.Held, a):
			fmt.Printf("  %s=held for a QC Reviewer\n", a)
		case v.Results[a] == "":
			return fmt.Errorf("the answer holds no verdict for %s", a)
		default:
			fmt.Printf("  %s=%s %s\n", a, v.Results[a], v.Reasons[a])
		}
	}
	return nil
}

// traits runs Step 02 on one licensed reference photo.
func traits(ctx context.Context, live bool, maxMicros int64, image, subject string) error {
	photo, contentType, err := readStill(image)
	if err != nil {
		return err
	}
	pr, err := prompt.Render("step02.traits", prompt.Inputs{Subject: subject})
	if err != nil {
		return err
	}
	p, err := claudeOnly("traits", live)
	if err != nil {
		return err
	}
	req := provider.TraitRequest{Prompt: pr.Text, Image: photo, ContentType: contentType}
	est := p.EstimateTraitsMicros(req)
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	t, err := p.ExtractTraits(ctx, req)
	if err != nil {
		return explainAmbiguous(err)
	}
	printCost(est, t.CostMicros)
	if t.Description == "" {
		return errors.New("the answer holds no description")
	}
	fmt.Println(t.Description)
	return nil
}

// voicePrompt runs Step 04 on one master portrait.
func voicePrompt(ctx context.Context, live bool, maxMicros int64, image string) error {
	portrait, _, err := readStill(image)
	if err != nil {
		return err
	}
	pr, err := prompt.Render("step04.voice", prompt.Inputs{})
	if err != nil {
		return err
	}
	p, err := claudeOnly("voice-prompt", live)
	if err != nil {
		return err
	}
	est := p.EstimateVoicePromptMicros()
	if err := overCap(est, maxMicros); err != nil {
		return err
	}
	d, err := p.WriteVoicePrompt(ctx, provider.VoicePrompt{Prompt: pr.Text, Image: portrait})
	if err != nil {
		return explainAmbiguous(err)
	}
	printCost(est, d.CostMicros)
	if d.Text == "" {
		return errors.New("the answer holds no voice prompt")
	}
	fmt.Println(d.Text)
	return nil
}

func readStill(path string) ([]byte, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	t := http.DetectContentType(b)
	if t != "image/png" && t != "image/jpeg" {
		return nil, "", fmt.Errorf("%s is not a PNG or JPEG", path)
	}
	return b, t, nil
}
