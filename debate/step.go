package debate

// Step is a composable state machine that represents one phase of a debate.
// Steps are self-contained: they own their internal state and communicate
// with the Runner exclusively through Action/Result pairs.
type Step interface {
	// Name returns a human-readable identifier for this step.
	Name() string
	// Init is called once when the Runner enters this step.
	// Returns the first Action to dispatch (or DoneAction to skip).
	Init(state *State) Action
	// Handle is called with the Result of the previously dispatched Action.
	// Returns the next Action (or DoneAction when the step is complete).
	Handle(state *State, result Result) Action
}

// StepDef is a factory for creating Step instances. The Pipeline holds
// an ordered list of StepDefs; the Runner calls New() to create a fresh
// Step instance for each run.
type StepDef struct {
	// StepName is the unique identifier for this step in the pipeline.
	StepName string
	// New creates a fresh Step instance. Called once per run.
	New func() Step
	// Skip optionally returns true to skip this step based on current state.
	// When nil, the step is never skipped.
	Skip func(state *State) bool
}
