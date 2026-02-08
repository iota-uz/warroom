package debate

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// pricingFunc adapts a func to PricingProvider for tests.
type pricingFunc func(modelID string) (float64, float64)

func (f pricingFunc) PriceForModel(id string) (float64, float64) { return f(id) }

// fixedPricing returns constant $1/$1 per 1M tokens for every model.
type fixedPricing struct{}

func (fixedPricing) PriceForModel(string) (inputPerM, outputPerM float64) {
	return 1.0, 1.0
}

func TestCostTracker_Record_TotalCost(t *testing.T) {
	ct := NewCostTracker()
	ct.Pricing = fixedPricing{}
	ct.Record(0, "gpt", 1000, 500)
	ct.Record(0, "opus", 2000, 1000)
	ct.Record(1, "gpt", 500, 200)
	// 1M tokens = $1 input + $1 output => 1000 input = 0.001, 500 output = 0.0005, etc.
	// Round 0: (1000+500)/1e6*1 + (2000+1000)/1e6*1 = 0.0015 + 0.003 = 0.0045
	// Round 1: (500+200)/1e6*1 = 0.0007
	// Tool estimate: 0 (no tool calls)
	got := ct.TotalCost()
	assert.InDelta(t, 0.005, got, 0.005)
	assert.LessOrEqual(t, got, 0.01)
}

func TestCostTracker_ToolCallsInTotalCost(t *testing.T) {
	ct := NewCostTracker()
	ct.Pricing = fixedPricing{}
	ct.Record(0, "gpt", 1000, 500)
	ct.ToolCallsCount = 10
	got := ct.TotalCost()
	assert.GreaterOrEqual(t, got, 0.2)
}

func TestCostTracker_GenerateReport(t *testing.T) {
	ct := NewCostTracker()
	ct.Pricing = fixedPricing{}
	ct.Record(0, "gpt", 1000, 500)
	ct.Record(1, "opus", 2000, 500)
	report := ct.GenerateReport()
	assert.Contains(t, report, "# War Room — Cost Report")
	assert.Contains(t, report, "## Round 0")
	assert.Contains(t, report, "## Round 1")
	assert.Contains(t, report, "Grand Total")
	assert.Contains(t, report, "gpt")
	assert.Contains(t, report, "opus")
}

func TestCostTracker_Reset(t *testing.T) {
	ct := NewCostTracker()
	ct.Pricing = fixedPricing{}
	ct.Record(0, "gpt", 1000, 500)
	ct.Reset()
	assert.Equal(t, 0.0, ct.TotalCost())
}

// Adversarial: pricing and record edge cases.
func TestCostTracker_Adversarial(t *testing.T) {
	t.Run("Record negative tokens does not panic", func(t *testing.T) {
		ct := NewCostTracker()
		ct.Pricing = fixedPricing{}
		ct.Record(0, "gpt", -100, -50)
		_ = ct.TotalCost()
		// No panic; negative usage may produce negative cost
	})
	t.Run("TotalCost must not be negative", func(t *testing.T) {
		ct := NewCostTracker()
		ct.Pricing = fixedPricing{}
		ct.Record(0, "gpt", 1000, 500)
		ct.Record(0, "gpt", -2000, -1000) // net negative for same model
		got := ct.TotalCost()
		assert.GreaterOrEqual(t, got, 0.0, "TotalCost must not report negative cost")
	})
	t.Run("Record zero tokens", func(t *testing.T) {
		ct := NewCostTracker()
		ct.Pricing = fixedPricing{}
		ct.Record(0, "gpt", 0, 0)
		ct.Record(0, "gpt", 0, 0)
		assert.Equal(t, 0.0, ct.TotalCost())
	})
	t.Run("GenerateReport empty usage", func(t *testing.T) {
		ct := NewCostTracker()
		ct.Pricing = fixedPricing{}
		report := ct.GenerateReport()
		assert.Contains(t, report, "Grand Total")
	})
	t.Run("Pricing returns zero", func(t *testing.T) {
		zeroPricing := func(string) (float64, float64) { return 0, 0 }
		ct := NewCostTracker()
		ct.Pricing = pricingFunc(zeroPricing)
		ct.Record(0, "gpt", 1000, 500)
		assert.Equal(t, 0.0, ct.TotalCost())
	})
}
