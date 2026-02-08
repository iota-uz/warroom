package debate

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKnowledgeBase_StoreLookup_Normalization(t *testing.T) {
	tests := []struct {
		storeQuery  string
		lookupQuery string
		wantHit     bool
	}{
		{"foo bar", "foo bar", true},
		{"Foo Bar", "foo bar", true},
		{"  foo   bar  ", "foo bar", true},
		{"FOO BAR", "foo bar", true},
		{"foo bar", "Foo Bar", true},
		{"one query", "other", false},
		{"query", "query ", true},
	}
	for _, tt := range tests {
		t.Run(tt.storeQuery+"_"+tt.lookupQuery, func(t *testing.T) {
			kb := NewKnowledgeBase()
			kb.Store(ResearchBrief{Query: tt.storeQuery, Summary: "summary"})
			got := kb.Lookup(tt.lookupQuery)
			if tt.wantHit {
				assert.Equal(t, "summary", got, "Lookup(%q)", tt.lookupQuery)
			} else {
				assert.Empty(t, got, "Lookup(%q)", tt.lookupQuery)
			}
		})
	}
}

func TestKnowledgeBase_ToJSON(t *testing.T) {
	kb := NewKnowledgeBase()
	kb.Store(ResearchBrief{Query: "q1", Context: "c1", Summary: "s1", SourceModel: "gemini", Round: 0, CostUSD: 0.01})
	data, err := kb.ToJSON()
	require.NoError(t, err)
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &m))
	assert.Contains(t, m, "briefs")
	assert.Contains(t, m, "cache")
}

func TestKnowledgeBase_GetAllSummaries(t *testing.T) {
	kb := NewKnowledgeBase()
	kb.Store(ResearchBrief{Query: "q1", Summary: "s1", SourceModel: "gpt", Round: 1})
	kb.Store(ResearchBrief{Query: "q2", Summary: "s2", SourceModel: "opus", Round: 2})
	got := kb.GetAllSummaries()
	assert.Contains(t, got, "q1")
	assert.Contains(t, got, "s1")
	assert.Contains(t, got, "q2")
	assert.Contains(t, got, "s2")
	assert.Contains(t, got, "[R1|gpt]")
	assert.Contains(t, got, "[R2|opus]")
}

// Adversarial tests: edge cases and inputs that might break the implementation.
func TestKnowledgeBase_Adversarial(t *testing.T) {
	t.Run("Store empty query normalizes to empty key", func(t *testing.T) {
		kb := NewKnowledgeBase()
		kb.Store(ResearchBrief{Query: "   ", Summary: "x"})
		assert.Equal(t, "x", kb.Lookup(""))
	})
	t.Run("Store same query twice overwrites cache", func(t *testing.T) {
		kb := NewKnowledgeBase()
		kb.Store(ResearchBrief{Query: "q", Summary: "first"})
		kb.Store(ResearchBrief{Query: "q", Summary: "second"})
		assert.Equal(t, "second", kb.Lookup("q"))
	})
	t.Run("Lookup before any Store returns empty", func(t *testing.T) {
		kb := NewKnowledgeBase()
		assert.Empty(t, kb.Lookup("anything"))
	})
	t.Run("Store with empty Summary", func(t *testing.T) {
		kb := NewKnowledgeBase()
		kb.Store(ResearchBrief{Query: "q", Summary: ""})
		assert.Empty(t, kb.Lookup("q"))
	})
	t.Run("ToJSON with no briefs", func(t *testing.T) {
		kb := NewKnowledgeBase()
		data, err := kb.ToJSON()
		require.NoError(t, err)
		var m map[string]interface{}
		require.NoError(t, json.Unmarshal(data, &m))
		assert.Contains(t, m, "briefs")
	})
}
