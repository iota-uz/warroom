package debate

import (
	"math/rand"
	"strings"
	"time"
)

var codenames = []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "Eta", "Theta", "Iota", "Kappa"}

// Anonymizer maps model names to codenames for the session.
type Anonymizer struct {
	MasterMap  map[string]string
	ReverseMap map[string]string
}

func NewAnonymizer() *Anonymizer {
	return &Anonymizer{
		MasterMap:  make(map[string]string),
		ReverseMap: make(map[string]string),
	}
}

func (a *Anonymizer) Assign(modelNames []string) {
	rand.Seed(time.Now().UnixNano())
	names := make([]string, len(codenames))
	copy(names, codenames)
	if len(names) > len(modelNames) {
		names = names[:len(modelNames)]
	}
	rand.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	a.MasterMap = make(map[string]string)
	a.ReverseMap = make(map[string]string)
	for i, real := range modelNames {
		if i < len(names) {
			a.MasterMap[real] = names[i]
			a.ReverseMap[names[i]] = real
		}
	}
}

func (a *Anonymizer) GetCodename(realName string) string {
	if c, ok := a.MasterMap[realName]; ok {
		return c
	}
	return realName
}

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

func (a *Anonymizer) GetMappingText() string {
	var lines []string
	lines = append(lines, "# Anonymization Mapping")
	for real, code := range a.MasterMap {
		lines = append(lines, "- Proposal "+code+" = **"+strings.ToUpper(real)+"**")
	}
	return strings.Join(lines, "\n")
}
