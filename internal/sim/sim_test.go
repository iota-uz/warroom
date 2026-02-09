package sim_test

import (
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/iota-uz/warroom/internal/debate"
	"github.com/iota-uz/warroom/internal/engine"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	"github.com/iota-uz/warroom/internal/tui"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newSimModel creates a TUI model wired to the given simulation Env.
// It writes a topic file to the simulated FS so the model bypasses
// interactive text input (which can't be driven by the simulator).
func newSimModel(env *sim.Env) sim.SimModel {
	return newSimModelWithOpts(env, false)
}

func newSimModelWithOpts(env *sim.Env, noDiscovery bool) sim.SimModel {
	// Write topic file to MemFS for the model to load
	topicPath := "/sim/topic.txt"
	_ = env.FS.MkdirAll("/sim", 0755)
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
	tools := engine.NewDefaultToolRegistry(exec, func(round int, history map[int]map[string]string) {
		exec.DebateHistory = history
		exec.RoundForRecord = round
	})

	sw := engine.NewDefaultSessionWriter(env.FS, env.Clock, "/sim/sessions")

	eng := engine.New(engine.Options{
		API:           env.API,
		Format:        engine.DefaultFormat{},
		PromptBuilder: engine.DefaultPromptBuilder{},
		Session:       sw,
		SessionLoader: session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd},
		Tools:         tools,
		Anon:          anon,
		Cost:          cost,
		CostDetail:    costDetail,
		KB:            kb,
		NoDiscovery:   noDiscovery,
		TopicFilePath: topicPath,
	})

	m := tui.Model{
		Engine:    eng,
		Env:       env,
		StartTime: env.Clock.Now(),
		LiveTicks: false,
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
	result := sim.RunSimulation(42, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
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
	assertSimArtifacts(t, result)
}

func TestSimulation_ZeroFaults_MultipleSeeds(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		t.Run("seed_"+fmt.Sprint(seed), func(t *testing.T) {
			result := sim.RunSimulation(seed, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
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

func TestSimulation_SwarmFaults_NoStuck(t *testing.T) {
	for seed := int64(0); seed < 50; seed++ {
		rng := rand.New(rand.NewSource(seed))
		faults := sim.SwarmFaults(rng)
		result := sim.RunSimulation(seed, faults, sim.NoView(), func(env *sim.Env) sim.SimModel {
			return newSimModel(env)
		})
		assert.Empty(t, result.SafetyViolations, "seed %d: safety violations: %s", seed, sim.FormatViolations(result.SafetyViolations))
		// Under random faults we allow error completion, but not getting stuck.
		assert.True(t, result.FinalPhase == "complete" || result.FinalPhase == "error",
			"seed %d: expected terminal phase, got %q (err=%v)", seed, result.FinalPhase, result.FinalErr)
	}
}

func TestSimulation_LivenessMode_CoreQuorumCompletes(t *testing.T) {
	base := sim.SwarmFaults(rand.New(rand.NewSource(123)))
	for seed := int64(0); seed < 20; seed++ {
		faults := sim.LivenessFaults(seed, base)
		result := sim.RunSimulation(seed, faults, sim.NoView(), func(env *sim.Env) sim.SimModel {
			return newSimModel(env)
		})
		assert.Empty(t, result.SafetyViolations, "seed %d: safety violations: %s", seed, sim.FormatViolations(result.SafetyViolations))
		assert.Empty(t, result.LivenessViolations, "seed %d: liveness violations: %s", seed, sim.FormatViolations(result.LivenessViolations))
		assert.Equal(t, "complete", result.FinalPhase, "seed %d: liveness mode should complete", seed)
	}
}

func TestSimulation_NoDiscovery_Completes(t *testing.T) {
	result := sim.RunSimulation(42, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
		return newSimModelWithOpts(env, true)
	})

	t.Logf("Steps: %d, Phase: %s", result.Steps, result.FinalPhase)
	if result.FinalErr != nil {
		t.Logf("Error: %v", result.FinalErr)
	}

	assert.Empty(t, result.SafetyViolations)
	assert.Empty(t, result.LivenessViolations)
	assert.Equal(t, "complete", result.FinalPhase)
	assertSimArtifacts(t, result)
}

func TestSimulation_RunMany_NoFaults(t *testing.T) {
	report := sim.RunMany(20, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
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
	result := sim.RunSimulation(99, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	assert.Empty(t, result.SafetyViolations, sim.FormatViolations(result.SafetyViolations))
	assert.True(t, result.Steps > 0, "should have taken at least 1 step")
	assert.Equal(t, "complete", result.FinalPhase)
	assertSimArtifacts(t, result)
}

func TestSimulation_Deterministic(t *testing.T) {
	// Same seed should produce identical results
	result1 := sim.RunSimulation(77, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})
	result2 := sim.RunSimulation(77, sim.NoFaults(), sim.NoView(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	assert.Equal(t, result1.Steps, result2.Steps)
	assert.Equal(t, result1.FinalPhase, result2.FinalPhase)
	assert.Equal(t, len(result1.SafetyViolations), len(result2.SafetyViolations))
	assert.Equal(t, len(result1.LivenessViolations), len(result2.LivenessViolations))
}

func assertSimArtifacts(t *testing.T, result sim.SimResult) {
	// Minimal set of outputs expected on successful completion.
	if result.FinalPhase != "complete" {
		return
	}
	files := result.Files
	require.NotEmpty(t, files, "simulation should capture FS artifacts")
	root := result.FinalState.SessionDir
	require.NotEmpty(t, root)
	assert.Contains(t, files, root+"/topic.txt")
	assert.Contains(t, files, root+"/anonymization_map.json")
	assert.Contains(t, files, root+"/round_0.json")
	assert.Contains(t, files, root+"/round_5.json")
	assert.Contains(t, files, root+"/VERDICT.md")
}

func TestMemFS_BasicOperations(t *testing.T) {
	fs := sim.NewMemFS()
	require.NoError(t, fs.MkdirAll("/a", 0755))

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
