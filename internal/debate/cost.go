package debate

import (
	"fmt"
	"strings"
	"sync"

	"github.com/iota-uz/warroom2/internal/config"
)

// PricingProvider returns input and output price per 1M tokens for a model ID.
// Used for dependency injection in tests; when nil, CostTracker uses config.ModelPricing.
type PricingProvider interface {
	PriceForModel(modelID string) (inputPerM, outputPerM float64)
}

// Usage holds prompt and completion tokens for one model in one round.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
}

// CostTracker tracks per-round, per-model usage and generates cost report.
// Pricing is optional; when nil, config.ModelPricing is used.
type CostTracker struct {
	mu             sync.Mutex
	Pricing        PricingProvider
	Usage          map[int]map[string]Usage // round -> modelKey -> usage
	ToolCallsCount int
}

func NewCostTracker() *CostTracker {
	return &CostTracker{Usage: make(map[int]map[string]Usage)}
}

func (c *CostTracker) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Usage = make(map[int]map[string]Usage)
	c.ToolCallsCount = 0
}

func (c *CostTracker) Record(roundN int, modelKey string, promptTokens, completionTokens int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Usage[roundN] == nil {
		c.Usage[roundN] = make(map[string]Usage)
	}
	u := c.Usage[roundN][modelKey]
	u.PromptTokens += promptTokens
	u.CompletionTokens += completionTokens
	c.Usage[roundN][modelKey] = u
}

func (c *CostTracker) getCost(modelID string, pt, ct int) float64 {
	if pt < 0 {
		pt = 0
	}
	if ct < 0 {
		ct = 0
	}
	inputPerM, outputPerM := 2.0, 10.0
	if c.Pricing != nil {
		inputPerM, outputPerM = c.Pricing.PriceForModel(modelID)
	} else if p, ok := config.ModelPricing[modelID]; ok {
		inputPerM, outputPerM = p[0], p[1]
	}
	return float64(pt)/1e6*inputPerM + float64(ct)/1e6*outputPerM
}

// ModelCost returns the accumulated cost for a single model across all rounds.
func (c *CostTracker) ModelCost(modelKey string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var total float64
	modelID := config.Models[modelKey]
	if modelID == "" {
		modelID = config.ModeratorModel
	}
	for _, models := range c.Usage {
		if u, ok := models[modelKey]; ok {
			total += c.getCost(modelID, u.PromptTokens, u.CompletionTokens)
		}
	}
	return total
}

func (c *CostTracker) TotalCost() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var total float64
	for rn, models := range c.Usage {
		for modelKey, u := range models {
			modelID := config.Models[modelKey]
			if modelID == "" {
				modelID = config.ModeratorModel
			}
			total += c.getCost(modelID, u.PromptTokens, u.CompletionTokens)
		}
		_ = rn
	}
	total += float64(c.ToolCallsCount) * 5 / 1000 * 4 // estimated web search
	return total
}

func (c *CostTracker) GenerateReport() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	b.WriteString("# War Room — Cost Report\n\n")
	var grandTotal float64
	var grandP, grandC int
	for roundN := 0; roundN <= 5; roundN++ {
		models, ok := c.Usage[roundN]
		if !ok {
			continue
		}
		b.WriteString(fmt.Sprintf("## Round %d\n\n", roundN))
		b.WriteString("| Model | Prompt Tokens | Completion Tokens | Cost (USD) |\n")
		b.WriteString("|-------|--------------|-------------------|------------|\n")
		var roundTotal float64
		for modelKey, u := range models {
			modelID := config.Models[modelKey]
			if modelID == "" {
				modelID = config.ModeratorModel
			}
			cost := c.getCost(modelID, u.PromptTokens, u.CompletionTokens)
			b.WriteString(fmt.Sprintf("| %s | %d | %d | $%.4f |\n", modelKey, u.PromptTokens, u.CompletionTokens, cost))
			roundTotal += cost
			grandP += u.PromptTokens
			grandC += u.CompletionTokens
		}
		b.WriteString(fmt.Sprintf("\n**Round %d total: $%.4f**\n\n", roundN, roundTotal))
		grandTotal += roundTotal
	}
	webCost := float64(c.ToolCallsCount) * 5 / 1000 * 4
	grandTotal += webCost
	b.WriteString("---\n\n")
	b.WriteString(fmt.Sprintf("**Grand Total: $%.4f**\n", grandTotal))
	b.WriteString(fmt.Sprintf("- Total prompt tokens: %d\n", grandP))
	b.WriteString(fmt.Sprintf("- Total completion tokens: %d\n", grandC))
	b.WriteString(fmt.Sprintf("- Tool calls (web search): %d\n", c.ToolCallsCount))
	b.WriteString(fmt.Sprintf("- Estimated web search cost: $%.4f\n", webCost))
	return b.String()
}
