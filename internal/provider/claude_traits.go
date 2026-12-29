package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// TraitRequest is one Step 02 trait extraction: the filled Prompt Template and the licensed reference photo it reads.
type TraitRequest struct {
	Prompt      string
	Image       []byte
	ContentType string // image/png or image/jpeg
}

// Traits is the physical description Step 02 wrote, with what the call cost. A paid answer without one has an empty
// Description, for the caller to refuse.
type Traits struct {
	Description string
	CostMicros  int64 // reported by the Provider
}

var traitsSchema = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"description"},
	"properties": map[string]any{"description": map[string]any{"type": "string"}}}

// EstimateTraitsMicros is a ceiling: the photo at its scaled-down size, and the answer priced at max_tokens.
func (c *Claude) EstimateTraitsMicros(r TraitRequest) int64 {
	return int64(len(r.Prompt)+claudeTokensPerFrame)*claudeInputMicrosPerToken + claudeMaxTokens*claudeOutputMicrosPerToken
}

// ExtractTraits sends the photo, then the Step 02 prompt, and returns the physical description Claude wrote.
func (c *Claude) ExtractTraits(ctx context.Context, r TraitRequest) (Traits, error) {
	if est := c.EstimateTraitsMicros(r); c.MaxCallMicros > 0 && est > c.MaxCallMicros {
		return Traits{}, fmt.Errorf("%w: estimate US$%.4f is above PROVIDER_MAX_CALL_USD US$%.4f: nothing was sent to Anthropic",
			ErrCostCeiling, float64(est)/1e6, float64(c.MaxCallMicros)/1e6)
	}
	content := []map[string]any{
		{"type": "image", "source": map[string]any{"type": "base64", "media_type": r.ContentType, "data": base64.StdEncoding.EncodeToString(r.Image)}},
		{"type": "text", "text": r.Prompt},
	}
	answer, cost, err := c.Message(ctx, content, traitsSchema)
	if err != nil {
		return Traits{CostMicros: cost}, err
	}
	var a struct {
		Description string `json:"description"`
	}
	_ = json.Unmarshal(answer, &a) // an answer without a description stays empty
	return Traits{Description: strings.TrimSpace(a.Description), CostMicros: cost}, nil
}
