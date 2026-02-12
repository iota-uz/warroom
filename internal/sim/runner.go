package sim

import (
	"fmt"
	"math/rand"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/iota-uz/warroom/internal/openrouter"
)

const defaultMaxSteps = 500

// ViewConfig controls optional View() testing during simulation.
type ViewConfig struct {
	// Width and Height for the simulated terminal. Zero means skip View() entirely.
	Width  int
	Height int
	// CheckProperties enables phase-transition view property checking.
	CheckProperties bool
}

// DefaultViewConfig returns a ViewConfig that enables full view testing
// at a standard terminal size (120x40 exercises the 3-column dashboard).
func DefaultViewConfig() ViewConfig {
	return ViewConfig{Width: 120, Height: 40, CheckProperties: true}
}

// NoView returns a ViewConfig that disables all View() testing.
func NoView() ViewConfig {
	return ViewConfig{}
}

func (vc ViewConfig) enabled() bool {
	return vc.Width > 0 && vc.Height > 0
}

// SimResult holds the outcome of a single simulation run.
type SimResult struct {
	Seed               int64
	Steps              int
	FinalPhase         string
	FinalErr           error
	FinalState         ModelState
	SafetyViolations   []PropertyViolation
	LivenessViolations []PropertyViolation
	ViewViolations     []PropertyViolation
	FaultConfig        FaultConfig
	Files              []string
}

// OK returns true if no violations were found.
func (r SimResult) OK() bool {
	return len(r.SafetyViolations) == 0 &&
		len(r.LivenessViolations) == 0 &&
		len(r.ViewViolations) == 0
}

// SimModel is the interface the runner needs from the TUI model.
// This avoids importing tui directly (the tui package imports sim).
type SimModel interface {
	tea.Model
	// GetState returns the current observable state for property checking.
	GetState() ModelState
}

// BuildSimEnv constructs a complete Env for simulation with the given seed and faults.
func BuildSimEnv(seed int64, faultCfg FaultConfig) *Env {
	rng := rand.New(rand.NewSource(seed))

	// Build scripted API with deterministic responses
	scriptedAPI := DefaultDebateResponses(rng)
	scriptedAPI.DiscoveryResponses = DefaultDiscoveryResponses()

	// Optionally wrap with faults
	var finalAPI openrouter.OpenRouterAPI = scriptedAPI
	memFS := NewMemFS()
	_ = memFS.MkdirAll("/sim", 0755)
	var finalFS FS = memFS

	if !isZeroFaults(faultCfg) {
		finalAPI = &FaultyAPI{
			Inner: scriptedAPI,
			Cfg:   faultCfg,
			Rng:   rand.New(rand.NewSource(rng.Int63())),
		}
		finalFS = &FaultyFS{
			Inner: memFS,
			Cfg:   faultCfg,
			Rng:   rand.New(rand.NewSource(rng.Int63())),
		}
	}

	return &Env{
		API:      finalAPI,
		Provider: openrouter.NewAPIBridge(finalAPI),
		FS:       finalFS,
		Clock:    NewFixedClock(),
		Getenv: func(key string) string {
			if key == "OPENROUTER_API_KEY" {
				return "sim-test-key"
			}
			if key == "WARROOM_DIR" {
				return "/sim/sessions"
			}
			return ""
		},
		Getwd: func() (string, error) { return "/sim", nil },
		Rand:  rand.New(rand.NewSource(rng.Int63())),
	}
}

// RunSimulation executes a single deterministic simulation with the given seed.
// modelFactory receives the Env and returns a SimModel ready to run.
func RunSimulation(seed int64, faultCfg FaultConfig, viewCfg ViewConfig, modelFactory func(env *Env) SimModel) SimResult {
	env := BuildSimEnv(seed, faultCfg)
	model := modelFactory(env)

	result := SimResult{
		Seed:        seed,
		FaultConfig: faultCfg,
	}

	// Execute Init
	initCmd := model.Init()
	msgs := executeCmd(initCmd)

	// Inject WindowSizeMsg for view testing
	if viewCfg.enabled() {
		wsm := tea.WindowSizeMsg{Width: viewCfg.Width, Height: viewCfg.Height}
		msgs = append([]tea.Msg{wsm}, msgs...)
	}

	prevPhase := ""
	maxSteps := defaultMaxSteps
	for step := 0; step < maxSteps; step++ {
		if len(msgs) == 0 {
			state := model.GetState()
			if state.Phase == "complete" || state.Phase == "error" {
				result.Steps = step
				result.FinalPhase = state.Phase
				result.FinalErr = state.Err
				result.FinalState = state
				break
			}
			// Stuck — no messages and not in terminal state
			result.Steps = step
			result.FinalPhase = state.Phase
			break
		}

		// Process next message
		msg := msgs[0]
		msgs = msgs[1:]

		updated, cmd := model.Update(msg)
		model = updated.(SimModel)

		// Check safety properties after every state transition
		state := model.GetState()
		violations := CheckSafetyProperties(state, step)
		result.SafetyViolations = append(result.SafetyViolations, violations...)

		// Check view safety (panic detection) after every step
		if viewCfg.enabled() {
			if v := CheckViewSafety(model, step); v != nil {
				result.ViewViolations = append(result.ViewViolations, *v)
			}
		}

		// Check view properties on phase transitions
		if viewCfg.enabled() && viewCfg.CheckProperties && state.Phase != prevPhase {
			viewOutput := model.View()
			vv := CheckViewProperties(state.Phase, viewOutput, state, step)
			result.ViewViolations = append(result.ViewViolations, vv...)
		}
		prevPhase = state.Phase

		if state.Phase == "complete" || state.Phase == "error" {
			result.Steps = step + 1
			result.FinalPhase = state.Phase
			result.FinalErr = state.Err
			result.FinalState = state
			break
		}

		// Execute returned command
		newMsgs := executeCmd(cmd)
		msgs = append(msgs, newMsgs...)
		result.Steps = step + 1
	}

	// Check liveness properties at end
	finalState := model.GetState()
	if result.FinalPhase == "" {
		result.FinalPhase = finalState.Phase
	}
	result.FinalErr = finalState.Err
	result.FinalState = finalState
	result.LivenessViolations = CheckLivenessProperties(finalState, result.Steps, maxSteps, faultCfg)

	// Capture FS artifacts (best-effort)
	result.Files = listAllFiles(env.FS)

	return result
}

// ExecuteCmd runs a tea.Cmd and returns the resulting messages.
// Exported for use in view snapshot tests.
func ExecuteCmd(cmd tea.Cmd) []tea.Msg {
	return executeCmd(cmd)
}

// executeCmd runs a tea.Cmd and returns the resulting messages.
func executeCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	// Support tea.BatchMsg for better Bubble Tea fidelity.
	if bm, ok := msg.(tea.BatchMsg); ok {
		out := make([]tea.Msg, 0, len(bm))
		for _, m := range bm {
			if m != nil {
				out = append(out, m)
			}
		}
		return out
	}
	return []tea.Msg{msg}
}

func listAllFiles(fs FS) []string {
	switch t := fs.(type) {
	case *MemFS:
		return t.AllFiles()
	case *FaultyFS:
		if inner, ok := t.Inner.(*MemFS); ok {
			return inner.AllFiles()
		}
	}
	return nil
}

// RunMany executes N simulations with sequential seeds and collects results.
func RunMany(n int, faultCfg FaultConfig, viewCfg ViewConfig, modelFactory func(env *Env) SimModel) Report {
	report := Report{
		Total: n,
	}
	for i := 0; i < n; i++ {
		result := RunSimulation(int64(i), faultCfg, viewCfg, modelFactory)
		if !result.OK() {
			report.Failures = append(report.Failures, result)
		}
		switch result.FinalPhase {
		case "complete":
			report.Completed++
		case "error":
			report.Errored++
		default:
			report.Stuck++
		}
	}
	return report
}

// Report summarizes results from multiple simulation runs.
type Report struct {
	Total     int
	Completed int
	Errored   int
	Stuck     int
	Failures  []SimResult
}

func (r Report) String() string {
	return fmt.Sprintf("Simulation report: %d/%d completed, %d errored, %d stuck, %d failures",
		r.Completed, r.Total, r.Errored, r.Stuck, len(r.Failures))
}
