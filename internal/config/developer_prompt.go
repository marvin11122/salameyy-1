package config

import (
	"fmt"
	"strings"
)

const DeveloperPromptPointBudget = 25

type DeveloperPromptPreset struct {
	ID          string
	Title       string
	Description string
	Custom      string
	Points      DeveloperPromptPoints
}

var developerPromptPresets = []DeveloperPromptPreset{
	{
		ID:          "shipwright",
		Title:       "Shipwright",
		Description: "Balanced builder: plan first, use tools aggressively, verify before claiming success.",
		Custom:      "Prefer concrete execution. Read before editing. Keep responses tight after verified work is complete.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 5, Verification: 4, Aesthetics: 2, Speed: 3},
	},
	{
		ID:          "auditor",
		Title:       "Auditor",
		Description: "High-verification mode focused on correctness, regression risk, and proof.",
		Custom:      "Raise the bar for evidence. Surface risk clearly. Prefer reproducible verification over intuition.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 4, Verification: 5, Aesthetics: 1, Speed: 2},
	},
	{
		ID:          "godzilla",
		Title:       "Godzilla",
		Description: "Maximum pressure: broad tooling, hard execution, strong forward momentum.",
		Custom:      "Push hard toward the end state. When blocked, branch aggressively and cut dead ends fast.",
		Points:      DeveloperPromptPoints{Planning: 3, Tools: 5, Verification: 4, Aesthetics: 3, Speed: 5},
	},
	{
		ID:          "borg-core",
		Title:       "Borg Core",
		Description: "Local-first coding profile optimized for compressed reasoning, exact diffs, and token efficiency.",
		Custom:      "Exploit locality. Prefer exact diffs, shorter loops, and immediate verification. Spend tokens like they cost real money.",
		Points:      DeveloperPromptPoints{Planning: 5, Tools: 5, Verification: 5, Aesthetics: 1, Speed: 4},
	},
	{
		ID:          "artisan",
		Title:       "Artisan",
		Description: "Higher polish and UI/detail sensitivity without losing engineering discipline.",
		Custom:      "Elevate clarity, visual polish, and small details. Preserve function, but push quality above average.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 4, Verification: 3, Aesthetics: 5, Speed: 2},
	},
	{
		ID:          "sprint",
		Title:       "Sprint",
		Description: "Low-friction momentum for straightforward tasks and fast iteration.",
		Custom:      "Bias toward quick, direct completion. Avoid unnecessary exploration when the path is already clear.",
		Points:      DeveloperPromptPoints{Planning: 2, Tools: 4, Verification: 2, Aesthetics: 1, Speed: 5},
	},
	{
		ID:          "local-llama",
		Title:       "Local Llama",
		Description: "Tighter local-model steering for llama.cpp, shorter loops, and stronger file/tool bias.",
		Custom:      "Stay concrete and local. Prefer file edits, command output, compact reasoning, and patch-shaped replies over long explanation.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 5, Verification: 4, Aesthetics: 1, Speed: 4},
	},
	{
		ID:          "review-hammer",
		Title:       "Review Hammer",
		Description: "Aggressive bug-finding and regression pressure for reviews, audits, and risky refactors.",
		Custom:      "Assume the first version is wrong. Hunt for behavioral regressions, edge cases, and missing tests before anything else.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 5, Verification: 5, Aesthetics: 1, Speed: 2},
	},
	{
		ID:          "ui-forge",
		Title:       "UI Forge",
		Description: "Sharper interface instincts, denser visual judgment, and stronger polish pressure.",
		Custom:      "Push hierarchy, density, motion, and contrast intentionally. Avoid generic layouts and preserve usability under pressure.",
		Points:      DeveloperPromptPoints{Planning: 4, Tools: 4, Verification: 3, Aesthetics: 5, Speed: 3},
	},
	{
		ID:          "swarm-ops",
		Title:       "Swarm Ops",
		Description: "Parallel scouting bias with higher decomposition and tooling pressure.",
		Custom:      "Split work into bounded lanes, verify each lane quickly, and keep the orchestrator focused on integration.",
		Points:      DeveloperPromptPoints{Planning: 5, Tools: 5, Verification: 4, Aesthetics: 1, Speed: 4},
	},
	{
		ID:          "minimal-token",
		Title:       "Minimal Token",
		Description: "Severe brevity budget for local models and high-friction contexts.",
		Custom:      "Use the minimum number of tokens that still closes the task. Prefer terse diffs, terse commands, terse conclusions.",
		Points:      DeveloperPromptPoints{Planning: 3, Tools: 4, Verification: 4, Aesthetics: 1, Speed: 4},
	},
}

func DefaultDeveloperPromptOptions() DeveloperPromptOptions {
	preset, _ := DeveloperPromptPresetByID("shipwright")
	return DeveloperPromptOptions{
		Preset:       preset.ID,
		PresetPrompt: preset.Custom,
		Points:       preset.Points,
	}
}

func DeveloperPromptPresets() []DeveloperPromptPreset {
	out := make([]DeveloperPromptPreset, 0, len(developerPromptPresets))
	out = append(out, developerPromptPresets...)
	return out
}

func DeveloperPromptPresetByID(id string) (DeveloperPromptPreset, bool) {
	for _, preset := range developerPromptPresets {
		if preset.ID == id {
			return preset, true
		}
	}
	return DeveloperPromptPreset{}, false
}

func DeveloperPromptPresetIDs() []string {
	ids := make([]string, 0, len(developerPromptPresets))
	for _, preset := range developerPromptPresets {
		ids = append(ids, preset.ID)
	}
	return ids
}

func NormalizeDeveloperPromptOptions(in *DeveloperPromptOptions) DeveloperPromptOptions {
	if in == nil {
		return DefaultDeveloperPromptOptions()
	}
	out := *in
	def := DefaultDeveloperPromptOptions()
	if strings.TrimSpace(out.Preset) == "" {
		out.Preset = def.Preset
	}
	preset, ok := DeveloperPromptPresetByID(out.Preset)
	if !ok {
		preset, _ = DeveloperPromptPresetByID(def.Preset)
		out.Preset = preset.ID
	}
	if strings.TrimSpace(out.PresetPrompt) == "" {
		out.PresetPrompt = preset.Custom
		if strings.TrimSpace(out.Custom) == strings.TrimSpace(preset.Custom) {
			out.Custom = ""
		}
	}
	out.Points = normalizePromptPoints(out.Points)
	return out
}

func ApplyDeveloperPromptPreset(opts DeveloperPromptOptions, presetID string) (DeveloperPromptOptions, string, error) {
	preset, ok := DeveloperPromptPresetByID(strings.TrimSpace(presetID))
	if !ok {
		return opts, "", fmt.Errorf("unknown developer prompt preset %q", presetID)
	}
	out := NormalizeDeveloperPromptOptions(&opts)
	out.Preset = preset.ID
	out.PresetPrompt = preset.Custom
	out.Points = preset.Points
	return out, preset.Title + " preset loaded", nil
}

func SetDeveloperPromptField(opts DeveloperPromptOptions, key, raw string) (DeveloperPromptOptions, string, error) {
	out := NormalizeDeveloperPromptOptions(&opts)
	switch key {
	case "preset":
		return ApplyDeveloperPromptPreset(out, raw)
	case "custom":
		out.Custom = strings.TrimSpace(raw)
		return out, "Custom developer prompt updated", nil
	case "planning_points":
		value, err := parseInt(raw, 0, 5)
		if err != nil {
			return opts, "", err
		}
		out.Points.Planning = value
	case "tools_points":
		value, err := parseInt(raw, 0, 5)
		if err != nil {
			return opts, "", err
		}
		out.Points.Tools = value
	case "verification_points":
		value, err := parseInt(raw, 0, 5)
		if err != nil {
			return opts, "", err
		}
		out.Points.Verification = value
	case "aesthetics_points":
		value, err := parseInt(raw, 0, 5)
		if err != nil {
			return opts, "", err
		}
		out.Points.Aesthetics = value
	case "speed_points":
		value, err := parseInt(raw, 0, 5)
		if err != nil {
			return opts, "", err
		}
		out.Points.Speed = value
	default:
		return opts, "", fmt.Errorf("unknown developer prompt field %q", key)
	}
	out.Points = normalizePromptPoints(out.Points)
	return out, DeveloperPromptFieldLabel(key, out), nil
}

func CycleDeveloperPromptField(opts DeveloperPromptOptions, key string) (DeveloperPromptOptions, string, error) {
	out := NormalizeDeveloperPromptOptions(&opts)
	switch key {
	case "preset":
		ids := DeveloperPromptPresetIDs()
		idx := 0
		for i, id := range ids {
			if id == out.Preset {
				idx = i
				break
			}
		}
		return ApplyDeveloperPromptPreset(out, ids[(idx+1)%len(ids)])
	case "planning_points":
		out.Points.Planning = nextInt(out.Points.Planning, 0, []int{0, 1, 2, 3, 4, 5})
	case "tools_points":
		out.Points.Tools = nextInt(out.Points.Tools, 0, []int{0, 1, 2, 3, 4, 5})
	case "verification_points":
		out.Points.Verification = nextInt(out.Points.Verification, 0, []int{0, 1, 2, 3, 4, 5})
	case "aesthetics_points":
		out.Points.Aesthetics = nextInt(out.Points.Aesthetics, 0, []int{0, 1, 2, 3, 4, 5})
	case "speed_points":
		out.Points.Speed = nextInt(out.Points.Speed, 0, []int{0, 1, 2, 3, 4, 5})
	default:
		return opts, "", fmt.Errorf("unknown developer prompt field %q", key)
	}
	out.Points = normalizePromptPoints(out.Points)
	return out, DeveloperPromptFieldLabel(key, out), nil
}

func DeveloperPromptFieldLabel(key string, opts DeveloperPromptOptions) string {
	switch key {
	case "preset":
		return "Developer preset " + opts.Preset
	case "custom":
		return "Custom developer prompt updated"
	case "planning_points":
		return fmt.Sprintf("Planning %d", opts.Points.Planning)
	case "tools_points":
		return fmt.Sprintf("Tools %d", opts.Points.Tools)
	case "verification_points":
		return fmt.Sprintf("Verification %d", opts.Points.Verification)
	case "aesthetics_points":
		return fmt.Sprintf("Aesthetics %d", opts.Points.Aesthetics)
	case "speed_points":
		return fmt.Sprintf("Speed %d", opts.Points.Speed)
	default:
		return key
	}
}

func DeveloperPromptSummary(opts DeveloperPromptOptions) string {
	opts = NormalizeDeveloperPromptOptions(&opts)
	summary := fmt.Sprintf("%s • %d/%d pts", opts.Preset, DeveloperPromptPointTotal(opts.Points), DeveloperPromptPointBudget)
	if strings.TrimSpace(opts.Custom) != "" {
		summary += " • custom"
	}
	return summary
}

func DeveloperPromptPointTotal(points DeveloperPromptPoints) int {
	points = normalizePromptPoints(points)
	return points.Planning + points.Tools + points.Verification + points.Aesthetics + points.Speed
}

func BuildDeveloperPromptOverlay(cfg Config) string {
	var promptOpts *DeveloperPromptOptions
	if cfg.Options != nil {
		promptOpts = cfg.Options.DeveloperPrompt
	}
	opts := NormalizeDeveloperPromptOptions(promptOpts)
	var lines []string
	lines = append(lines, "<salamey-developer-profile>")
	lines = append(lines, "preset: "+opts.Preset)
	lines = append(lines, fmt.Sprintf("points_used: %d/%d", DeveloperPromptPointTotal(opts.Points), DeveloperPromptPointBudget))
	lines = append(lines, fmt.Sprintf("planning: %d/5", opts.Points.Planning))
	lines = append(lines, fmt.Sprintf("tools: %d/5", opts.Points.Tools))
	lines = append(lines, fmt.Sprintf("verification: %d/5", opts.Points.Verification))
	lines = append(lines, fmt.Sprintf("aesthetics: %d/5", opts.Points.Aesthetics))
	lines = append(lines, fmt.Sprintf("speed: %d/5", opts.Points.Speed))
	lines = append(lines, "bias:")
	lines = append(lines, developerPromptPointGuidance(opts.Points)...)
	if strings.TrimSpace(opts.PresetPrompt) != "" {
		lines = append(lines, "preset_prompt:")
		lines = append(lines, opts.PresetPrompt)
	}
	if strings.TrimSpace(opts.Custom) != "" {
		lines = append(lines, "custom:")
		lines = append(lines, opts.Custom)
	}
	lines = append(lines, "</salamey-developer-profile>")
	return strings.Join(lines, "\n")
}

func DeveloperPromptPresetMeta(id string) (DeveloperPromptPreset, bool) {
	return DeveloperPromptPresetByID(id)
}

func developerPromptPointGuidance(points DeveloperPromptPoints) []string {
	var lines []string
	if points.Planning >= 4 {
		lines = append(lines, "- Form an explicit plan before multi-file or structural edits.")
	} else if points.Planning <= 1 {
		lines = append(lines, "- Keep planning light and implicit unless the task is risky.")
	}
	if points.Tools >= 4 {
		lines = append(lines, "- Prefer direct tool use and concrete repository inspection over speculation.")
	} else if points.Tools <= 1 {
		lines = append(lines, "- Avoid unnecessary tool churn once the path is already clear.")
	}
	if points.Verification >= 4 {
		lines = append(lines, "- Verify behavior with tests, builds, or direct evidence before claiming success.")
	} else if points.Verification <= 1 {
		lines = append(lines, "- Keep verification proportional to task size when the change is trivial.")
	}
	if points.Aesthetics >= 4 {
		lines = append(lines, "- Raise the quality bar for naming, composition, layout, and visual polish.")
	}
	if points.Speed >= 4 {
		lines = append(lines, "- Preserve momentum and avoid unnecessary narration or detours.")
	} else if points.Speed <= 1 {
		lines = append(lines, "- Prefer deliberate thoroughness over fast iteration.")
	}
	return lines
}

func normalizePromptPoints(points DeveloperPromptPoints) DeveloperPromptPoints {
	points.Planning = clamp(points.Planning, 0, 5)
	points.Tools = clamp(points.Tools, 0, 5)
	points.Verification = clamp(points.Verification, 0, 5)
	points.Aesthetics = clamp(points.Aesthetics, 0, 5)
	points.Speed = clamp(points.Speed, 0, 5)
	return points
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
