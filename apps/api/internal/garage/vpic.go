package garage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// VINDecoder resolves a VIN through the NHTSA vPIC service.
//
// vPIC is free and unauthenticated, which is why the plan (§03) picks it over a
// commercial decoder. It is also frequently slow and occasionally down, so every
// call is bounded and a failure degrades to "fill the fields in yourself" rather
// than blocking vehicle creation.
type VINDecoder struct {
	baseURL string
	client  *http.Client
}

func NewVINDecoder(baseURL string) *VINDecoder {
	return &VINDecoder{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		client:  &http.Client{Timeout: 8 * time.Second},
	}
}

// VINDecodeResult is the subset of vPIC's ~140 fields worth prefilling a form
// with.
type VINDecodeResult struct {
	VIN         string `json:"vin"`
	Make        string `json:"make"`
	Model       string `json:"model"`
	ModelYear   *int32 `json:"model_year"`
	Trim        string `json:"trim"`
	Engine      string `json:"engine"`
	BodyStyle   string `json:"body_style"`
	// Suggested, not authoritative: the owner may override it, and a project car
	// with a swapped engine usually will.
	PlatformKey string `json:"platform_key"`
	// The complete vPIC payload, cached on the vehicle so the call is made once.
	Raw json.RawMessage `json:"-"`
}

func (d *VINDecoder) Decode(ctx context.Context, vin string) (*VINDecodeResult, error) {
	vin = NormalizeVIN(vin)
	if err := ValidateVIN(vin); err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/DecodeVinValues/%s?format=json", d.baseURL, vin)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build vpic request: %w", err)
	}

	resp, err := d.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call vpic: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vpic returned %s", resp.Status)
	}

	var payload struct {
		Results []map[string]any `json:"Results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode vpic response: %w", err)
	}
	if len(payload.Results) == 0 {
		return nil, fmt.Errorf("vpic returned no results")
	}

	fields := payload.Results[0]
	raw, _ := json.Marshal(fields)

	result := &VINDecodeResult{
		VIN:       vin,
		Make:      titleCase(str(fields, "Make")),
		Model:     titleCase(str(fields, "Model")),
		Trim:      str(fields, "Trim"),
		BodyStyle: str(fields, "BodyClass"),
		Engine:    buildEngineLabel(fields),
		Raw:       raw,
	}
	if year, err := strconv.Atoi(str(fields, "ModelYear")); err == nil && year > 1885 {
		y := int32(year)
		result.ModelYear = &y
	}
	result.PlatformKey = SuggestPlatformKey(result.Make, result.Model, result.ModelYear)

	return result, nil
}

// buildEngineLabel assembles a human label like "3.0L I6 300hp" from whichever
// vPIC engine fields are populated for this VIN — coverage varies a lot by make.
func buildEngineLabel(fields map[string]any) string {
	var parts []string
	if displacement := str(fields, "DisplacementL"); displacement != "" {
		if litres, err := strconv.ParseFloat(displacement, 64); err == nil {
			parts = append(parts, fmt.Sprintf("%.1fL", litres))
		}
	}
	if config := str(fields, "EngineConfiguration"); config != "" {
		if cylinders := str(fields, "EngineCylinders"); cylinders != "" {
			parts = append(parts, abbreviateConfiguration(config)+cylinders)
		} else {
			parts = append(parts, config)
		}
	} else if cylinders := str(fields, "EngineCylinders"); cylinders != "" {
		parts = append(parts, cylinders+"-cyl")
	}
	if hp := str(fields, "EngineHP"); hp != "" {
		parts = append(parts, hp+"hp")
	}
	return strings.Join(parts, " ")
}

func abbreviateConfiguration(config string) string {
	switch {
	case strings.Contains(strings.ToLower(config), "in-line"),
		strings.Contains(strings.ToLower(config), "inline"):
		return "I"
	case strings.Contains(strings.ToLower(config), "v-shaped"):
		return "V"
	case strings.Contains(strings.ToLower(config), "flat"),
		strings.Contains(strings.ToLower(config), "boxer"):
		return "H"
	default:
		return ""
	}
}

func str(fields map[string]any, key string) string {
	v, _ := fields[key].(string)
	v = strings.TrimSpace(v)
	// vPIC uses these as "unknown" rather than omitting the field.
	if v == "Not Applicable" || v == "Not Available" {
		return ""
	}
	return v
}

func titleCase(s string) string {
	if s == "" {
		return ""
	}
	words := strings.Fields(strings.ToLower(s))
	for i, word := range words {
		runes := []rune(word)
		runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}
