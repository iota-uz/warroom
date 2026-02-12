package tui

import (
	"testing"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewModel_HasRunner(t *testing.T) {
	m := NewModel(ModelOpts{})
	assert.NotNil(t, m.Runner)
}

func TestModel_Update_InitMsg_TransitionsToTopicInput(t *testing.T) {
	m := NewModel(ModelOpts{
		API:             &openrouter.MockOpenRouterAPI{},
		SkipAPIKeyCheck: true,
	})
	updated, cmd := m.Update(initMsg{})
	require.NotNil(t, cmd)
	out := updated.(Model)

	assert.Equal(t, debate.PhaseTopicInput, out.inputPhase)
}

func TestGetState_ReturnsSimModelState(t *testing.T) {
	m := NewModel(ModelOpts{
		API:             &openrouter.MockOpenRouterAPI{},
		SkipAPIKeyCheck: true,
		InitialTopic:    "test",
		NoDiscovery:     true,
	})
	updated, _ := m.Update(initMsg{})
	out := updated.(Model)

	state := out.GetState()
	assert.Equal(t, string(debate.PhaseSmokeTest), state.Phase)
	assert.Equal(t, "test", state.Topic)
}
