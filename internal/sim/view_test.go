package sim_test

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom2/internal/sim"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "update golden snapshot files")

// TestSimulation_ViewSafety_NoPanics runs a full simulation with View() called
// after every step, verifying no panics occur in any render path.
func TestSimulation_ViewSafety_NoPanics(t *testing.T) {
	result := sim.RunSimulation(42, sim.NoFaults(), sim.DefaultViewConfig(), func(env *sim.Env) sim.SimModel {
		return newSimModel(env)
	})

	t.Logf("Steps: %d, Phase: %s", result.Steps, result.FinalPhase)

	assert.Empty(t, result.SafetyViolations, "safety violations: %s",
		sim.FormatViolations(result.SafetyViolations))
	assert.Empty(t, result.LivenessViolations, "liveness violations: %s",
		sim.FormatViolations(result.LivenessViolations))
	assert.Empty(t, result.ViewViolations, "view violations: %s",
		sim.FormatViolations(result.ViewViolations))
	assert.Equal(t, "complete", result.FinalPhase)
}

// TestSimulation_ViewProperties_ZeroFaults verifies that view properties hold
// across multiple seeds with no faults.
func TestSimulation_ViewProperties_ZeroFaults(t *testing.T) {
	for seed := int64(0); seed < 5; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			result := sim.RunSimulation(seed, sim.NoFaults(), sim.DefaultViewConfig(), func(env *sim.Env) sim.SimModel {
				return newSimModel(env)
			})

			assert.Empty(t, result.ViewViolations, "seed %d: view violations: %s",
				seed, sim.FormatViolations(result.ViewViolations))
			assert.Equal(t, "complete", result.FinalPhase, "seed %d", seed)
		})
	}
}

// TestSimulation_ViewSafety_WithFaults verifies View() doesn't panic even under
// fault injection (API errors, FS errors, etc.).
func TestSimulation_ViewSafety_WithFaults(t *testing.T) {
	for seed := int64(0); seed < 10; seed++ {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			rng := rand.New(rand.NewSource(seed))
			faults := sim.SwarmFaults(rng)
			// Only check panic safety, not view properties (faults may cause unusual states)
			viewCfg := sim.ViewConfig{Width: 120, Height: 40, CheckProperties: false}

			result := sim.RunSimulation(seed, faults, viewCfg, func(env *sim.Env) sim.SimModel {
				return newSimModel(env)
			})

			// No view panics even under faults
			assert.Empty(t, result.ViewViolations, "seed %d: view panics: %s",
				seed, sim.FormatViolations(result.ViewViolations))
		})
	}
}

// TestSimulation_ViewSnapshots captures View() output at each phase transition
// and compares against golden files. Run with -update to regenerate.
//
// Note: The loop below duplicates message handling and phase detection from
// RunSimulation. If RunSimulation changes (e.g. new message types or termination
// logic), keep this loop in sync to avoid silent drift.
func TestSimulation_ViewSnapshots(t *testing.T) {
	env := sim.BuildSimEnv(42, sim.NoFaults())
	model := newSimModel(env)

	// Init
	initCmd := model.Init()
	msgs := sim.ExecuteCmd(initCmd)

	// Inject WindowSizeMsg
	wsm := tea.WindowSizeMsg{Width: 120, Height: 40}
	msgs = append([]tea.Msg{wsm}, msgs...)

	snapshots := make(map[string]string) // phase → stripped view output
	prevPhase := ""

	for step := 0; step < 500; step++ {
		if len(msgs) == 0 {
			state := model.GetState()
			if state.Phase == "complete" || state.Phase == "error" {
				break
			}
			break
		}

		msg := msgs[0]
		msgs = msgs[1:]

		updated, cmd := model.Update(msg)
		model = updated.(sim.SimModel)

		state := model.GetState()

		// Capture snapshot on phase transitions
		if state.Phase != prevPhase {
			viewOutput := model.View()
			stripped := sim.StripANSI(viewOutput)
			// Use first occurrence of each phase (most interesting)
			if _, exists := snapshots[state.Phase]; !exists {
				snapshots[state.Phase] = stripped
			}
			prevPhase = state.Phase
		}

		if state.Phase == "complete" || state.Phase == "error" {
			break
		}

		newMsgs := sim.ExecuteCmd(cmd)
		msgs = append(msgs, newMsgs...)
	}

	require.NotEmpty(t, snapshots, "should have captured at least one snapshot")

	snapshotDir := filepath.Join("testdata", "snapshots")
	for phase, content := range snapshots {
		goldenPath := filepath.Join(snapshotDir, phase+".golden")

		if *update {
			err := os.MkdirAll(snapshotDir, 0o755)
			require.NoError(t, err)
			err = os.WriteFile(goldenPath, []byte(content), 0o644)
			require.NoError(t, err)
			t.Logf("Updated golden file: %s (%d bytes)", goldenPath, len(content))
			continue
		}

		expected, err := os.ReadFile(goldenPath)
		if os.IsNotExist(err) {
			t.Errorf("Golden file missing for phase %q: %s\nRun with -update to generate", phase, goldenPath)
			continue
		}
		require.NoError(t, err, "reading golden file for phase %q", phase)

		if !assert.Equal(t, string(expected), content, "snapshot mismatch for phase %q", phase) {
			// Show a useful diff context
			expectedLines := strings.Split(string(expected), "\n")
			actualLines := strings.Split(content, "\n")
			t.Logf("Expected %d lines, got %d lines", len(expectedLines), len(actualLines))
		}
	}
}

// TestSimulation_ViewDeterministic verifies that View() output is identical
// across two runs with the same seed.
func TestSimulation_ViewDeterministic(t *testing.T) {
	captureViews := func(seed int64) map[int]string {
		env := sim.BuildSimEnv(seed, sim.NoFaults())
		model := newSimModel(env)

		initCmd := model.Init()
		msgs := sim.ExecuteCmd(initCmd)

		wsm := tea.WindowSizeMsg{Width: 120, Height: 40}
		msgs = append([]tea.Msg{wsm}, msgs...)

		views := make(map[int]string)
		for step := 0; step < 500; step++ {
			if len(msgs) == 0 {
				break
			}
			msg := msgs[0]
			msgs = msgs[1:]

			updated, cmd := model.Update(msg)
			model = updated.(sim.SimModel)

			// Capture view every 5 steps to keep test fast
			if step%5 == 0 {
				views[step] = sim.StripANSI(model.View())
			}

			state := model.GetState()
			if state.Phase == "complete" || state.Phase == "error" {
				views[step] = sim.StripANSI(model.View())
				break
			}

			newMsgs := sim.ExecuteCmd(cmd)
			msgs = append(msgs, newMsgs...)
		}
		return views
	}

	views1 := captureViews(42)
	views2 := captureViews(42)

	require.Equal(t, len(views1), len(views2), "same number of captured views")
	for step, v1 := range views1 {
		v2, ok := views2[step]
		require.True(t, ok, "step %d missing in second run", step)
		assert.Equal(t, v1, v2, "view mismatch at step %d", step)
	}
}
