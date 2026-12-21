package provider

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Live is the opt-in of ADR-0015, read from the environment by cmd/worker and cmd/api. Off, the default, means fakes
// everywhere. On means every step with a live adapter calls its vendor, and a key it needs that is missing is an error,
// never a fake.
type Live struct {
	On bool
	// MaxCallMicros is PROVIDER_MAX_CALL_USD (default 5): one call whose estimate is above it is refused before it is
	// sent. It guards against misconfiguration; it is not a budget (ADR-0013).
	MaxCallMicros int64
	Stills        *OpenAI
	Voice         *ElevenLabs
	Talking       *HeyGen
	Actions       *Fal
	Planner       *Claude // the AI storyboard draft, which cmd/api calls, and Automated QC (ClaudeQC) in cmd/worker
}

// LiveFromEnv reads PROVIDERS_LIVE and, when it is true, the key and price assumption of every live adapter. httpc is
// the adapters' client.
func LiveFromEnv(getenv func(string) string, httpc *http.Client) (Live, error) {
	on, err := strconv.ParseBool(cmp.Or(getenv("PROVIDERS_LIVE"), "false"))
	if err != nil {
		return Live{}, errors.New("PROVIDERS_LIVE must be true or false")
	}
	if !on {
		return Live{}, nil
	}
	var missing []string
	key := func(k string) string {
		if getenv(k) == "" {
			missing = append(missing, k)
		}
		return getenv(k)
	}
	l := Live{On: true, Stills: &OpenAI{APIKey: key("OPENAI_API_KEY"), HTTP: httpc}, Voice: &ElevenLabs{APIKey: key("ELEVENLABS_API_KEY"), HTTP: httpc}, Talking: &HeyGen{APIKey: key("HEYGEN_API_KEY"), HTTP: httpc},
		Actions: &Fal{APIKey: key("FAL_KEY"), HTTP: httpc}, Planner: &Claude{APIKey: key("ANTHROPIC_API_KEY"), HTTP: httpc}}
	if len(missing) > 0 {
		return Live{}, fmt.Errorf("PROVIDERS_LIVE=true needs %s; set it, or unset PROVIDERS_LIVE to use fakes", strings.Join(missing, " and "))
	}
	var errs [4]error
	l.MaxCallMicros, errs[0] = usdMicros(getenv, "PROVIDER_MAX_CALL_USD", "5")
	l.Voice.MicrosPerKChars, errs[1] = usdMicros(getenv, "ELEVENLABS_USD_PER_1K_CHARS", "")
	l.Talking.MicrosPerSecond, errs[2] = usdMicros(getenv, "HEYGEN_USD_PER_SECOND", "")
	l.Actions.MicrosPerSecond, errs[3] = usdMicros(getenv, "FAL_USD_PER_SECOND", "")
	if err := errors.Join(errs[:]...); err != nil {
		return Live{}, err
	}
	l.Planner.MaxCallMicros, l.Voice.MaxCallMicros = l.MaxCallMicros, l.MaxCallMicros
	return l, nil
}

// usdMicros reads a positive USD amount; a price assumption has no default, because it drives the estimate the ceiling
// is checked against.
func usdMicros(getenv func(string) string, k, def string) (int64, error) {
	v, err := strconv.ParseFloat(cmp.Or(getenv(k), def), 64)
	if err != nil || !(v > 0) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s must be a positive USD amount with PROVIDERS_LIVE=true", k)
	}
	return int64(math.Round(v * 1e6)), nil
}
