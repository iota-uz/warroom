package debate

import (
	"errors"
	"testing"

	"github.com/iota-uz/warroom2/internal/openrouter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecutor_ExecuteTool_Calculate(t *testing.T) {
	exec := &Executor{}
	tests := []struct {
		expr    string
		want    string
		wantErr string
	}{
		{"2+3", "5", ""},
		{"2*3+4", "10", ""},
		{"10/2", "5", ""},
		{"min(1,2)", "1", ""},
		{"max(1,2)", "2", ""},
		{"round(3.7)", "4", ""},
		{"", "Error: empty expression", ""},
		{"1/0", "", "division by zero"},
		{"1;2", "", "unsafe"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			args := map[string]interface{}{"expression": tt.expr}
			got, err := exec.ExecuteTool("calculate", args, "gpt", 0)
			if err != nil {
				if tt.wantErr != "" {
					require.Contains(t, err.Error(), tt.wantErr, "ExecuteTool(calculate, %q)", tt.expr)
				}
				return
			}
			if tt.wantErr != "" {
				assert.Contains(t, got, tt.wantErr, "ExecuteTool(calculate, %q)", tt.expr)
				return
			}
			if tt.want != "" {
				assert.Equal(t, tt.want, got, "ExecuteTool(calculate, %q)", tt.expr)
			}
		})
	}
}

func TestExecutor_ExecuteTool_WarroomSearch_EmptyQuery(t *testing.T) {
	mock := openrouter.NewMockCaller().WithResponses([]openrouter.MockResponse{{Content: "x"}})
	exec := &Executor{Caller: mock, KB: NewKnowledgeBase()}
	got, err := exec.ExecuteTool("warroom_search", map[string]interface{}{"query": ""}, "gpt", 0)
	require.NoError(t, err)
	assert.Equal(t, "Error: empty query", got)
	assert.Empty(t, mock.Records())
}

func TestExecutor_ExecuteTool_WarroomSearch_Cached(t *testing.T) {
	kb := NewKnowledgeBase()
	kb.Store(ResearchBrief{Query: "cached q", Summary: "cached summary"})
	mock := openrouter.NewMockCaller()
	exec := &Executor{Caller: mock, KB: kb}
	got, err := exec.ExecuteTool("warroom_search", map[string]interface{}{"query": "cached q"}, "gpt", 0)
	require.NoError(t, err)
	assert.Equal(t, "[CACHED — already researched]\ncached summary", got)
	assert.Empty(t, mock.Records())
}

func TestExecutor_ExecuteTool_WarroomSearch_MockCaller(t *testing.T) {
	mock := openrouter.NewMockCaller().WithResponses([]openrouter.MockResponse{
		{Content: "raw research", Prompt: 10, Complete: 20},
		{Content: "brief summary", Prompt: 5, Complete: 15},
	})
	kb := NewKnowledgeBase()
	cost := NewCostTracker()
	cost.Pricing = fixedPricing{}
	exec := &Executor{Caller: mock, KB: kb, CostTracker: cost, RoundForRecord: 0}
	got, err := exec.ExecuteTool("warroom_search", map[string]interface{}{"query": "test query"}, "gpt", 0)
	require.NoError(t, err)
	assert.Equal(t, "brief summary", got)
	recs := mock.Records()
	require.Len(t, recs, 2)
	assert.Equal(t, "sonar", recs[0].ModelKey)
	assert.Equal(t, "moderator", recs[1].ModelKey)
	assert.Equal(t, "brief summary", kb.Lookup("test query"))
}

func TestExecutor_ExecuteTool_WarroomSearch_CallerError(t *testing.T) {
	mock := openrouter.NewMockCaller().WithResponses([]openrouter.MockResponse{
		{Err: errors.New("api down")},
	})
	exec := &Executor{Caller: mock, KB: NewKnowledgeBase()}
	got, err := exec.ExecuteTool("warroom_search", map[string]interface{}{"query": "q"}, "gpt", 0)
	require.NoError(t, err)
	assert.Equal(t, "Research failed: api down", got)
}

func TestExecutor_ExecuteTool_WarroomRecall_EmptyQuery(t *testing.T) {
	mock := openrouter.NewMockCaller()
	exec := &Executor{Caller: mock, DebateHistory: map[int]map[string]string{0: {"gpt": "x"}}}
	got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": ""}, "gpt", 1)
	require.NoError(t, err)
	assert.Equal(t, "Error: empty query", got)
	assert.Empty(t, mock.Records())
}

func TestExecutor_ExecuteTool_WarroomRecall_NoHistory(t *testing.T) {
	mock := openrouter.NewMockCaller()
	exec := &Executor{Caller: mock, DebateHistory: nil}
	got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": "what?"}, "gpt", 1)
	require.NoError(t, err)
	assert.Equal(t, "No debate history available yet.", got)
}

func TestExecutor_ExecuteTool_WarroomRecall_EmptyHistory(t *testing.T) {
	mock := openrouter.NewMockCaller()
	exec := &Executor{Caller: mock, DebateHistory: map[int]map[string]string{}}
	got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": "what?"}, "gpt", 1)
	require.NoError(t, err)
	assert.Equal(t, "No relevant debate history found.", got)
}

func TestExecutor_ExecuteTool_WarroomRecall_MockCaller(t *testing.T) {
	mock := openrouter.NewMockCaller().WithResponses([]openrouter.MockResponse{
		{Content: "recalled excerpt", Prompt: 100, Complete: 50},
	})
	hist := map[int]map[string]string{0: {"gpt": "round 0 content"}}
	cost := NewCostTracker()
	cost.Pricing = fixedPricing{}
	exec := &Executor{Caller: mock, DebateHistory: hist, CostTracker: cost, RoundForRecord: 0}
	got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": "what did gpt say?"}, "gpt", 1)
	require.NoError(t, err)
	assert.Equal(t, "recalled excerpt", got)
	recs := mock.Records()
	require.Len(t, recs, 1)
	assert.Equal(t, "moderator", recs[0].ModelKey)
}

func TestExecutor_ExecuteTool_Unknown(t *testing.T) {
	exec := &Executor{}
	_, err := exec.ExecuteTool("unknown_tool", nil, "gpt", 0)
	require.Error(t, err)
	assert.Equal(t, "unknown tool: unknown_tool", err.Error())
}

// Adversarial tests: inputs that might break or exploit the implementation.
func TestExecutor_ExecuteTool_Adversarial(t *testing.T) {
	exec := &Executor{}

	t.Run("calculate expression not string", func(t *testing.T) {
		args := map[string]interface{}{"expression": 123}
		got, err := exec.ExecuteTool("calculate", args, "gpt", 0)
		require.NoError(t, err)
		assert.Equal(t, "Error: empty expression", got)
	})
	t.Run("calculate nil args", func(t *testing.T) {
		got, err := exec.ExecuteTool("calculate", nil, "gpt", 0)
		require.NoError(t, err)
		assert.Equal(t, "Error: empty expression", got)
	})
	t.Run("calculate only spaces", func(t *testing.T) {
		args := map[string]interface{}{"expression": "   \t  "}
		got, _ := exec.ExecuteTool("calculate", args, "gpt", 0)
		assert.Equal(t, "Error: empty expression", got)
	})
	t.Run("warroom_search args query is int", func(t *testing.T) {
		mock := openrouter.NewMockCaller()
		exec := &Executor{Caller: mock, KB: NewKnowledgeBase()}
		args := map[string]interface{}{"query": 42, "context": "x"}
		got, err := exec.ExecuteTool("warroom_search", args, "gpt", 0)
		require.NoError(t, err)
		assert.Equal(t, "Error: empty query", got)
	})
	t.Run("warroom_recall args query is nil", func(t *testing.T) {
		exec := &Executor{DebateHistory: map[int]map[string]string{0: {"gpt": "x"}}}
		args := map[string]interface{}{"query": nil}
		got, _ := exec.ExecuteTool("warroom_recall", args, "gpt", 1)
		assert.Equal(t, "Error: empty query", got)
	})
	t.Run("warroom_recall round zero", func(t *testing.T) {
		mock := openrouter.NewMockCaller().WithResponses([]openrouter.MockResponse{{Content: "ok"}})
		exec := &Executor{Caller: mock, DebateHistory: map[int]map[string]string{0: {"gpt": "content"}}}
		got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": "what?"}, "gpt", 0)
		require.NoError(t, err)
		assert.Equal(t, "No relevant debate history found.", got)
	})
	t.Run("warroom_recall negative round", func(t *testing.T) {
		exec := &Executor{DebateHistory: map[int]map[string]string{0: {"gpt": "x"}}}
		got, err := exec.ExecuteTool("warroom_recall", map[string]interface{}{"query": "q"}, "gpt", -1)
		require.NoError(t, err)
		assert.Equal(t, "No relevant debate history found.", got)
	})
}

// Bug-hunting: calculator must never return Inf or NaN (breaks reports/display).
func TestExecutor_Calculate_NoInfOrNaN(t *testing.T) {
	exec := &Executor{}
	tests := []struct {
		expr string
		desc string
	}{
		{"1e400", "overflow to +Inf"},
		{"-1e400", "overflow to -Inf"},
		{"0**-1", "0 to negative power is Inf"},
		{"1e308", "large but finite"},
		{"2**1024", "pow overflow"},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			got, err := exec.ExecuteTool("calculate", map[string]interface{}{"expression": tt.expr}, "gpt", 0)
			require.NoError(t, err)
			assert.NotContains(t, got, "Inf", "calculate must not return Inf for %q", tt.expr)
			assert.NotContains(t, got, "NaN", "calculate must not return NaN for %q", tt.expr)
		})
	}
}

// Bug-hunting: trailing operator or malformed binary op can leave empty operand.
func TestExecutor_Calculate_TrailingAndMalformed(t *testing.T) {
	exec := &Executor{}
	tests := []struct {
		expr string
	}{
		{"3+"},
		{"1+"},
		{"*2"},
		{"min(1,)"},
		{"max(,2)"},
		{"round()"},
	}
	for _, tt := range tests {
		t.Run(tt.expr, func(t *testing.T) {
			got, err := exec.ExecuteTool("calculate", map[string]interface{}{"expression": tt.expr}, "gpt", 0)
			require.NoError(t, err)
			assert.True(t, got == "Error: empty expression" || len(got) > 0 && (got[0] == 'E' || got[0] == 'C'),
				"malformed expression should return error message, got %q", got)
		})
	}
}
