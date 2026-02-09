package sim

import (
	"fmt"
	"os"
	"strings"
)

// PropertyViolation records a single invariant violation during simulation.
type PropertyViolation struct {
	Step     int
	Property string
	Detail   string
}

func (v PropertyViolation) String() string {
	return fmt.Sprintf("step %d: %s — %s", v.Step, v.Property, v.Detail)
}

// ModelState captures the observable state of the TUI model for property checking.
// This avoids importing the tui package directly (prevents cycles).
type ModelState struct {
	Phase          string
	CurrentRound   int
	CurrentModelIx int
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string
	DiscoveryTurns int
	SessionDir     string
	Topic          string
	Err            error
}

// ValidPhases is the set of known valid phase constants.
var ValidPhases = map[string]bool{
	"init":           true,
	"api_key_setup":  true,
	"topic_input":    true,
	"discovery":      true,
	"ask_user":       true,
	"smoke_test":     true,
	"round":          true,
	"round_summary":  true,
	"round_automod":  true,
	"complete":       true,
	"error":          true,
	"resume_loading": true,
	"loading_topic":  true,
}

// CheckSafetyProperties checks invariants that must hold after every Update step.
// Returns any violations found.
func CheckSafetyProperties(state ModelState, step int) []PropertyViolation {
	var violations []PropertyViolation
	check := func(prop string, ok bool, detail string) {
		if !ok {
			violations = append(violations, PropertyViolation{Step: step, Property: prop, Detail: detail})
		}
	}

	// 1. Phase is a valid constant
	check("valid_phase", ValidPhases[state.Phase],
		fmt.Sprintf("unknown phase: %q", state.Phase))

	// 2. CurrentRound in [0, 6] (6 indicates "past the last round" for resume)
	check("round_bounds", state.CurrentRound >= 0 && state.CurrentRound <= 6,
		fmt.Sprintf("round out of bounds: %d", state.CurrentRound))

	// 3. RoundResults keys are subset of {0..5}
	for k := range state.RoundResults {
		check("round_result_key", k >= 0 && k <= 5,
			fmt.Sprintf("unexpected round result key: %d", k))
	}

	// 4. No round has more results than its speaking order allows
	speakingOrderLengths := map[int]int{0: 6, 1: 6, 2: 6, 3: 6, 4: 2, 5: 6}
	for r, results := range state.RoundResults {
		maxExpected, ok := speakingOrderLengths[r]
		if ok {
			check("round_result_count", len(results) <= maxExpected,
				fmt.Sprintf("round %d has %d results, max %d", r, len(results), maxExpected))
		}
	}

	// 5. Discovery turns never exceed cap + 1 (cap is 5; +1 for the finalization turn)
	check("discovery_turn_cap", state.DiscoveryTurns <= 6,
		fmt.Sprintf("discovery turns: %d (max 6)", state.DiscoveryTurns))

	// 6. Error phase must have non-nil Err
	if state.Phase == "error" {
		check("error_has_err", state.Err != nil,
			"phase is 'error' but Err is nil")
	}

	// 7. If session dir is set, it should look sane.
	if state.SessionDir != "" {
		check("session_dir_nonempty", strings.TrimSpace(state.SessionDir) != "", "SessionDir is whitespace")
		check("session_dir_no_trailing_sep", !strings.HasSuffix(state.SessionDir, string(os.PathSeparator)), "SessionDir ends with path separator")
	}

	return violations
}

// CheckLivenessProperties checks properties that must hold at the end of simulation.
func CheckLivenessProperties(state ModelState, totalSteps int, maxSteps int, faultCfg FaultConfig) []PropertyViolation {
	var violations []PropertyViolation
	check := func(prop string, ok bool, detail string) {
		if !ok {
			violations = append(violations, PropertyViolation{Step: totalSteps, Property: prop, Detail: detail})
		}
	}

	// 1. Simulation reached a terminal state
	check("terminal_state",
		state.Phase == "complete" || state.Phase == "error",
		fmt.Sprintf("simulation ended in non-terminal phase: %q", state.Phase))

	// 2. Simulation terminated within step limit (no infinite loops)
	check("no_infinite_loop", totalSteps < maxSteps,
		fmt.Sprintf("simulation hit step limit (%d)", maxSteps))

	// 3. If zero faults → must reach complete (not error)
	if isZeroFaults(faultCfg) {
		check("zero_fault_completion",
			state.Phase == "complete",
			fmt.Sprintf("zero faults but ended in %q: %v", state.Phase, state.Err))
	}

	// 3b. Liveness mode: if a core quorum is available, the simulation should complete.
	if faultCfg.Mode == FaultModeLiveness {
		check("liveness_core_completes",
			state.Phase == "complete",
			fmt.Sprintf("liveness mode ended in %q: %v", state.Phase, state.Err))
	}

	// 4. If complete → all 6 rounds have expected speaker count
	if state.Phase == "complete" {
		speakingOrderLengths := map[int]int{0: 6, 1: 6, 2: 6, 3: 6, 4: 2, 5: 6}
		for r, expected := range speakingOrderLengths {
			results := state.RoundResults[r]
			check("all_speakers",
				len(results) == expected,
				fmt.Sprintf("round %d: expected %d results, got %d", r, expected, len(results)))
		}
	}

	return violations
}

func isZeroFaults(cfg FaultConfig) bool {
	return cfg.APIErrorRate == 0 &&
		cfg.APIEmptyRate == 0 &&
		cfg.MalformedToolRate == 0 &&
		cfg.FSWriteErrorRate == 0 &&
		cfg.FSReadErrorRate == 0
}

// FormatViolations returns a human-readable summary of violations.
func FormatViolations(violations []PropertyViolation) string {
	if len(violations) == 0 {
		return "no violations"
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%d violations:\n", len(violations)))
	for _, v := range violations {
		b.WriteString("  - " + v.String() + "\n")
	}
	return b.String()
}
