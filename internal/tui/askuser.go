package tui

import (
	"fmt"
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
	Custom   *string // Non-nil if "Type something" was used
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
	cursor      int              // highlighted option index (including "Type something")
	selected    map[int]bool     // set of selected option indices
	otherActive bool             // is "Type something" textinput open
	otherInput  textinput.Model  // textinput for custom text
}

func (q *questionState) answered() bool {
	if len(q.selected) > 0 {
		return true
	}
	if q.otherActive {
		return strings.TrimSpace(q.otherInput.Value()) != ""
	}
	return false
}

func (q *questionState) hasCustomText() bool {
	return strings.TrimSpace(q.otherInput.Value()) != ""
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
	for i, q := range input.Questions {
		ti := textinput.New()
		ti.Placeholder = "Type your answer..."
		ti.Width = 80
		// "Type something" option is appended at index len(q.Options)
		_ = q
		states[i] = questionState{
			cursor:   0,
			selected: make(map[int]bool),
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

// optionCount returns the number of options including "Type something".
func (m AskModel) optionCount(qi int) int {
	return len(m.input.Questions[qi].Options) + 1 // +1 for "Type something"
}

// ─── Update ──────────────────────────────────────────────────────────────────

func (m AskModel) Update(msg tea.Msg) (AskModel, tea.Cmd) {
	if m.done {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// If a textinput is active, handle it specially
		if !m.isSubmitTab() {
			qs := &m.states[m.activeTab]
			if qs.otherActive {
				return m.updateTextInput(msg)
			}
		}

		switch msg.String() {
		case "esc":
			m.done = true
			m.output = AskOutput{Cancelled: true}
			return m, func() tea.Msg { return AskUserDoneMsg{Output: m.output} }

		case "up", "k":
			if !m.isSubmitTab() {
				qs := &m.states[m.activeTab]
				if qs.cursor > 0 {
					qs.cursor--
				}
			}

		case "down", "j":
			if !m.isSubmitTab() {
				qs := &m.states[m.activeTab]
				max := m.optionCount(m.activeTab) - 1
				if qs.cursor < max {
					qs.cursor++
				}
			}

		case "tab", "right", "l":
			if m.activeTab < m.totalTabs()-1 {
				m.activeTab++
			}

		case "shift+tab", "left", "h":
			if m.activeTab > 0 {
				m.activeTab--
			}

		case "enter", " ":
			if m.isSubmitTab() {
				return m.handleSubmit()
			}
			return m.handleSelect()
		}
	}

	return m, nil
}

// updateTextInput handles keys when the custom text input is active.
func (m AskModel) updateTextInput(msg tea.KeyMsg) (AskModel, tea.Cmd) {
	qs := &m.states[m.activeTab]

	switch msg.String() {
	case "esc":
		// Exit text input mode, don't cancel the whole component
		qs.otherActive = false
		qs.otherInput.Blur()
		return m, nil
	case "enter":
		// Confirm custom text
		val := strings.TrimSpace(qs.otherInput.Value())
		if val != "" {
			// Clear other selections — custom text replaces them
			qs.selected = make(map[int]bool)
			qs.otherActive = false
			qs.otherInput.Blur()
			// Auto-advance to next tab
			if m.activeTab < m.totalTabs()-1 {
				m.activeTab++
			}
		}
		return m, nil
	default:
		var cmd tea.Cmd
		qs.otherInput, cmd = qs.otherInput.Update(msg)
		return m, cmd
	}
}

// handleSelect handles enter/space on an option.
func (m AskModel) handleSelect() (AskModel, tea.Cmd) {
	qi := m.activeTab
	qs := &m.states[qi]
	q := m.input.Questions[qi]
	cursor := qs.cursor
	otherIdx := len(q.Options) // index of "Type something"

	if cursor == otherIdx {
		// Activate text input
		qs.otherActive = true
		qs.selected = make(map[int]bool) // clear selections
		return m, qs.otherInput.Focus()
	}

	// Clear custom text if selecting a predefined option
	qs.otherInput.SetValue("")

	if q.MultiSelect {
		// Toggle selection
		if qs.selected[cursor] {
			delete(qs.selected, cursor)
		} else {
			qs.selected[cursor] = true
		}
	} else {
		// Single-select: replace
		qs.selected = map[int]bool{cursor: true}
		// Auto-advance to next tab
		if m.activeTab < m.totalTabs()-1 {
			m.activeTab++
		}
	}

	return m, nil
}

// handleSubmit handles the submit action from the submit tab.
func (m AskModel) handleSubmit() (AskModel, tea.Cmd) {
	// Build answers
	answers := make([]AskAnswer, len(m.input.Questions))
	for i, qs := range m.states {
		var selected []int
		for idx := range qs.selected {
			selected = append(selected, idx)
		}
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

	tabs = append(tabs, askDescStyle.Render("←"))

	for i, q := range m.input.Questions {
		prefix := "□"
		if m.states[i].answered() {
			prefix = "✔"
		}
		label := prefix + " " + q.Header
		if i == m.activeTab {
			tabs = append(tabs, askActiveTabStyle.Render(label))
		} else {
			tabs = append(tabs, askTabStyle.Render(label))
		}
	}

	// Submit tab
	submitLabel := "✔ Submit"
	if m.isSubmitTab() {
		tabs = append(tabs, askActiveTabStyle.Render(submitLabel))
	} else {
		tabs = append(tabs, askTabStyle.Render(submitLabel))
	}

	tabs = append(tabs, askDescStyle.Render("→"))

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

	// Options
	for i, opt := range q.Options {
		cursor := "  "
		if qs.cursor == i {
			cursor = askCursorStyle.Render("❯ ")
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

	// "Type something" option
	otherIdx := len(q.Options)
	otherNum := fmt.Sprintf("%d. ", otherIdx+1)
	otherCursor := "  "
	if qs.cursor == otherIdx {
		otherCursor = askCursorStyle.Render("❯ ")
	}

	if qs.otherActive {
		b.WriteString(fmt.Sprintf("  %s%sType something\n", otherCursor, otherNum))
		b.WriteString("       ")
		b.WriteString(qs.otherInput.View())
		b.WriteString("\n")
	} else {
		label := "Type something."
		if qs.hasCustomText() {
			label = askSelectedStyle.Render("Type something: " + strings.TrimSpace(qs.otherInput.Value()))
		}
		b.WriteString(fmt.Sprintf("  %s%s%s\n", otherCursor, otherNum, label))
	}

	// Multi-select: show submit hint
	if q.MultiSelect && len(qs.selected) > 0 {
		b.WriteString("\n")
		b.WriteString(askDescStyle.Render("  Press → or tab to continue"))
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
		b.WriteString(askWarningStyle.Render("⚠ You have not answered all questions"))
		b.WriteString("\n\n")
	}

	// Summary of answers
	for i, q := range m.input.Questions {
		qs := m.states[i]
		b.WriteString("  ")
		b.WriteString(askDescStyle.Render(q.Header + ": "))
		if qs.hasCustomText() {
			b.WriteString(strings.TrimSpace(qs.otherInput.Value()))
		} else if len(qs.selected) > 0 {
			var labels []string
			for idx := range qs.selected {
				if idx < len(q.Options) {
					labels = append(labels, q.Options[idx].Label)
				}
			}
			b.WriteString(strings.Join(labels, ", "))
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
	b.WriteString(fmt.Sprintf("  %s1. Submit answers\n", askCursorStyle.Render("❯ ")))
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
		var ansText string
		if ans.Custom != nil && *ans.Custom != "" {
			ansText = *ans.Custom
		} else if len(ans.Selected) > 0 {
			var labels []string
			for _, idx := range ans.Selected {
				if idx < len(q.Options) {
					labels = append(labels, q.Options[idx].Label)
				}
			}
			ansText = strings.Join(labels, ", ")
		} else {
			ansText = "(no answer)"
		}
		parts = append(parts, fmt.Sprintf("%s: %s", q.Header, ansText))
	}
	return strings.Join(parts, "\n")
}
