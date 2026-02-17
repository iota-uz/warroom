package debate

// PromptContext provides the state needed for prompt assembly.
type PromptContext struct {
	Topic          string
	CurrentModelIx int
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string
	Codenames      map[string]string // model key → codename
	Agents         *AgentSet
}

// RoomPromptContext provides shared context for single-room turns.
type RoomPromptContext struct {
	Topic         string
	AnchorText    string
	RecentEvents  []TranscriptEvent
	Turn          int
	SpeakerAlias  string
	VoteIntents   []string
	ForceVote     bool
}

// PromptBuilder assembles system and user prompts for each round.
type PromptBuilder interface {
	// SystemPrompt returns the system prompt for a model in a given round.
	SystemPrompt(modelKey string, round int, ctx PromptContext) string
	// RoundPrompt returns the user prompt for a model in a given round.
	RoundPrompt(modelKey string, round int, ctx PromptContext) string
	// DiscoverySystemPrompt returns the system prompt for the discovery phase.
	DiscoverySystemPrompt() string
	// DiscoveryFirstMessage returns the first user message for discovery.
	DiscoveryFirstMessage(topic string) string
	// SummaryMessages builds the messages for round summarization.
	SummaryMessages(round int, results map[string]string, speakingOrder []string) []Message
	// AutoModMessages builds the messages for auto-moderator analysis.
	AutoModMessages(round int, results map[string]string, speakingOrder []string) []Message
	// RoomSystemPrompt returns the chat-room system prompt for one model.
	RoomSystemPrompt(modelKey string, alias string, topic string) string
	// RoomUserPrompt returns the chat-room turn prompt (anchor + recent transcript).
	RoomUserPrompt(modelKey string, ctx RoomPromptContext) string
	// VotePrompt returns the final hidden-ballot voting prompt.
	VotePrompt(modelKey string, alias string, ctx RoomPromptContext) []Message
	// VoteOptions returns positive and neutral/negative labels for outcome calculation.
	// Default strategy-like presets use YES/NO, polymarket uses BET/PASS.
	VoteOptions() (string, string)
}
