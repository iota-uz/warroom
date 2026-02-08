package debate

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnonymizer_Assign_DeterministicWithRand(t *testing.T) {
	a := NewAnonymizer()
	a.Rand = rand.New(rand.NewSource(42))
	models := []string{"deepseek", "kimi", "gpt"}
	a.Assign(models)
	assert.Len(t, a.MasterMap, 3)
	assert.Len(t, a.ReverseMap, 3)
	a2 := NewAnonymizer()
	a2.Rand = rand.New(rand.NewSource(42))
	a2.Assign(models)
	for k, v := range a.MasterMap {
		assert.Equal(t, v, a2.MasterMap[k], "model %q determinism", k)
	}
}

func TestAnonymizer_GetCodename(t *testing.T) {
	a := NewAnonymizer()
	a.Rand = rand.New(rand.NewSource(99))
	a.Assign([]string{"a", "b"})
	tests := []struct {
		real string
		want string
	}{
		{"a", a.MasterMap["a"]},
		{"b", a.MasterMap["b"]},
		{"unknown", "unknown"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, a.GetCodename(tt.real), "GetCodename(%q)", tt.real)
	}
}

func TestAnonymizer_DeanonymizeText(t *testing.T) {
	a := NewAnonymizer()
	a.MasterMap = map[string]string{"gpt": "Alpha", "opus": "Beta"}
	a.ReverseMap = map[string]string{"Alpha": "gpt", "Beta": "opus"}
	tests := []struct {
		in   string
		want string
	}{
		{"Proposal Alpha is best", "GPT is best"},
		{"proposal Beta said so", "OPUS said so"},
		{"Alpha's point", "GPT's point"},
		{"Proposal Gamma", "Proposal Gamma"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, a.DeanonymizeText(tt.in), "DeanonymizeText(%q)", tt.in)
	}
}

func TestAnonymizer_FormatAnonymous(t *testing.T) {
	a := NewAnonymizer()
	a.MasterMap = map[string]string{"gpt": "Alpha", "opus": "Beta"}
	a.ReverseMap = map[string]string{"Alpha": "gpt", "Beta": "opus"}
	results := map[string]string{"gpt": "text1", "opus": "text2"}
	got := a.FormatAnonymous(results, "gpt")
	assert.Contains(t, got, "Proposal Alpha")
	assert.Contains(t, got, "(YOUR PROPOSAL)")
	assert.Contains(t, got, "text1")
	assert.Contains(t, got, "text2")
	gotNoSelf := a.FormatAnonymous(results, "")
	assert.NotContains(t, gotNoSelf, "(YOUR PROPOSAL)")
}

func TestAnonymizer_GetMappingText(t *testing.T) {
	a := NewAnonymizer()
	a.MasterMap = map[string]string{"gpt": "Alpha", "opus": "Beta"}
	got := a.GetMappingText()
	assert.Contains(t, got, "# Anonymization Mapping")
	assert.Contains(t, got, "Proposal Alpha")
	assert.Contains(t, got, "**GPT**")
}

// Adversarial tests: edge cases that might break the implementation.
func TestAnonymizer_Adversarial(t *testing.T) {
	t.Run("Assign empty model list", func(t *testing.T) {
		a := NewAnonymizer()
		a.Rand = rand.New(rand.NewSource(1))
		a.Assign(nil)
		a.Assign([]string{})
		assert.Empty(t, a.MasterMap)
		assert.Empty(t, a.ReverseMap)
	})
	t.Run("Assign more models than codenames", func(t *testing.T) {
		a := NewAnonymizer()
		a.Rand = rand.New(rand.NewSource(1))
		models := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"}
		a.Assign(models)
		assert.Len(t, a.MasterMap, 12, "all 12 models must get a codename")
	})
	t.Run("Assign 12 models — every model must get a real codename (Alpha/Beta/...) not raw name", func(t *testing.T) {
		a := NewAnonymizer()
		a.Rand = rand.New(rand.NewSource(1))
		models := []string{"m1", "m2", "m3", "m4", "m5", "m6", "m7", "m8", "m9", "m10", "m11", "m12"}
		a.Assign(models)
		baseCodenames := []string{"Alpha", "Beta", "Gamma", "Delta", "Epsilon", "Zeta", "Eta", "Theta", "Iota", "Kappa", "Lambda", "Mu", "Nu", "Xi", "Omicron", "Pi"}
		for _, name := range models {
			code := a.GetCodename(name)
			assert.NotEmpty(t, code, "model %q should have a codename", name)
			// Codename must be a real label (base or disambiguated e.g. "Alpha (2)"), not the raw model name.
			var found bool
			for _, c := range baseCodenames {
				if code == c || strings.HasPrefix(code, c+" ") {
					found = true
					break
				}
			}
			assert.True(t, found, "model %q got codename %q (expected base from %v or disambiguated)", name, code, baseCodenames)
		}
	})
	t.Run("Assign duplicate model names", func(t *testing.T) {
		a := NewAnonymizer()
		a.Rand = rand.New(rand.NewSource(1))
		a.Assign([]string{"gpt", "gpt", "opus"})
		assert.Len(t, a.MasterMap, 2)
	})
	t.Run("DeanonymizeText codename substring of another", func(t *testing.T) {
		a := NewAnonymizer()
		a.MasterMap = map[string]string{"short": "Al", "long": "Alpha"}
		a.ReverseMap = map[string]string{"Al": "short", "Alpha": "long"}
		got := a.DeanonymizeText("Proposal Alpha and Proposal Al")
		assert.True(t, strings.Contains(got, "SHORT") || strings.Contains(got, "LONG"), "should replace something: %q", got)
	})
	t.Run("FormatAnonymous nil results", func(t *testing.T) {
		a := NewAnonymizer()
		a.MasterMap = map[string]string{"gpt": "Alpha"}
		got := a.FormatAnonymous(nil, "")
		assert.Empty(t, got)
	})
	t.Run("FormatAnonymous empty results", func(t *testing.T) {
		a := NewAnonymizer()
		got := a.FormatAnonymous(map[string]string{}, "")
		assert.Empty(t, got)
	})
	t.Run("GetMappingText empty MasterMap", func(t *testing.T) {
		a := NewAnonymizer()
		got := a.GetMappingText()
		assert.Contains(t, got, "# Anonymization Mapping")
	})
}
