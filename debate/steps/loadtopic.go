package steps

import "github.com/iota-uz/warroom/debate"

// LoadTopicStep loads a topic from a file.
type LoadTopicStep struct {
	FilePath string
}

// NewLoadTopic creates a LoadTopicStep for the given file path.
func NewLoadTopic(filePath string) *LoadTopicStep {
	return &LoadTopicStep{FilePath: filePath}
}

func (s *LoadTopicStep) Name() string { return "load-topic" }

func (s *LoadTopicStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseLoadingTopic
	state.StatusLine = "Loading topic from file..."
	return debate.LoadFileAction{FilePath: s.FilePath}
}

func (s *LoadTopicStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.FileResult)
	if !ok {
		state.SetError(errUnexpectedResult("LoadTopicStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log("Load topic file: " + r.Err.Error())
		state.SetError(r.Err)
		return debate.ErrorAction{Err: r.Err}
	}
	state.Topic = r.Content
	state.Log("Topic loaded from file: " + debate.Trunc(state.Topic, 80))
	return debate.DoneAction{}
}
