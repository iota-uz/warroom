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
	"chat_room":      true,
	"ask_user":       true,
	"voting":         true,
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

	// 2. Error phase must have non-nil Err.
	if state.Phase == "error" {
		check("error_has_err", state.Err != nil,
			"phase is 'error' but Err is nil")
	}

	// 3. If session dir is set, it should look sane.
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

	return violations
}

func isZeroFaults(cfg FaultConfig) bool {
	return cfg.APIErrorRate == 0 &&
		cfg.APIEmptyRate == 0 &&
		cfg.MalformedToolRate == 0 &&
		cfg.FSWriteErrorRate == 0 &&
		cfg.FSReadErrorRate == 0
}

// CheckViewSafety calls View() inside a recover and returns a violation if it panics.
func CheckViewSafety(model SimModel, step int) (v *PropertyViolation) {
	defer func() {
		if r := recover(); r != nil {
			v = &PropertyViolation{
				Step:     step,
				Property: "view_panic",
				Detail:   fmt.Sprintf("View() panicked: %v", r),
			}
		}
	}()
	model.View()
	return nil
}

// CheckViewProperties runs phase-specific assertions on the rendered view output.
// ANSI escape codes are stripped before matching.
func CheckViewProperties(phase string, viewOutput string, state ModelState, step int) []PropertyViolation {
	stripped := stripANSI(viewOutput)
	var violations []PropertyViolation
	check := func(prop string, ok bool, detail string) {
		if !ok {
			violations = append(violations, PropertyViolation{Step: step, Property: prop, Detail: detail})
		}
	}

	check("view_nonempty",
		len(strings.TrimSpace(stripped)) > 0,
		"View() returned empty output")

	check("view_multiline",
		strings.Contains(stripped, "\n"),
		"View() returned single line")

	lower := strings.ToLower(stripped)
	switch phase {
	case "init", "api_key_setup", "resume_loading", "loading_topic":
		// No phase-specific view assertions; view_nonempty and view_multiline still apply.
	case "topic_input":
		check("view_topic_prompt",
			strings.Contains(lower, "topic") || strings.Contains(lower, "mission"),
			"topic_input view should mention topic or mission")
	case "chat_room", "ask_user", "voting":
		check("view_dashboard_header",
			strings.Contains(stripped, "WAR ROOM"),
			"dashboard view should contain WAR ROOM header")
	case "complete":
		check("view_complete_status",
			strings.Contains(lower, "complete") || strings.Contains(lower, "exit"),
			"complete view should mention complete or exit")
	case "error":
		check("view_error_display",
			strings.Contains(stripped, "ERROR"),
			"error view should display ERROR")
	}

	return violations
}

// StripANSI removes ANSI escape sequences from a string.
// Exported for use in view snapshot tests.
func StripANSI(s string) string {
	return stripANSI(s)
}

// stripANSI removes ANSI escape sequences from a string.
func stripANSI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	i := 0
	for i < len(s) {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			// CSI sequence: ESC [ (params/intermediates) final_byte(0x40-0x7E)
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7E) {
				j++
			}
			if j < len(s) {
				j++ // skip final byte
			}
			i = j
			continue
		}
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == ']' {
			// OSC sequence: ESC ] ... ST(ESC \) or BEL
			j := i + 2
			for j < len(s) {
				if s[j] == '\x07' {
					j++
					break
				}
				if s[j] == '\x1b' && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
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
