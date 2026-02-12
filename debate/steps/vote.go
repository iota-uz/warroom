package steps

import (
	"fmt"
	"sort"
	"strings"

	"github.com/iota-uz/warroom/debate"
)

// VoteStep tallies votes from the final round, writes the verdict, cost report,
// and knowledge base, then transitions to PhaseComplete.
type VoteStep struct {
	Agents        *debate.AgentSet
	ModelIDLookup func(string) string // model key -> model ID for cost report
	sub           voteSub
}

type voteSub int

const (
	voteWaitVerdict  voteSub = iota // waiting for verdict persist
	voteWaitCost                    // waiting for cost report persist
	voteWaitKB                      // waiting for knowledge base persist
)

// NewVote creates a VoteStep.
func NewVote(agents *debate.AgentSet, modelIDLookup func(string) string) *VoteStep {
	return &VoteStep{Agents: agents, ModelIDLookup: modelIDLookup}
}

func (s *VoteStep) Name() string { return "verdict" }

func (s *VoteStep) Init(state *debate.State) debate.Action {
	state.StatusLine = "Tallying votes..."

	lastRound := s.Agents.RoundCount() - 1
	r4 := state.RoundResults[lastRound-1] // synthesis round
	r5 := state.RoundResults[lastRound]   // vote round

	// Build vote details.
	voteDetails := buildVoteDetails(r5)

	s.sub = voteWaitVerdict
	return debate.PersistAction{
		Op: debate.PersistVerdict,
		Data: debate.PersistVerdictData{
			R4:           r4,
			R5:           r5,
			TotalCost:    state.TotalCost(),
			VoteDetails:  voteDetails,
			VerdictTitle: s.Agents.VerdictTitle,
			SynthLabel:   s.Agents.VerdictSynthesisLabel,
			VoteLabel:    s.Agents.VerdictVoteLabel,
		},
	}
}

func (s *VoteStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.PersistResult)
	if !ok {
		state.SetError(errUnexpectedResult("VoteStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log(fmt.Sprintf("Warning: persist error in vote step: %v", r.Err))
	}

	switch s.sub {
	case voteWaitVerdict:
		s.sub = voteWaitCost
		report := state.Cost.GenerateReport(s.ModelIDLookup)
		return debate.PersistAction{
			Op: debate.PersistCostReport,
			Data: debate.PersistCostReportData{
				Report: report,
			},
		}
	case voteWaitCost:
		s.sub = voteWaitKB
		kbJSON, _ := state.KB.ToJSON()
		return debate.PersistAction{
			Op:   debate.PersistKnowledgeBase,
			Data: debate.PersistKBData{Data: kbJSON},
		}
	default:
		// All persisted — debate complete.
		state.Phase = debate.PhaseComplete
		state.StatusLine = "Debate complete."
		state.Log(fmt.Sprintf("Total cost: $%.4f", state.TotalCost()))
		return debate.DoneAction{}
	}
}

// buildVoteDetails extracts vote detail lines from the vote round results.
func buildVoteDetails(r5 map[string]string) []string {
	keys := make([]string, 0, len(r5))
	for k := range r5 {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var details []string
	for _, k := range keys {
		text := r5[k]
		first := firstVoteLine(text)
		details = append(details, fmt.Sprintf("- **%s**: %s", strings.ToUpper(k), first))
	}
	return details
}

func firstVoteLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:117] + "..."
	}
	return strings.TrimSpace(s)
}
