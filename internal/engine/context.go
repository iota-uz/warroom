package engine

// ContextGatherer gathers relevant context from the user's environment
// before or during a debate. This enables features like scanning local files,
// browsing authenticated web resources, or pulling data from internal systems.
//
// This is a forward-looking interface; implementations will be added as the
// feature is developed. The engine will call Gather() during the discovery
// phase to enrich the debate brief with relevant context.
type ContextGatherer interface {
	// Gather collects context items relevant to the given topic.
	// Returns items that can be incorporated into the debate brief.
	Gather(topic string) ([]ContextItem, error)
}

// ContextItem represents a piece of gathered context.
type ContextItem struct {
	// Source identifies where this context came from (file path, URL, etc.).
	Source string
	// Content is the text content of the context item.
	Content string
	// Type classifies the source ("file", "url", "clipboard", "api", etc.).
	Type string
}
