package preset

import (
	"encoding/json"
	"strings"

	openai "github.com/sashabaranov/go-openai"
)

// PresetID identifies a debate preset.
type PresetID string

const (
	Strategy   PresetID = "strategy"
	Creative   PresetID = "creative"
	Lifestyle  PresetID = "lifestyle"
	Polymarket PresetID = "polymarket"
)

// Persona describes a model's role within a preset.
type Persona struct {
	Archetype   string
	Description string
}

// Preset holds every prompt template, persona, and configuration for a debate mode.
type Preset struct {
	ID          PresetID
	Name        string
	Description string

	RoundNames           map[int]string
	SpeakingOrderByRound [][]string

	Personas            map[string]Persona
	ResearchAssignments map[string]string

	InfraBlock string
	ToolsBlock string

	// System prompt templates per round - fmt.Sprintf format strings
	// R0: %s=modelName, %s=archetype, %s=assignment, %s=setupBlock, %s=personaBlock
	// R1: %s=modelName, %s=archetype, %s=priorContext, %s=setupBlock, %s=personaBlock, %s=researchDossier
	// R2-R3: %s=modelName, %s=archetype, %s=setupBlock, %s=personaBlock
	// R4: %s=modelName, %s=archetype, %s=setupBlock, %s=personaBlock
	// R5: %s=modelName, %s=archetype, %s=setupBlock, %s=personaBlock
	SystemR0 string
	SystemR1 string
	SystemR2 string
	SystemR3 string
	SystemR4 string
	SystemR5 string

	// User prompt templates
	UserR0      string // %s=assignment
	UserR1      string // no format args
	UserR1Prior string // %s=priorPitches
	UserR2      string // %s=priorRound
	UserR3      string // %s=priorRound
	UserR4      string // %s=priorDebate
	UserR5      string // %s=synthesis, %s=priorVotes

	SummarySystem   string
	PerModelSummary string
	AutoModSystem   string
	DiscoverySystem string // %s = infra block

	VerdictTitle          string
	VerdictSynthesisLabel string
	VerdictVoteLabel      string

	// Optional: preset-specific tools for debate rounds (appended to DebateTools).
	ExtraDebateToolDefs    []openai.Tool
	ExtraDebateToolHandler func(name string, args json.RawMessage) (string, error)

	// Optional: preset-specific tools for topic intake phase (appended to DiscoveryTools).
	ExtraDiscoveryToolDefs    []openai.Tool
	ExtraDiscoveryToolHandler func(name string, args json.RawMessage) (string, error)
}

// ─── Registry ────────────────────────────────────────────────

var registry = map[PresetID]*Preset{}

// Register adds a preset to the global registry.
func Register(p *Preset) { registry[p.ID] = p }

// Get returns a preset by ID, or nil if not found.
func Get(id PresetID) *Preset {
	if p, ok := registry[id]; ok {
		return p
	}
	return nil
}

// All returns every registered preset in canonical order.
func All() []*Preset {
	order := []PresetID{Strategy, Creative, Lifestyle, Polymarket}
	var out []*Preset
	for _, id := range order {
		if p, ok := registry[id]; ok {
			out = append(out, p)
		}
	}
	return out
}

// ─── DebateStructure interface ────────────────────────────────
// Preset implements engine.DebateStructure so it can be used directly
// as the Format's round-level configuration.

// RoundCount returns the total number of rounds in this preset.
func (p *Preset) RoundCount() int { return len(p.SpeakingOrderByRound) }

// RoundName returns the display name for a round.
func (p *Preset) RoundName(round int) string {
	if n, ok := p.RoundNames[round]; ok {
		return n
	}
	return "UNKNOWN"
}

// SpeakingOrder returns the ordered list of model keys for a round.
func (p *Preset) SpeakingOrder(round int) []string {
	if round >= 0 && round < len(p.SpeakingOrderByRound) {
		return p.SpeakingOrderByRound[round]
	}
	return nil
}

// MaxTokens returns the max tokens for a model call in the given round.
func (p *Preset) MaxTokens(round int) int {
	if round == p.RoundCount()-1 {
		return 4000 // final vote round
	}
	return 16000
}

// UseTools returns whether tools should be enabled for the given round.
func (p *Preset) UseTools(round int) bool {
	// Tools enabled for all rounds except the final vote.
	return round >= 0 && round < p.RoundCount()-1
}

// ─── Preset helpers ──────────────────────────────────────────

// GetPersonaBlock builds the persona block for a model from the preset.
func (p *Preset) GetPersonaBlock(modelKey string) string {
	persona, ok := p.Personas[modelKey]
	if !ok {
		return ""
	}
	return "YOUR ROLE: " + strings.ToUpper(persona.Archetype) + "\n" + persona.Description
}

// GetArchetype returns the archetype name for a model.
func (p *Preset) GetArchetype(modelKey string) string {
	if persona, ok := p.Personas[modelKey]; ok {
		return persona.Archetype
	}
	return "Analyst"
}

// GetResearchAssignment returns the R0 assignment for a model.
func (p *Preset) GetResearchAssignment(modelKey string) string {
	if a, ok := p.ResearchAssignments[modelKey]; ok {
		return a
	}
	return "GENERAL RESEARCH"
}
