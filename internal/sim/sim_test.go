package sim_test

import (
	"os"
	"testing"

	"github.com/iota-uz/warroom2/internal/debate"
	"github.com/iota-uz/warroom2/internal/openrouter"
	"github.com/iota-uz/warroom2/internal/session"
	"github.com/iota-uz/warroom2/internal/sim"
	"github.com/iota-uz/warroom2/internal/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newSimModel creates a TUI model wired to the given simulation Env.
// It writes a topic file to the simulated FS so the model bypasses
// interactive text input (which can't be driven by the simulator).
func newSimModel(env *sim.Env) sim.SimModel {
	// Write topic file to MemFS for the model to load
	topicPath := "/sim/topic.txt"
	_ = env.FS.WriteFile(topicPath, []byte("Should we adopt microservices or keep a monolith?"), 0644)

	cost := &openrouter.CostTracker{}
	costDetail := debate.NewCostTracker()
	kb := debate.NewKnowledgeBase()
	anon := debate.NewAnonymizer()
	if env.Rand != nil {
		anon.Rand = env.Rand
	}
	exec := &debate.Executor{
		Caller:      &simCaller{api: env.API},
		KB:          kb,
		CostTracker: costDetail,
	}
	m := tui.Model{
		Phase:          "init",
		RoundResults:   make(map[int]map[string]string),
		RoundSummaries: make(map[int]string),
		StatusLine:     "Starting...",
		Cost:           cost,
		CostDetail:     costDetail,
		KB:             kb,
		Anon:           anon,
		Executor:       exec,
		Env:            env,
		API:            env.API,
		SessionLoader:  session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd},
		NoDiscovery:    false,
		TopicFilePath:  topicPath,
		ResumeSession:  "",
	}
	return &m
}

// simCaller adapts the OpenRouterAPI to the ChatCaller interface.
type simCaller struct {
	api openrouter.OpenRouterAPI
}

func (c *simCaller) Call(modelKey string, messages []openrouter.Message, maxTokens int) (string, int, int, error) {
	return c.api.Call(modelKey, messages, maxTokens)
}

// --- Tests ---

func TestSimulation_ZeroFaults_Completes(t *testing.T) {
	result := sim.RunSimulation(42, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	t.Logf("Seed: %d, Steps: %d, Phase: %s", result.Seed, result.Steps, result.FinalPhase)
	if result.FinalErr != nil {
		t.Logf("Error: %v", result.FinalErr)
	}

	assert.Empty(t, result.SafetyViolations, "safety violations: %s",
		sim.FormatViolations(result.SafetyViolations))
	assert.Empty(t, result.LivenessViolations, "liveness violations: %s",
		sim.FormatViolations(result.LivenessViolations))
	assert.Equal(t, "complete", result.FinalPhase)
}

func TestSimulation_ZeroFaults_MultipleSeeds(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		t.Run("seed_"+string(rune('0'+seed)), func(t *testing.T) {
			result := sim.RunSimulation(seed, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
				return newSimModel(env)
			})

			assert.Empty(t, result.SafetyViolations, "seed %d: safety violations: %s",
				seed, sim.FormatViolations(result.SafetyViolations))
			assert.Empty(t, result.LivenessViolations, "seed %d: liveness violations: %s",
				seed, sim.FormatViolations(result.LivenessViolations))
			assert.Equal(t, "complete", result.FinalPhase, "seed %d", seed)
		})
	}
}

func TestSimulation_NoDiscovery_Completes(t *testing.T) {
	result := sim.RunSimulation(42, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		m := newSimModel(env).(*tui.Model)
		m.NoDiscovery = true
		return m
	})

	t.Logf("Steps: %d, Phase: %s", result.Steps, result.FinalPhase)
	if result.FinalErr != nil {
		t.Logf("Error: %v", result.FinalErr)
	}

	assert.Empty(t, result.SafetyViolations)
	assert.Empty(t, result.LivenessViolations)
	assert.Equal(t, "complete", result.FinalPhase)
}

func TestSimulation_RunMany_NoFaults(t *testing.T) {
	report := sim.RunMany(20, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	t.Log(report)
	require.Equal(t, 20, report.Total)
	assert.Equal(t, 20, report.Completed, "all runs should complete with zero faults")
	assert.Equal(t, 0, report.Stuck, "no runs should get stuck")
	assert.Empty(t, report.Failures, "no failures expected with zero faults")
}

func TestSimulation_SafetyProperties_AfterEveryStep(t *testing.T) {
	// Verify that safety properties hold on every step of a full debate
	result := sim.RunSimulation(99, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	assert.Empty(t, result.SafetyViolations, sim.FormatViolations(result.SafetyViolations))
	assert.True(t, result.Steps > 0, "should have taken at least 1 step")
	assert.Equal(t, "complete", result.FinalPhase)
}

func TestSimulation_Deterministic(t *testing.T) {
	// Same seed should produce identical results
	result1 := sim.RunSimulation(77, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})
	result2 := sim.RunSimulation(77, sim.NoFaults(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	assert.Equal(t, result1.Steps, result2.Steps)
	assert.Equal(t, result1.FinalPhase, result2.FinalPhase)
	assert.Equal(t, len(result1.SafetyViolations), len(result2.SafetyViolations))
	assert.Equal(t, len(result1.LivenessViolations), len(result2.LivenessViolations))
}

func TestMemFS_BasicOperations(t *testing.T) {
	fs := sim.NewMemFS()

	// Write and read
	require.NoError(t, fs.WriteFile("/a/b.txt", []byte("hello"), 0644))
	data, err := fs.ReadFile("/a/b.txt")
	require.NoError(t, err)
	assert.Equal(t, "hello", string(data))

	// Append
	require.NoError(t, fs.AppendFile("/a/b.txt", []byte(" world"), 0644))
	data, err = fs.ReadFile("/a/b.txt")
	require.NoError(t, err)
	assert.Equal(t, "hello world", string(data))

	// MkdirAll + Stat
	require.NoError(t, fs.MkdirAll("/x/y/z", 0755))
	info, err := fs.Stat("/x/y/z")
	require.NoError(t, err)
	assert.True(t, info.IsDir())

	// Stat non-existent
	_, err = fs.Stat("/nope")
	assert.Error(t, err)

	// AllFiles
	files := fs.AllFiles()
	assert.Contains(t, files, "/a/b.txt")

	// Symlink
	fs.SetSymlink("/link", "/a/b.txt")
	info, err = fs.Lstat("/link")
	require.NoError(t, err)
	assert.True(t, info.Mode()&os.ModeSymlink != 0, "should have symlink mode bit")

	target, err := fs.Readlink("/link")
	require.NoError(t, err)
	assert.Equal(t, "/a/b.txt", target)
}
