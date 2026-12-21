package prompt_test

import (
	"strings"
	"testing"

	"github.com/radityaaa43/platform-video/internal/prompt"
)

// inputs fills every typed input; only the subject and pronouns change between the three sets.
func inputs(subject, pronouns string) prompt.Inputs {
	return prompt.Inputs{Subject: subject, Pronouns: pronouns, Product: "Glow Serum", ProductState: "open", Action: "holds the serum bottle up to the camera",
		Framing: "medium close-up", Space: "podcast", Place: "new york street", Angle: "side profile", Category: "skincare", Language: "id", Duration: 30, IdentityImages: 1}
}

var pronounSets = []struct{ subject, pronouns string }{{"woman", "she_her"}, {"man", "he_him"}, {"person", "they_them"}}

// expected is the full text per template ID, from the appendix of spec #180: one text per pronoun set, or one for all three.
var expected = map[string][]string{
	"step01.option4": {
		"Natural front-facing selfie photo taken on an iPhone 15 Pro of a woman with human-like skin. Skin should look healthy, with visible pores on the cheeks and nose, a smooth yet natural texture, an even tone with slight natural variation, and looking 100% natural. Faint under-eye softness (not dark), and subtle micro-details that signal real skin. The model looks directly into the camera. The face should look like a real person taken in her room in front of white wall with slightly imperfect light.",
		"Natural front-facing selfie photo taken on an iPhone 15 Pro of a man with human-like skin. Skin should look healthy, with visible pores on the cheeks and nose, a smooth yet natural texture, an even tone with slight natural variation, and looking 100% natural. Faint under-eye softness (not dark), and subtle micro-details that signal real skin. The model looks directly into the camera. The face should look like a real person taken in his room in front of white wall with slightly imperfect light.",
		"Natural front-facing selfie photo taken on an iPhone 15 Pro of a person with human-like skin. Skin should look healthy, with visible pores on the cheeks and nose, a smooth yet natural texture, an even tone with slight natural variation, and looking 100% natural. Faint under-eye softness (not dark), and subtle micro-details that signal real skin. The model looks directly into the camera. The face should look like a real person taken in their room in front of white wall with slightly imperfect light.",
	},
	"step01.option3": {
		"Selfie photo taken on iPhone 14 Pro of a woman with human-like skin with visible imperfections, uneven skin color - looks 100% natural. Like a natural front-facing iPhone photo taken in her room in front of a white wall with slightly imperfect light. The model looks directly into the camera. Skin should look imperfect and human. The face should look like a real person in a casually taken photo.",
		"Selfie photo taken on iPhone 14 Pro of a man with human-like skin with visible imperfections, uneven skin color - looks 100% natural. Like a natural front-facing iPhone photo taken in his room in front of a white wall with slightly imperfect light. The model looks directly into the camera. Skin should look imperfect and human. The face should look like a real person in a casually taken photo.",
		"Selfie photo taken on iPhone 14 Pro of a person with human-like skin with visible imperfections, uneven skin color - looks 100% natural. Like a natural front-facing iPhone photo taken in their room in front of a white wall with slightly imperfect light. The model looks directly into the camera. Skin should look imperfect and human. The face should look like a real person in a casually taken photo.",
	},
	"step01.angle": {"Hyper-realistic photo of the model from image 1, side profile. Preserve the exact face, skin texture, hair and identity of image 1."},
	"step01.cafe":  {"hyper-realistic photo of a model from image 1 sitting in a modern coffee with minimalist design"},
	"step01.beach": {"hyper-realistic photo of a model from image 1 walking on beach in Malibu in daylight"},
	"step02.traits": {
		"I'm creating a hyper-realistic AI avatar based on this reference photo. Please analyze the image and extract realistic, grounded physical traits, including: apparent age range, Skin tone and undertones, Eye shape, color, and brows, and facial structure (jaw, cheeks, nose, lips, smile lines, etc.). Hair color, length, style, and texture, Visible skin texture: pores, freckles, lines, blemishes, Expression/mood or overall vibe, Notable features (wrinkles, crow's feet, dimples, etc.) Be concise but include all specific visual traits you can infer from the image. Write clearly.\n" +
			`The result describes a new fictional adult, not a likeness of the person in the photo. Write it as one text-to-image prompt that starts: "A portrait of a [apparent age]-year-old woman in a studio photography setup with flash lighting and a white background, high-realism, 8K, shallow depth of field."`,
		"I'm creating a hyper-realistic AI avatar based on this reference photo. Please analyze the image and extract realistic, grounded physical traits, including: apparent age range, Skin tone and undertones, Eye shape, color, and brows, and facial structure (jaw, cheeks, nose, lips, smile lines, etc.). Hair color, length, style, and texture, Visible skin texture: pores, freckles, lines, blemishes, Expression/mood or overall vibe, Notable features (wrinkles, crow's feet, dimples, etc.) Be concise but include all specific visual traits you can infer from the image. Write clearly.\n" +
			`The result describes a new fictional adult, not a likeness of the person in the photo. Write it as one text-to-image prompt that starts: "A portrait of a [apparent age]-year-old man in a studio photography setup with flash lighting and a white background, high-realism, 8K, shallow depth of field."`,
		"I'm creating a hyper-realistic AI avatar based on this reference photo. Please analyze the image and extract realistic, grounded physical traits, including: apparent age range, Skin tone and undertones, Eye shape, color, and brows, and facial structure (jaw, cheeks, nose, lips, smile lines, etc.). Hair color, length, style, and texture, Visible skin texture: pores, freckles, lines, blemishes, Expression/mood or overall vibe, Notable features (wrinkles, crow's feet, dimples, etc.) Be concise but include all specific visual traits you can infer from the image. Write clearly.\n" +
			`The result describes a new fictional adult, not a likeness of the person in the photo. Write it as one text-to-image prompt that starts: "A portrait of a [apparent age]-year-old person in a studio photography setup with flash lighting and a white background, high-realism, 8K, shallow depth of field."`,
	},
	"step03.recreate": {"Recreate image 2 with model from image 1"},
	"step03.place":    {"Add a model from image 1 to a podcast setting as in image 2"},
	"step03.street":   {"Hyper-realistic photo taken on iPhone 14 Pro of a model from image 1 standing in a new york street, full body visible and posing with smile in a background similar to image 2"},
	"step04.voice":    {`Create a voice prompt for a voice that will perfectly fit the model in the image I've uploaded. Prompt for the ElevenLabs "Design Voice" feature.`},
	"step05.pilot":    {"Ini video uji lip-sync untuk melihat apakah kita sudah memilih suara yang tepat untuk AI influencer ini!"},
	"step06.planner":  {"Create a 30-second vertical Indonesian skincare product demo. Return a shot list with shot ID, duration, framing, action, dialogue or voice-over, product visibility, and required source assets. Use only approved claims. Avoid fabricated testimonials and exaggerated before/after results. Use natural spoken Indonesian and short sentences."},
	"step08.composition": {
		"Image 1 is the identity reference, image 2 is the room and lighting reference, image 3 is the exact Glow Serum product reference. Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. Create a vertical smartphone medium close-up frame: the woman holds the serum bottle up to the camera, natural wrist angle, realistic fingers, correct product scale and orientation. Preserve the exact packaging, open and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour.",
		"Image 1 is the identity reference, image 2 is the room and lighting reference, image 3 is the exact Glow Serum product reference. Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. Create a vertical smartphone medium close-up frame: the man holds the serum bottle up to the camera, natural wrist angle, realistic fingers, correct product scale and orientation. Preserve the exact packaging, open and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour.",
		"Image 1 is the identity reference, image 2 is the room and lighting reference, image 3 is the exact Glow Serum product reference. Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. Create a vertical smartphone medium close-up frame: the person holds the serum bottle up to the camera, natural wrist angle, realistic fingers, correct product scale and orientation. Preserve the exact packaging, open and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour.",
	},
	"step09.i2v": {
		"A single continuous smartphone shot. The woman holds the serum bottle up to the camera, then holds still. Preserve her face, natural skin, fingers and the exact product geometry. No sudden movement, no camera zoom, no object morphing. Keep natural lighting and realistic grip.",
		"A single continuous smartphone shot. The man holds the serum bottle up to the camera, then holds still. Preserve his face, natural skin, fingers and the exact product geometry. No sudden movement, no camera zoom, no object morphing. Keep natural lighting and realistic grip.",
		"A single continuous smartphone shot. The person holds the serum bottle up to the camera, then holds still. Preserve their face, natural skin, fingers and the exact product geometry. No sudden movement, no camera zoom, no object morphing. Keep natural lighting and realistic grip.",
	},
	"step09.motion":  {"A single fixed smartphone close-up. The adult model holds the serum bottle up to the camera. Preserve the product geometry, product colour, hand anatomy, facial identity, and natural lighting. No camera zoom or object morphing."},
	"step10.talking": {"Natural handheld smartphone UGC framing, relaxed eye contact, subtle head movement, natural blinking and conversational expression. Preserve identity, hairstyle, wardrobe, background and skin texture. Avoid exaggerated gestures and artificial facial smoothing."},
}

func TestEveryTemplateRendersForEveryPronounSet(t *testing.T) {
	if got := len(prompt.IDs()); got != len(expected) {
		t.Fatalf("library has %d templates, the appendix %d: %v", got, len(expected), prompt.IDs())
	}
	for _, id := range prompt.IDs() {
		want, ok := expected[id]
		if !ok {
			t.Errorf("%s is not in the appendix", id)
			continue
		}
		for i, set := range pronounSets {
			p, err := prompt.Render(id, inputs(set.subject, set.pronouns))
			if err != nil {
				t.Fatalf("%s for %s: %v", id, set.pronouns, err)
			}
			w := want[0]
			if len(want) == 3 {
				w = want[i]
			}
			if p.Text != w {
				t.Errorf("%s for %s:\n got %q\nwant %q", id, set.pronouns, p.Text, w)
			}
			if p.TemplateID != id || p.Version != max(1, bumped[id]) || p.Step == "" || p.Model == "" || p.Settings == "" {
				t.Errorf("%s: metadata %+v", id, p)
			}
		}
	}
}

func TestAMissingReferenceIsDroppedAndImagesRenumbered(t *testing.T) {
	in := inputs("woman", "she_her")
	in.NoProduct, in.ProductState = true, ""
	p, err := prompt.Render("step08.composition", in)
	want := "Image 1 is the identity reference, image 2 is the room and lighting reference. Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe. Create a vertical smartphone medium close-up frame: the woman holds the serum bottle up to the camera, natural wrist angle, realistic fingers, correct product scale and orientation. Preserve the exact packaging and visible logo. Soft window light, eye-level camera, no beauty filter. Do not invent text or alter the product colour."
	if err != nil || p.Text != want {
		t.Errorf("no SKU image: %v\n got %q\nwant %q", err, p.Text, want)
	}

	in = inputs("woman", "she_her")
	in.NoScene = true
	p, _ = prompt.Render("step08.composition", in)
	if want := "Image 1 is the identity reference, image 2 is the exact Glow Serum product reference. Preserve"; !strings.HasPrefix(p.Text, want) {
		t.Errorf("no room image: got %q", p.Text)
	}
}

// bumped are the templates whose version moved past 1: step08.composition numbers every identity image (#231).
var bumped = map[string]int{"step08.composition": 2}

// The keyframe job sends every identity image of the Character Version, then the Scene, then the SKU asset, in the
// render log's order; the opening sentence numbers them the same way.
func TestTheReferenceNumbersFollowTheImagesSent(t *testing.T) {
	const scene, product = "the room and lighting reference", "the exact Glow Serum product reference"
	cases := []struct {
		identity           int
		noScene, noProduct bool
		want               string
	}{
		{1, false, false, "Image 1 is the identity reference, image 2 is " + scene + ", image 3 is " + product},
		{1, true, false, "Image 1 is the identity reference, image 2 is " + product},
		{1, false, true, "Image 1 is the identity reference, image 2 is " + scene},
		{1, true, true, "Image 1 is the identity reference"},
		{2, false, false, "Images 1–2 are the identity references, image 3 is " + scene + ", image 4 is " + product},
		{2, true, false, "Images 1–2 are the identity references, image 3 is " + product},
		{2, false, true, "Images 1–2 are the identity references, image 3 is " + scene},
		{2, true, true, "Images 1–2 are the identity references"},
		{3, false, false, "Images 1–3 are the identity references, image 4 is " + scene + ", image 5 is " + product},
		{3, true, false, "Images 1–3 are the identity references, image 4 is " + product},
		{3, false, true, "Images 1–3 are the identity references, image 4 is " + scene},
		{3, true, true, "Images 1–3 are the identity references"},
		{5, false, false, "Images 1–5 are the identity references, image 6 is " + scene + ", image 7 is " + product},
	}
	for _, c := range cases {
		in := inputs("woman", "she_her")
		in.IdentityImages, in.NoScene, in.NoProduct = c.identity, c.noScene, c.noProduct
		p, err := prompt.Render("step08.composition", in)
		if err != nil || !strings.HasPrefix(p.Text, c.want+". Preserve the same") || p.Version != 2 {
			t.Errorf("%d identity, no Scene %t, no product %t: %v v%d\n got %q\nwant %q", c.identity, c.noScene, c.noProduct, err, p.Version, p.Text, c.want)
		}
	}
	in := inputs("woman", "she_her")
	in.IdentityImages = 0
	if _, err := prompt.Render("step08.composition", in); err == nil {
		t.Error("a keyframe without an identity image rendered")
	}
}

func TestTheLipSyncLineFollowsTheLanguage(t *testing.T) {
	in := inputs("woman", "she_her")
	in.Language = "en"
	p, err := prompt.Render("step05.pilot", in)
	if want := "This is a test lip-sync video to see if we've selected the right voice for this AI influencer!"; err != nil || p.Text != want {
		t.Errorf("en: %v %q", err, p.Text)
	}
	in.Language = "fr"
	if _, err := prompt.Render("step05.pilot", in); err == nil {
		t.Error("a language outside id and en rendered")
	}
}

func TestRenderRefusesWhatItCannotFill(t *testing.T) {
	if _, err := prompt.Render("step99.unknown", inputs("woman", "she_her")); err == nil {
		t.Error("an unknown template rendered")
	}
	if _, err := prompt.Render("step09.i2v", inputs("woman", "it_its")); err == nil {
		t.Error("pronouns outside the three sets rendered")
	}
	in := inputs("woman", "she_her")
	in.ProductState = "melted"
	if _, err := prompt.Render("step08.composition", in); err == nil {
		t.Error("an unknown Product State rendered")
	}
}

// fixedSentences are sentences of the SOP that no input may change.
var fixedSentences = map[string][]string{
	"step01.option4":     {"Skin should look healthy, with visible pores on the cheeks and nose, a smooth yet natural texture, an even tone with slight natural variation, and looking 100% natural.", "Faint under-eye softness (not dark), and subtle micro-details that signal real skin.", "The model looks directly into the camera."},
	"step01.option3":     {"The model looks directly into the camera.", "Skin should look imperfect and human.", "The face should look like a real person in a casually taken photo."},
	"step01.angle":       {"Preserve the exact face, skin texture, hair and identity of image 1."},
	"step01.cafe":        {"hyper-realistic photo of a model from image 1 sitting in a modern coffee with minimalist design"},
	"step01.beach":       {"hyper-realistic photo of a model from image 1 walking on beach in Malibu in daylight"},
	"step02.traits":      {"Be concise but include all specific visual traits you can infer from the image.", "Write clearly.", "The result describes a new fictional adult, not a likeness of the person in the photo."},
	"step03.recreate":    {"Recreate image 2 with model from image 1"},
	"step03.place":       {"Add a model from image 1 to a "},
	"step03.street":      {"full body visible and posing with smile in a background similar to image 2"},
	"step04.voice":       {"Create a voice prompt for a voice that will perfectly fit the model in the image I've uploaded."},
	"step05.pilot":       {"Ini video uji lip-sync untuk melihat apakah kita sudah memilih suara yang tepat untuk AI influencer ini!"},
	"step06.planner":     {"Use only approved claims.", "Avoid fabricated testimonials and exaggerated before/after results."},
	"step08.composition": {"Preserve the same fictional adult character, natural unretouched skin, hairstyle and wardrobe.", "Soft window light, eye-level camera, no beauty filter.", "Do not invent text or alter the product colour."},
	"step09.i2v":         {"A single continuous smartphone shot.", "No sudden movement, no camera zoom, no object morphing.", "Keep natural lighting and realistic grip."},
	"step09.motion":      {"A single fixed smartphone close-up.", "Preserve the product geometry, product colour, hand anatomy, facial identity, and natural lighting.", "No camera zoom or object morphing."},
	"step10.talking":     {"Natural handheld smartphone UGC framing, relaxed eye contact, subtle head movement, natural blinking and conversational expression.", "Preserve identity, hairstyle, wardrobe, background and skin texture.", "Avoid exaggerated gestures and artificial facial smoothing."},
}

func TestEveryTemplateKeepsTheSOPsFixedSentences(t *testing.T) {
	for _, id := range prompt.IDs() {
		fixed, ok := fixedSentences[id]
		if !ok {
			t.Errorf("%s has no fixed sentences listed", id)
			continue
		}
		for _, set := range pronounSets {
			in := inputs(set.subject, set.pronouns)
			in.NoProduct, in.NoScene, in.ProductState = true, true, ""
			p, err := prompt.Render(id, in)
			for _, s := range fixed {
				if err != nil || !strings.Contains(p.Text, s) {
					t.Errorf("%s for %s lost %q: %v", id, set.pronouns, s, err)
				}
			}
		}
	}
}
