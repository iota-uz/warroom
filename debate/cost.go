package debate

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
)

// PricingProvider returns input and output price per 1M tokens for a model ID.
type PricingProvider interface {
	PriceForModel(modelID string) (inputPerM, outputPerM float64)
}

// Usage holds prompt and completion tokens for one model in one round.
type Usage struct {
	PromptTokens     int
	CompletionTokens int
}

// CostTracker tracks per-round, per-model token usage and generates cost reports.
// It unifies the two trackers from the old codebase (openrouter.CostTracker + debate.CostTracker).
type CostTracker struct {
	mu             sync.Mutex
	Pricing        PricingProvider
	ModelIDLookup  func(string) string // converts model key → model ID for pricing
	usage          map[int]map[string]Usage // round -> modelKey -> usage
	ToolCallsCount int

	// Aggregate token counts (replaces old openrouter.CostTracker).
	totalPromptTokens     int
	totalCompletionTokens int

	// Track models that have already been warned about pricing fallback.
	warnedModels map[string]struct{}
}

// NewCostTracker creates a new CostTracker.
func NewCostTracker() *CostTracker {
	return &CostTracker{usage: make(map[int]map[string]Usage)}
}

// Reset clears all accumulated usage.
func (c *CostTracker) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.usage = make(map[int]map[string]Usage)
	c.ToolCallsCount = 0
	c.totalPromptTokens = 0
	c.totalCompletionTokens = 0
}

// Record adds token usage for a specific round and model.
func (c *CostTracker) Record(roundN int, modelKey string, promptTokens, completionTokens int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.usage[roundN] == nil {
		c.usage[roundN] = make(map[string]Usage)
	}
	u := c.usage[roundN][modelKey]
	u.PromptTokens += promptTokens
	u.CompletionTokens += completionTokens
	c.usage[roundN][modelKey] = u
	c.totalPromptTokens += promptTokens
	c.totalCompletionTokens += completionTokens
}

// PromptTokens returns the total prompt tokens across all rounds.
func (c *CostTracker) PromptTokens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalPromptTokens
}

// CompletionTokens returns the total completion tokens across all rounds.
func (c *CostTracker) CompletionTokens() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalCompletionTokens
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
		in, out := c.Pricing.PriceForModel(modelID)
		if in == 2.0 && out == 10.0 {
			// Pricing returned defaults — likely an unknown model.
			if c.warnedModels == nil {
				c.warnedModels = make(map[string]struct{})
			}
			if _, seen := c.warnedModels[modelID]; !seen {
				c.warnedModels[modelID] = struct{}{}
				log.Printf("cost: unknown model %q — using default pricing ($2/$10 per 1M tokens)", modelID)
			}
		}
		inputPerM, outputPerM = in, out
	}
	return float64(pt)/1e6*inputPerM + float64(ct)/1e6*outputPerM
}

// ModelCost returns the accumulated cost for a single model key across all rounds.
// modelIDLookup converts a model key to a model ID for pricing lookup.
func (c *CostTracker) ModelCost(modelKey string, modelIDLookup func(string) string) float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var total float64
	modelID := modelKey
	if modelIDLookup != nil {
		modelID = modelIDLookup(modelKey)
	}
	rounds := make([]int, 0, len(c.usage))
	for r := range c.usage {
		rounds = append(rounds, r)
	}
	sort.Ints(rounds)
	for _, r := range rounds {
		if u, ok := c.usage[r][modelKey]; ok {
			total += c.getCost(modelID, u.PromptTokens, u.CompletionTokens)
		}
	}
	return total
}

// TotalCost returns the total cost across all rounds and models.
// modelIDLookup converts a model key to a model ID for pricing lookup.
func (c *CostTracker) TotalCost() float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.totalCostLocked()
}

func (c *CostTracker) totalCostLocked() float64 {
	// Sort round keys and model keys for deterministic floating-point accumulation.
	rounds := make([]int, 0, len(c.usage))
	for r := range c.usage {
		rounds = append(rounds, r)
	}
	sort.Ints(rounds)

	var total float64
	for _, r := range rounds {
		models := c.usage[r]
		keys := make([]string, 0, len(models))
		for k := range models {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, modelKey := range keys {
			u := models[modelKey]
			modelID := modelKey
			if c.ModelIDLookup != nil {
				modelID = c.ModelIDLookup(modelKey)
			}
			total += c.getCost(modelID, u.PromptTokens, u.CompletionTokens)
		}
	}
	total += float64(c.ToolCallsCount) * 5 / 1000 * 4 // estimated web search
	return total
}

// GenerateReport produces a markdown cost report.
func (c *CostTracker) GenerateReport(modelIDLookup func(string) string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var b strings.Builder
	b.WriteString("# War Room — Cost Report\n\n")
	var grandTotal float64
	var grandP, grandC int
	for roundN := 0; roundN <= 10; roundN++ {
		models, ok := c.usage[roundN]
		if !ok {
			continue
		}
		b.WriteString(fmt.Sprintf("## Round %d\n\n", roundN))
		b.WriteString("| Model | Prompt Tokens | Completion Tokens | Cost (USD) |\n")
		b.WriteString("|-------|--------------|-------------------|------------|\n")
		var roundTotal float64
		mkeys := make([]string, 0, len(models))
		for k := range models {
			mkeys = append(mkeys, k)
		}
		sort.Strings(mkeys)
		for _, modelKey := range mkeys {
			u := models[modelKey]
			mid := modelKey
			if modelIDLookup != nil {
				mid = modelIDLookup(modelKey)
			}
			cost := c.getCost(mid, u.PromptTokens, u.CompletionTokens)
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

// Usage returns the raw usage map (for testing/inspection).
func (c *CostTracker) Usage() map[int]map[string]Usage {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[int]map[string]Usage, len(c.usage))
	for k, v := range c.usage {
		m := make(map[string]Usage, len(v))
		for mk, u := range v {
			m[mk] = u
		}
		out[k] = m
	}
	return out
}
