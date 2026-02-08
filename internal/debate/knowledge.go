package debate

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// ResearchBrief is one cached research result.
type ResearchBrief struct {
	Query       string  `json:"query"`
	Context     string  `json:"context"`
	Summary     string  `json:"summary"`
	SourceModel string  `json:"source_model"`
	Round       int     `json:"round"`
	CostUSD     float64 `json:"cost_usd"`
}

// KnowledgeBase caches warroom_search results.
type KnowledgeBase struct {
	mu     sync.Mutex
	briefs []ResearchBrief
	cache  map[string]string // normalized query -> summary
}

func NewKnowledgeBase() *KnowledgeBase {
	return &KnowledgeBase{cache: make(map[string]string)}
}

func normalizeQuery(q string) string {
	return strings.TrimSpace(strings.ToLower(strings.Join(strings.Fields(q), " ")))
}

func (kb *KnowledgeBase) Lookup(query string) string {
	kb.mu.Lock()
	defer kb.mu.Unlock()
	return kb.cache[normalizeQuery(query)]
}

func (kb *KnowledgeBase) Store(b ResearchBrief) {
	kb.mu.Lock()
	defer kb.mu.Unlock()
	kb.briefs = append(kb.briefs, b)
	kb.cache[normalizeQuery(b.Query)] = b.Summary
}

func (kb *KnowledgeBase) ToJSON() ([]byte, error) {
	kb.mu.Lock()
	defer kb.mu.Unlock()
	type brief struct {
		Query       string  `json:"query"`
		Context     string  `json:"context"`
		Summary     string  `json:"summary"`
		SourceModel string  `json:"source"`
		Round       int     `json:"round"`
		Cost        float64 `json:"cost"`
	}
	var list []brief
	for _, b := range kb.briefs {
		list = append(list, brief{b.Query, b.Context, b.Summary, b.SourceModel, b.Round, b.CostUSD})
	}
	return json.MarshalIndent(map[string]interface{}{"briefs": list, "cache": kb.cache}, "", "  ")
}

func (kb *KnowledgeBase) GetAllSummaries() string {
	kb.mu.Lock()
	defer kb.mu.Unlock()
	var parts []string
	for _, b := range kb.briefs {
		parts = append(parts, fmt.Sprintf("**[R%d|%s]** %s\n%s", b.Round, b.SourceModel, b.Query, b.Summary))
	}
	return strings.Join(parts, "\n\n---\n\n")
}
