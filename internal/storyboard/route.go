package storyboard

import "strings"

// Production Routes (ADR 0002). Motion Transfer needs a licensed motion reference, so it is never suggested.
const (
	RouteFullAI         = "full_ai"
	RouteHybrid         = "hybrid"
	RouteRealFootage    = "real_footage"
	RouteMotionTransfer = "motion_transfer"
)

var routes = []string{RouteFullAI, RouteHybrid, RouteRealFootage, RouteMotionTransfer}

// Words of an action, in Indonesian and English, that mark how risky it is for a generative model (Workflow V2
// Step 09, Appendix C). Matching is a plain substring test on the lower-cased action.
var (
	// High: a hand touching the product, product applied to skin or lips, a colour or shade proof, a readable logo or label.
	highRisk = []string{"tangan", "pegang", "genggam", "oles", "bibir", "swatch", "warna", "logo", "label", "hand", "hold", "apply", "applying", "lip", "shade", "colour", "color"}
	// Medium: the product moves, but nothing touches skin and nothing has to read exactly.
	mediumRisk = []string{"tuang", "semprot", "putar", "tetes", "pour", "spray", "rotate", "twist", "drip"}
)

// SuggestRoute proposes a Production Route from the risk of the Shot's action: high-risk contact goes to Real
// Footage, moving product to Hybrid, and everything else (a presenter talking, a still product) to Full-AI. It
// only suggests; an Editor may choose any route.
func SuggestRoute(action string) string {
	a := strings.ToLower(action)
	switch {
	case containsAny(a, highRisk):
		return RouteRealFootage
	case containsAny(a, mediumRisk):
		return RouteHybrid
	}
	return RouteFullAI
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
