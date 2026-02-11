package preset

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGet_Strategy(t *testing.T) {
	p := Get(Strategy)
	require.NotNil(t, p)
	assert.Equal(t, Strategy, p.ID)
	assert.Equal(t, "Strategy", p.Name)
}

func TestGet_Creative(t *testing.T) {
	p := Get(Creative)
	require.NotNil(t, p)
	assert.Equal(t, Creative, p.ID)
}

func TestGet_Lifestyle(t *testing.T) {
	p := Get(Lifestyle)
	require.NotNil(t, p)
	assert.Equal(t, Lifestyle, p.ID)
}

func TestGet_Unknown(t *testing.T) {
	p := Get("nonexistent")
	assert.Nil(t, p)
}

func TestAll_ReturnsAllPresets(t *testing.T) {
	all := All()
	assert.Len(t, all, 4)
	assert.Equal(t, Strategy, all[0].ID)
	assert.Equal(t, Creative, all[1].ID)
	assert.Equal(t, Lifestyle, all[2].ID)
	assert.Equal(t, Polymarket, all[3].ID)
}

// DebateStructure interface tests — verify Preset satisfies the contract.

func TestPreset_RoundCount(t *testing.T) {
	for _, p := range All() {
		t.Run(string(p.ID), func(t *testing.T) {
			assert.Equal(t, len(p.SpeakingOrderByRound), p.RoundCount())
			assert.Greater(t, p.RoundCount(), 0)
		})
	}
}

func TestPreset_RoundName(t *testing.T) {
	for _, p := range All() {
		t.Run(string(p.ID), func(t *testing.T) {
			for i := 0; i < p.RoundCount(); i++ {
				name := p.RoundName(i)
				assert.NotEqual(t, "UNKNOWN", name, "round %d should have a name", i)
				assert.NotEmpty(t, name)
			}
			// Out of range should return "UNKNOWN"
			assert.Equal(t, "UNKNOWN", p.RoundName(-1))
			assert.Equal(t, "UNKNOWN", p.RoundName(p.RoundCount()))
		})
	}
}

func TestPreset_SpeakingOrder(t *testing.T) {
	for _, p := range All() {
		t.Run(string(p.ID), func(t *testing.T) {
			for i := 0; i < p.RoundCount(); i++ {
				order := p.SpeakingOrder(i)
				assert.NotEmpty(t, order, "round %d should have a speaking order", i)
			}
			assert.Nil(t, p.SpeakingOrder(-1))
			assert.Nil(t, p.SpeakingOrder(p.RoundCount()))
		})
	}
}

func TestPreset_MaxTokens(t *testing.T) {
	for _, p := range All() {
		t.Run(string(p.ID), func(t *testing.T) {
			// Final round should have lower tokens (vote)
			lastRound := p.RoundCount() - 1
			assert.Equal(t, 4000, p.MaxTokens(lastRound))
			// Other rounds should have higher tokens
			if p.RoundCount() > 1 {
				assert.Equal(t, 16000, p.MaxTokens(0))
			}
		})
	}
}

func TestPreset_UseTools(t *testing.T) {
	for _, p := range All() {
		t.Run(string(p.ID), func(t *testing.T) {
			// Final round should not use tools
			lastRound := p.RoundCount() - 1
			assert.False(t, p.UseTools(lastRound))
			// Earlier rounds should use tools
			if p.RoundCount() > 1 {
				assert.True(t, p.UseTools(0))
			}
		})
	}
}

func TestPreset_GetPersonaBlock(t *testing.T) {
	p := Get(Strategy)
	require.NotNil(t, p)
	block := p.GetPersonaBlock("deepseek")
	assert.Contains(t, block, "YOUR ROLE:")
	assert.NotEmpty(t, block)

	// Unknown model returns empty
	assert.Empty(t, p.GetPersonaBlock("unknown"))
}

func TestPreset_GetArchetype(t *testing.T) {
	p := Get(Strategy)
	require.NotNil(t, p)
	assert.NotEmpty(t, p.GetArchetype("opus"))
	// Unknown model returns default
	assert.Equal(t, "Analyst", p.GetArchetype("unknown"))
}

func TestPreset_GetResearchAssignment(t *testing.T) {
	p := Get(Strategy)
	require.NotNil(t, p)
	assert.NotEmpty(t, p.GetResearchAssignment("gpt"))
	// Unknown model returns default
	assert.Equal(t, "GENERAL RESEARCH", p.GetResearchAssignment("unknown"))
}
