package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ─── AskUserQuestion types (mirrors Claude Code's AskUserQuestion schema) ────

// AskOption is a single predefined choice.
type AskOption struct {
	Label       string `json:"label"`       // 1-5 words
	Description string `json:"description"` // Explanation text
}

// AskQuestion is one question with predefined options.
type AskQuestion struct {
	Question    string      `json:"question"`    // Full question text, ends with ?
	Header      string      `json:"header"`      // Short label/chip, max 12 chars
	Options     []AskOption `json:"options"`      // 2-4 predefined options
	MultiSelect bool        `json:"multiSelect"` // false=single-select, true=checkboxes
}

// AskInput is the full input for the AskModel component.
type AskInput struct {
	Questions []AskQuestion `json:"questions"` // 1-4 questions
}

// AskAnswer is the user's answer to one question.
type AskAnswer struct {
	Selected []int   // Indices of selected options
	Custom   *string // Non-nil if custom text was entered
}

// AskOutput is the result of the AskModel component.
type AskOutput struct {
	Answers   []AskAnswer
	Cancelled bool
}

// AskUserDoneMsg is sent when the user finishes the AskModel component.
type AskUserDoneMsg struct {
	Output AskOutput
}

// ─── Per-question state ──────────────────────────────────────────────────────

type questionState struct {
	cursor        int             // highlighted option index (including "Other" row)
	selected      map[int]bool    // set of selected predefined option indices
	otherSelected bool            // explicit checkbox state for "Other" in multi-select
	otherInput    textinput.Model // always-visible textinput for custom text
}

func (q *questionState) answered() bool {
	if len(q.selected) > 0 {
		return true
	}
	if q.otherSelected || q.hasCustomText() {
		return true
	}
	return false
}

func (q *questionState) hasCustomText() bool {
	return strings.TrimSpace(q.otherInput.Value()) != ""
}

// isOnOther returns true if the cursor is on the "Other" row.
func (q *questionState) isOnOther(optionCount int) bool {
	return q.cursor == optionCount
}

// ─── AskModel ────────────────────────────────────────────────────────────────

// AskModel is a Bubble Tea sub-model for structured questions.
type AskModel struct {
	input     AskInput
	states    []questionState
	activeTab int  // 0..len(questions) for questions, len(questions) for submit tab
	done      bool
	output    AskOutput
}

// NewAskModel creates a new AskModel from the given input.
func NewAskModel(input AskInput) AskModel {
	states := make([]questionState, len(input.Questions))
	for i := range input.Questions {
		ti := textinput.New()
		ti.Placeholder = "Type your answer..."
		ti.Width = 60
		states[i] = questionState{
			cursor:     0,
			selected:   make(map[int]bool),
			otherInput: ti,
		}
	}
	return AskModel{
		input:     input,
		states:    states,
		activeTab: 0,
	}
}

// Init returns the initial command (focus first textinput if needed).
func (m AskModel) Init() tea.Cmd {
	return nil
}

// Input returns the AskInput that this component was created with.
func (m AskModel) Input() AskInput {
	return m.input
}

// Output returns the result after the component is done.
func (m AskModel) Output() AskOutput {
	return m.output
}

// Done returns whether the component has finished.
func (m AskModel) Done() bool {
	return m.done
}

// totalTabs returns the number of tabs (questions + submit).
func (m AskModel) totalTabs() int {
	return len(m.input.Questions) + 1
}

// isSubmitTab returns whether the active tab is the submit tab.
func (m AskModel) isSubmitTab() bool {
	return m.activeTab >= len(m.input.Questions)
}

// allAnswered returns whether all questions have at least one answer.
func (m AskModel) allAnswered() bool {
	for i := range m.states {
		if !m.states[i].answered() {
			return false
		}
	}
	return true
}

// optionCount returns the number of predefined options (not including "Other").
func (m AskModel) optionCount(qi int) int {
	return len(m.input.Questions[qi].Options)
}

// totalOptionCount returns predefined options + 1 for the "Other" row.
func (m AskModel) totalOptionCount(qi int) int {
	return len(m.input.Questions[qi].Options) + 1
}

// ─── Update ──────────────────────────────────────────────────────────────────

func (m AskModel) Update(msg tea.Msg) (AskModel, tea.Cmd) {
	if m.done {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.isSubmitTab() {
			return m.updateSubmitTab(msg)
		}
		qs := &m.states[m.activeTab]
		onOther := qs.isOnOther(m.optionCount(m.activeTab))

		// When cursor is on "Other" row, text input gets focus for printable keys.
		if onOther && qs.otherInput.Focused() {
			return m.updateOtherInput(msg)
		}

		switch msg.String() {
		case "esc":
			m.done = true
			m.output = AskOutput{Cancelled: true}
			return m, func() tea.Msg { return AskUserDoneMsg{Output: m.output} }

		case "up", "k":
			if qs.cursor > 0 {
				qs.cursor--
				qs.otherInput.Blur()
			}

		case "down", "j":
			max := m.totalOptionCount(m.activeTab) - 1
			if qs.cursor < max {
				qs.cursor++
			}
			// Auto-focus text input when landing on "Other" row.
			if qs.isOnOther(m.optionCount(m.activeTab)) {
				return m, qs.otherInput.Focus()
			}

		case "tab", "right", "l":
			if m.activeTab < m.totalTabs()-1 {
				qs.otherInput.Blur()
				m.activeTab++
			}

		case "shift+tab", "left", "h":
			if m.activeTab > 0 {
				qs.otherInput.Blur()
				m.activeTab--
			}

		case "enter", " ":
			return m.handleSelect()
		}
	}

	return m, nil
}

// updateOtherInput handles keys when the cursor is on "Other" and text input is focused.
func (m AskModel) updateOtherInput(msg tea.KeyMsg) (AskModel, tea.Cmd) {
	qs := &m.states[m.activeTab]
	q := m.input.Questions[m.activeTab]

	switch msg.String() {
	case "esc":
		// Blur text input, stay on Other row.
		qs.otherInput.Blur()
		return m, nil

	case "up", "k":
		// Move cursor away from Other.
		qs.otherInput.Blur()
		if qs.cursor > 0 {
			qs.cursor--
		}
		return m, nil

	case "enter":
		if q.MultiSelect {
			// In multi-select, Enter on Other toggles the checkbox.
			qs.otherSelected = !qs.otherSelected
			return m, nil
		}
		// Single-select: confirm and advance if there's text.
		val := strings.TrimSpace(qs.otherInput.Value())
		if val != "" {
			qs.selected = make(map[int]bool) // clear predefined
			qs.otherInput.Blur()
			if m.activeTab < m.totalTabs()-1 {
				m.activeTab++
			}
		}
		return m, nil

	case " ":
		if q.MultiSelect {
			// Space toggles the "Other" checkbox in multi-select.
			qs.otherSelected = !qs.otherSelected
			return m, nil
		}
		// In single-select, space is a regular character for text input.
		fallthrough

	default:
		var cmd tea.Cmd
		qs.otherInput, cmd = qs.otherInput.Update(msg)
		// Auto-select/deselect "Other" based on text content.
		hasText := strings.TrimSpace(qs.otherInput.Value()) != ""
		if q.MultiSelect {
			qs.otherSelected = hasText
		} else if hasText {
			// Single-select: typing auto-selects "Other", clears predefined.
			qs.selected = make(map[int]bool)
		}
		return m, cmd
	}
}

// updateSubmitTab handles keys on the submit tab.
func (m AskModel) updateSubmitTab(msg tea.KeyMsg) (AskModel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.done = true
		m.output = AskOutput{Cancelled: true}
		return m, func() tea.Msg { return AskUserDoneMsg{Output: m.output} }
	case "enter", " ":
		return m.handleSubmit()
	case "shift+tab", "left", "h":
		if m.activeTab > 0 {
			m.activeTab--
		}
	}
	return m, nil
}

// handleSelect handles enter/space on a predefined option.
func (m AskModel) handleSelect() (AskModel, tea.Cmd) {
	qi := m.activeTab
	qs := &m.states[qi]
	q := m.input.Questions[qi]
	cursor := qs.cursor
	otherIdx := len(q.Options)

	if cursor == otherIdx {
		// On "Other" row: focus text input.
		if q.MultiSelect {
			qs.otherSelected = !qs.otherSelected
		}
		return m, qs.otherInput.Focus()
	}

	// Predefined option selected.
	if q.MultiSelect {
		if qs.selected[cursor] {
			delete(qs.selected, cursor)
		} else {
			qs.selected[cursor] = true
		}
	} else {
		// Single-select: replace and auto-advance.
		qs.selected = map[int]bool{cursor: true}
		if m.activeTab < m.totalTabs()-1 {
			m.activeTab++
		}
	}

	return m, nil
}

// handleSubmit handles the submit action from the submit tab.
func (m AskModel) handleSubmit() (AskModel, tea.Cmd) {
	answers := make([]AskAnswer, len(m.input.Questions))
	for i, qs := range m.states {
		var selected []int
		for idx := range qs.selected {
			selected = append(selected, idx)
		}
		sort.Ints(selected)
		var custom *string
		if qs.hasCustomText() {
			val := strings.TrimSpace(qs.otherInput.Value())
			custom = &val
		}
		answers[i] = AskAnswer{
			Selected: selected,
			Custom:   custom,
		}
	}
	m.done = true
	m.output = AskOutput{Answers: answers}
	return m, func() tea.Msg { return AskUserDoneMsg{Output: m.output} }
}

// ─── View ────────────────────────────────────────────────────────────────────

// Styles
var (
	askTabStyle = lipgloss.NewStyle().
			Padding(0, 1)
	askActiveTabStyle = lipgloss.NewStyle().
				Padding(0, 1).
				Bold(true).
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("4"))
	askQuestionStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("15"))
	askDescStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))
	askCursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("6"))
	askSelectedStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("10"))
	askWarningStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("11"))
	askDividerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))
	askOtherInputStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("252"))
)

func (m AskModel) View() string {
	var b strings.Builder

	// Tab navigation bar
	b.WriteString(m.renderTabBar())
	b.WriteString("\n\n")

	if m.isSubmitTab() {
		b.WriteString(m.renderSubmitTab())
	} else {
		b.WriteString(m.renderQuestion(m.activeTab))
	}

	// Divider + escape hint
	b.WriteString("\n")
	b.WriteString(askDividerStyle.Render("  ─────────────────────────────────"))
	b.WriteString("\n")
	b.WriteString(askDescStyle.Render("  esc  Cancel"))
	b.WriteString("\n")

	return b.String()
}

// renderTabBar renders the tab navigation bar.
func (m AskModel) renderTabBar() string {
	var tabs []string

	tabs = append(tabs, askDescStyle.Render("\u2190"))

	for i, q := range m.input.Questions {
		prefix := "\u25a1"
		if m.states[i].answered() {
			prefix = "\u2714"
		}
		label := prefix + " " + q.Header
		if i == m.activeTab {
			tabs = append(tabs, askActiveTabStyle.Render(label))
		} else {
			tabs = append(tabs, askTabStyle.Render(label))
		}
	}

	// Submit tab
	submitLabel := "\u2714 Submit"
	if m.isSubmitTab() {
		tabs = append(tabs, askActiveTabStyle.Render(submitLabel))
	} else {
		tabs = append(tabs, askTabStyle.Render(submitLabel))
	}

	tabs = append(tabs, askDescStyle.Render("\u2192"))

	return "  " + strings.Join(tabs, " ")
}

// renderQuestion renders the active question view.
func (m AskModel) renderQuestion(qi int) string {
	var b strings.Builder
	q := m.input.Questions[qi]
	qs := m.states[qi]

	// Question text
	b.WriteString("  ")
	b.WriteString(askQuestionStyle.Render(q.Question))
	b.WriteString("\n\n")

	// Predefined options
	for i, opt := range q.Options {
		cursor := "  "
		if qs.cursor == i {
			cursor = askCursorStyle.Render("\u276f ")
		}

		num := fmt.Sprintf("%d. ", i+1)

		if q.MultiSelect {
			check := "[ ]"
			if qs.selected[i] {
				check = askSelectedStyle.Render("[x]")
			}
			b.WriteString(fmt.Sprintf("  %s%s%s %s\n", cursor, num, check, opt.Label))
		} else {
			label := opt.Label
			if qs.selected[i] {
				label = askSelectedStyle.Render(label)
			}
			b.WriteString(fmt.Sprintf("  %s%s%s\n", cursor, num, label))
		}

		// Description below every option
		b.WriteString(fmt.Sprintf("       %s\n", askDescStyle.Render(opt.Description)))
	}

	// "Other" row — always visible with inline text input
	otherIdx := len(q.Options)
	otherNum := fmt.Sprintf("%d. ", otherIdx+1)
	otherCursor := "  "
	onOther := qs.cursor == otherIdx
	if onOther {
		otherCursor = askCursorStyle.Render("\u276f ")
	}

	if q.MultiSelect {
		check := "[ ]"
		if qs.otherSelected {
			check = askSelectedStyle.Render("[x]")
		}
		b.WriteString(fmt.Sprintf("  %s%s%s Other: ", otherCursor, otherNum, check))
	} else {
		otherLabel := "Other: "
		if !onOther && !qs.hasCustomText() {
			otherLabel = askDescStyle.Render("Other: ")
		}
		b.WriteString(fmt.Sprintf("  %s%s%s", otherCursor, otherNum, otherLabel))
	}

	// Always show the text input inline
	if onOther && qs.otherInput.Focused() {
		b.WriteString(qs.otherInput.View())
	} else if qs.hasCustomText() {
		b.WriteString(askOtherInputStyle.Render(strings.TrimSpace(qs.otherInput.Value())))
	} else {
		b.WriteString(askDescStyle.Render("Type your answer..."))
	}
	b.WriteString("\n")

	// Multi-select: show submit hint
	if q.MultiSelect && (len(qs.selected) > 0 || qs.otherSelected) {
		b.WriteString("\n")
		b.WriteString(askDescStyle.Render("  Press \u2192 or tab to continue"))
		b.WriteString("\n")
	}

	return b.String()
}

// renderSubmitTab renders the submit/review tab.
func (m AskModel) renderSubmitTab() string {
	var b strings.Builder

	b.WriteString("  ")
	b.WriteString(askQuestionStyle.Render("Review your answers"))
	b.WriteString("\n\n")

	if !m.allAnswered() {
		b.WriteString("  ")
		b.WriteString(askWarningStyle.Render("\u26a0 You have not answered all questions"))
		b.WriteString("\n\n")
	}

	// Summary of answers
	for i, q := range m.input.Questions {
		qs := m.states[i]
		b.WriteString("  ")
		b.WriteString(askDescStyle.Render(q.Header + ": "))

		var parts []string
		// Predefined selections (sorted for deterministic display)
		var selectedIdxs []int
		for idx := range qs.selected {
			selectedIdxs = append(selectedIdxs, idx)
		}
		sort.Ints(selectedIdxs)
		for _, idx := range selectedIdxs {
			if idx < len(q.Options) {
				parts = append(parts, q.Options[idx].Label)
			}
		}
		// Custom text (in multi-select, both can coexist)
		if qs.hasCustomText() {
			parts = append(parts, strings.TrimSpace(qs.otherInput.Value()))
		}

		if len(parts) > 0 {
			b.WriteString(strings.Join(parts, ", "))
		} else {
			b.WriteString(askWarningStyle.Render("(not answered)"))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString("  ")
	b.WriteString(askQuestionStyle.Render("Ready to submit your answers?"))
	b.WriteString("\n\n")

	// Submit / Cancel options
	b.WriteString(fmt.Sprintf("  %s1. Submit answers\n", askCursorStyle.Render("\u276f ")))
	b.WriteString("    2. Cancel\n")

	return b.String()
}

// ─── Helpers for formatting answers as text ──────────────────────────────────

// FormatAnswers formats AskOutput as a human-readable string for tool results.
func FormatAnswers(input AskInput, output AskOutput) string {
	var parts []string
	for i, q := range input.Questions {
		if i >= len(output.Answers) {
			continue
		}
		ans := output.Answers[i]
		var answerParts []string
		// Predefined selections
		for _, idx := range ans.Selected {
			if idx < len(q.Options) {
				answerParts = append(answerParts, q.Options[idx].Label)
			}
		}
		// Custom text (can coexist with selections in multi-select)
		if ans.Custom != nil && *ans.Custom != "" {
			answerParts = append(answerParts, *ans.Custom)
		}
		ansText := "(no answer)"
		if len(answerParts) > 0 {
			ansText = strings.Join(answerParts, ", ")
		}
		parts = append(parts, fmt.Sprintf("%s: %s", q.Header, ansText))
	}
	return strings.Join(parts, "\n")
}
