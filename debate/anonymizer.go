package debate

import (
	"math/rand"
	"strconv"
	"strings"
)

var codenames = []string{
	"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "Eta", "Theta", "Iota", "Kappa",
	"Lambda", "Mu", "Nu", "Xi", "Omicron", "Pi",
}

// Anonymizer maps model names to codenames for the session.
// Rand is optional; when non-nil it is used for deterministic shuffling (e.g. in tests).
type Anonymizer struct {
	Rand       *rand.Rand
	MasterMap  map[string]string
	ReverseMap map[string]string
}

// NewAnonymizer creates a new Anonymizer with empty maps.
func NewAnonymizer() *Anonymizer {
	return &Anonymizer{
		MasterMap:  make(map[string]string),
		ReverseMap: make(map[string]string),
	}
}

// Assign assigns codenames to the given model names.
func (a *Anonymizer) Assign(modelNames []string) {
	n := len(modelNames)
	names := make([]string, n)
	for i := 0; i < n; i++ {
		names[i] = codenames[i%len(codenames)]
	}
	if n > len(codenames) {
		seen := make(map[string]int)
		for i, c := range names {
			seen[c]++
			if seen[c] > 1 {
				names[i] = c + " (" + strconv.Itoa(seen[c]) + ")"
			}
		}
	}
	if a.Rand != nil {
		a.Rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	} else {
		rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	}
	a.MasterMap = make(map[string]string)
	a.ReverseMap = make(map[string]string)
	for i, real := range modelNames {
		if i < len(names) {
			a.MasterMap[real] = names[i]
			a.ReverseMap[names[i]] = real
		}
	}
}

// GetCodename returns the codename for a real model name.
func (a *Anonymizer) GetCodename(realName string) string {
	if c, ok := a.MasterMap[realName]; ok {
		return c
	}
	return realName
}

// DeanonymizeText replaces codenames with real model names in text.
func (a *Anonymizer) DeanonymizeText(text string) string {
	for code, real := range a.ReverseMap {
		text = strings.ReplaceAll(text, "Proposal "+code, strings.ToUpper(real))
		text = strings.ReplaceAll(text, "proposal "+code, strings.ToUpper(real))
		text = strings.ReplaceAll(text, code+"'s", strings.ToUpper(real)+"'s")
	}
	return text
}

// FormatAnonymous formats results with codenames; excludeSelf marks that model's proposal as "(YOUR PROPOSAL)".
func (a *Anonymizer) FormatAnonymous(results map[string]string, excludeSelf string) string {
	var parts []string
	for name, text := range results {
		code := a.GetCodename(name)
		label := "Proposal " + code
		if name == excludeSelf {
			label += " (YOUR PROPOSAL)"
		}
		parts = append(parts, "---\n### "+label+"\n"+text)
	}
	return strings.Join(parts, "\n")
}

// GetMappingText returns a human-readable mapping of codenames to real names.
func (a *Anonymizer) GetMappingText() string {
	var lines []string
	lines = append(lines, "# Anonymization Mapping")
	for real, code := range a.MasterMap {
		lines = append(lines, "- Proposal "+code+" = **"+strings.ToUpper(real)+"**")
	}
	return strings.Join(lines, "\n")
}
