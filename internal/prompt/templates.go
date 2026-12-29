// Package prompt owns the Prompt Templates of Production SOP V2: every SOP prompt with a stable ID and version,
// rendered from typed inputs (ADR-0015). Templates change only through reviewed code; the golden tests pin the wording.
package prompt

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrInvalidInput means the template is unknown or an input it needs has no allowed value.
var ErrInvalidInput = errors.New("prompt: invalid input")

// Inputs are what a Prompt Template is filled from: the Character Version, Shot, SKU and Scene.
type Inputs struct {
	Subject      string // the Character Version's subject, such as "woman"
	Pronouns     string // she_her, he_him or they_them
	Product      string
	ProductState string // closed, open or in_use; empty when the Shot has none
	Action       string // a verb phrase whose subject is the Character, such as "holds the bottle"
	Framing      string
	Space        string // Step 03 place-into-setting, such as "podcast"
	Place        string // Step 03 street scene, such as "new york street"
	Angle        string // side profile, genuine smile or waist-up shot
	Category     string // the product category for the storyboard draft
	Language     string // id or en
	Duration     int    // target seconds of the storyboard draft
	NoScene      bool   // the keyframe has no room and lighting reference image
	NoProduct    bool   // the keyframe has no SKU reference image
	// IdentityImages is how many Character images the keyframe sends before the Scene and the SKU reference.
	IdentityImages int
}

// Prompt is one filled Prompt Template with the SOP step, model and settings it belongs to.
type Prompt struct {
	TemplateID string
	Version    int
	Step       string // the SOP step number, such as "01"
	Model      string
	Settings   string // Indonesian, shown as is
	Text       string
}

type template struct {
	id, step, model, settings string
	version                   int
	text                      string            // placeholders in braces, filled by render
	byLanguage                map[string]string // replaces text when the wording depends on the language
}

const (
	stillModel    = "gpt-image-2.6-sunburst"
	portrait      = "3:4, 2K (1536×2048) · quality medium · 1 output"
	vertical      = "9:16, 2K (1152×2048) · quality medium · 1 output"
	identityImage = "Gambar 1: master portrait final · "
	sceneImages   = "Gambar 1: master portrait final · gambar 2: foto Scene · "
)

// templates are the appendix of spec #180, in SOP order. Where the SOP uses a pronoun as a sentence subject the
// template says "the {subject}", so verbs agree for every pronoun set.
var templates = []template{
	{id: "step01.option4", version: 1, step: "01", model: stillModel, settings: "Gambar 1: potret karakter yang ada · " + portrait,
		text: "Natural front-facing selfie photo taken on an iPhone 15 Pro of a {subject} with human-like skin. Skin should look healthy, with visible pores on the cheeks and nose, a smooth yet natural texture, an even tone with slight natural variation, and looking 100% natural. Faint under-eye softness (not dark), and subtle micro-details that signal real skin. The model looks directly into the camera. The face should look like a real person taken in {their} room in front of white wall with slightly imperfect light."},
	{id: "step01.option3", version: 1, step: "01", model: stillModel, settings: "Gambar 1: hasil Option 4 terpilih · " + portrait,
		text: "Selfie photo taken on iPhone 14 Pro of a {subject} with human-like skin with visible imperfections, uneven skin color - looks 100% natural. Like a natural front-facing iPhone photo taken in {their} room in front of a white wall with slightly imperfect light. The model looks directly into the camera. Skin should look imperfect and human. The face should look like a real person in a casually taken photo."},
	// R&D: the SOP's angle prompts were not visible in its source video.
	{id: "step01.angle", version: 1, step: "01", model: stillModel, settings: identityImage + portrait,
		text: "Hyper-realistic photo of the model from image 1, {angle}. Preserve the exact face, skin texture, hair and identity of image 1."},
	{id: "step01.cafe", version: 1, step: "01", model: stillModel, settings: identityImage + vertical,
		text: "hyper-realistic photo of a model from image 1 sitting in a modern coffee with minimalist design"},
	{id: "step01.beach", version: 1, step: "01", model: stillModel, settings: identityImage + vertical,
		text: "hyper-realistic photo of a model from image 1 walking on beach in Malibu in daylight"},
	{id: "step02.traits", version: 1, step: "02", model: "Claude (vision)",
		settings: "Input: foto referensi berlisensi. Hasilnya menjadi prompt text-to-image " + stillModel + " · 3:4, 2K (1536×2048) · quality medium · 4 output",
		text: "I'm creating a hyper-realistic AI avatar based on this reference photo. Please analyze the image and extract realistic, grounded physical traits, including: apparent age range, Skin tone and undertones, Eye shape, color, and brows, and facial structure (jaw, cheeks, nose, lips, smile lines, etc.). Hair color, length, style, and texture, Visible skin texture: pores, freckles, lines, blemishes, Expression/mood or overall vibe, Notable features (wrinkles, crow's feet, dimples, etc.) Be concise but include all specific visual traits you can infer from the image. Write clearly.\n" +
			`The result describes a new fictional adult, not a likeness of the person in the photo. Write it as one text-to-image prompt that starts: "A portrait of a [apparent age]-year-old {subject} in a studio photography setup with flash lighting and a white background, high-realism, 8K, shallow depth of field."`},
	{id: "step03.recreate", version: 1, step: "03", model: stillModel, settings: sceneImages + vertical,
		text: "Recreate image 2 with model from image 1"},
	{id: "step03.place", version: 1, step: "03", model: stillModel, settings: sceneImages + vertical,
		text: "Add a model from image 1 to a {space} setting as in image 2"},
	{id: "step03.street", version: 1, step: "03", model: stillModel, settings: sceneImages + vertical,
		text: "Hyper-realistic photo taken on iPhone 14 Pro of a model from image 1 standing in a {place}, full body visible and posing with smile in a background similar to image 2"},
	{id: "step04.voice", version: 1, step: "04", model: "Claude (vision)",
		settings: "Input: master portrait final. Hasilnya menjadi prompt ElevenLabs Voice Design · teks preview 100–1000 karakter",
		text:     `Create a voice prompt for a voice that will perfectly fit the model in the image I've uploaded. Prompt for the ElevenLabs "Design Voice" feature.`},
	{id: "step05.pilot", version: 1, step: "05", model: "ElevenLabs text-to-speech + HeyGen Avatar IV",
		settings: "Gambar uji Scene dari Langkah 03 · suara dari Voice Version · 9:16 · 1080p · expressiveness high",
		byLanguage: map[string]string{
			"en": "This is a test lip-sync video to see if we've selected the right voice for this AI influencer!",
			"id": "Ini video uji lip-sync untuk melihat apakah kita sudah memilih suara yang tepat untuk AI influencer ini!",
		}},
	{id: "step06.planner", version: 1, step: "06", model: "Claude", settings: "Diikuti brief, Character, SKU, Scene dan klaim yang disetujui dengan ID-nya · output JSON storyboard",
		text: "Create a {duration}-second vertical {language} {category} product demo. Return a shot list with shot ID, duration, framing, action, dialogue or voice-over, product visibility, and required source assets. Use only approved claims. Avoid fabricated testimonials and exaggerated before/after results. Use natural spoken {language} and short sentences."},
	{id: "step08.composition", version: 2, step: "08", model: stillModel, settings: "Gambar: master portrait dan sudut, Scene, referensi SKU · " + vertical,
		text: "{references}. Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. Create a vertical smartphone {framing} frame: the {subject} {action}, natural wrist angle, realistic fingers, correct product scale and orientation. Preserve the exact packaging{product state} and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour."},
	{id: "step09.i2v", version: 1, step: "09", model: "Wan 2.2 image-to-video (fal.ai)", settings: "Dari gambar awal Shot yang lulus Take QC · 720p, diskalakan ke 1080×1920 saat assembly",
		text: "A single continuous smartphone shot. The {subject} {action}, then holds still. Preserve {their} face, natural skin, fingers and the exact product geometry. No sudden movement, no camera zoom, no object morphing. Keep natural lighting and realistic grip."},
	{id: "step09.motion", version: 1, step: "09", model: "Wan 2.2 Animate (fal.ai)", settings: "Referensi gerak berlisensi · 720p, diskalakan ke 1080×1920 saat assembly",
		text: "A single fixed smartphone close-up. The adult model {action}. Preserve the product geometry, product colour, hand anatomy, facial identity, and natural lighting. No camera zoom or object morphing."},
	{id: "step10.talking", version: 1, step: "10", model: "HeyGen Avatar IV", settings: "Audio terkunci · 9:16 · 1080p · expressiveness high (low saat Regenerate)",
		text: "Natural handheld smartphone UGC framing, relaxed eye contact, subtle head movement, natural blinking and conversational expression. Preserve identity, hairstyle, wardrobe, background and skin texture. Avoid exaggerated gestures and artificial facial smoothing."},
}

var (
	possessive    = map[string]string{"she_her": "her", "he_him": "his", "they_them": "their"}
	languageNames = map[string]string{"id": "Indonesian", "en": "English"}
	productStates = map[string]string{"": "", "closed": ", closed", "open": ", open", "in_use": ", in use"} // the GLOSSARY words, as the appendix places them
)

// IDs lists every template ID in SOP order.
func IDs() []string {
	out := make([]string, len(templates))
	for i, t := range templates {
		out[i] = t.id
	}
	return out
}

// Character fills the Step 01 to 05 Prompt Templates for an operator working outside Studio. The Scene
// placeholders stay as the SOP's guide writes them, for the operator to replace;
// without a subject and pronouns there is nothing to fill.
func Character(subject, pronouns string) ([]Prompt, error) {
	out := []Prompt{}
	if subject == "" || pronouns == "" {
		return out, nil
	}
	in := Inputs{Subject: subject, Pronouns: pronouns, Space: "[space]", Place: "[place]"}
	steps := []struct{ id, angle, language string }{
		{id: "step01.option4"}, {id: "step01.option3"},
		{id: "step01.angle", angle: "side profile"}, {id: "step01.angle", angle: "genuine smile"}, {id: "step01.angle", angle: "waist-up shot"},
		{id: "step01.cafe"}, {id: "step01.beach"}, {id: "step02.traits"},
		{id: "step03.recreate"}, {id: "step03.place"}, {id: "step03.street"}, {id: "step04.voice"},
		{id: "step05.pilot", language: "en"}, {id: "step05.pilot", language: "id"},
	}
	for _, s := range steps {
		in.Angle, in.Language = s.angle, s.language
		p, err := Render(s.id, in)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

var settingsSize = regexp.MustCompile(`\((\d+)×(\d+)\)`)

// StillSize is the pixel size a template's settings state, as the image API takes it ("1536x2048"), so the record and
// the request cannot differ; empty when they state none.
func StillSize(settings string) string {
	if m := settingsSize.FindStringSubmatch(settings); m != nil {
		return m[1] + "x" + m[2]
	}
	return ""
}

// Portrait is the Step 02 text-to-image request of a master portrait: the physical description, which Step 02 writes as
// one text-to-image prompt, is the whole prompt, so it has no template ID.
func Portrait(description string) Prompt {
	return Prompt{Step: "02", Model: stillModel, Settings: portrait, Text: description}
}

// VoiceDesign is the Step 04 ElevenLabs Voice Design request: the voice description Step 04's voice prompt wrote is the
// whole prompt, so it has no template ID, and the preview text goes with it.
func VoiceDesign(description string) Prompt {
	return Prompt{Step: "04", Model: "ElevenLabs Voice Design (eleven_ttv_v3)", Settings: "Teks preview 100–1000 karakter dalam bahasa Campaign · 1 preview per permintaan", Text: description}
}

// Render fills the template id from in. A reference the keyframe does not have is left out and the images after it
// are renumbered.
func Render(id string, in Inputs) (Prompt, error) {
	i := slices.IndexFunc(templates, func(t template) bool { return t.id == id })
	if i < 0 {
		return Prompt{}, ErrInvalidInput
	}
	t := templates[i]
	text := t.text
	if t.byLanguage != nil {
		text = t.byLanguage[in.Language]
	}
	their, okPronouns := possessive[in.Pronouns]
	language, okLanguage := languageNames[in.Language]
	state, okState := productStates[in.ProductState]
	switch {
	case text == "",
		!okPronouns && strings.Contains(text, "{their}"),
		!okLanguage && strings.Contains(text, "{language}"),
		!okState && strings.Contains(text, "{product state}"),
		in.IdentityImages < 1 && strings.Contains(text, "{references}"):
		return Prompt{}, ErrInvalidInput
	}
	text = strings.NewReplacer(
		"{references}", references(in),
		"{subject}", in.Subject,
		"{their}", their,
		"{product state}", state,
		"{product}", in.Product,
		"{action}", in.Action,
		"{framing}", in.Framing,
		"{space}", in.Space,
		"{place}", in.Place,
		"{angle}", in.Angle,
		"{category}", in.Category,
		"{language}", language,
		"{duration}", strconv.Itoa(in.Duration),
	).Replace(text)
	return Prompt{TemplateID: t.id, Version: t.version, Step: t.step, Model: t.model, Settings: t.settings, Text: text}, nil
}

// references is the keyframe's opening sentence, numbered in the order the images are sent: the identity images as one
// range, then the Scene, then the SKU reference.
func references(in Inputs) string {
	n := in.IdentityImages
	refs := []string{"image 1 is the identity reference"}
	if n > 1 {
		refs[0] = "images 1–" + strconv.Itoa(n) + " are the identity references"
	}
	if !in.NoScene {
		n++
		refs = append(refs, "image "+strconv.Itoa(n)+" is the room and lighting reference")
	}
	if !in.NoProduct {
		n++
		refs = append(refs, "image "+strconv.Itoa(n)+" is the exact "+in.Product+" product reference")
	}
	return "I" + strings.Join(refs, ", ")[1:] // the sentence opens with "Image 1" or "Images 1–n"
}
