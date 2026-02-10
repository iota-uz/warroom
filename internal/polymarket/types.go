package polymarket

import "encoding/json"

// JSONStringArray is a []string that can unmarshal from a JSON-encoded string (e.g. "[\"Yes\",\"No\"]").
type JSONStringArray []string

func (a *JSONStringArray) UnmarshalJSON(data []byte) error {
	// Try direct array first.
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*a = arr
		return nil
	}
	// Try as a JSON-encoded string containing an array.
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	return json.Unmarshal([]byte(s), (*[]string)(a))
}

// Market represents a single prediction market from the Gamma API.
type Market struct {
	ID            string          `json:"id"`
	Question      string          `json:"question"`
	Slug          string          `json:"slug"`
	Outcomes      JSONStringArray `json:"outcomes"`
	OutcomePrices JSONStringArray `json:"outcomePrices"`
	Volume        float64         `json:"volumeNum"`
	Liquidity     float64         `json:"liquidityNum"`
	EndDate       string          `json:"endDateIso"`
	Active        bool            `json:"active"`
	Closed        bool            `json:"closed"`
	Description   string          `json:"description"`
	ConditionID   string          `json:"conditionId"`
	QuestionID    string          `json:"questionId"`
	Volume24hr    float64         `json:"volume24hr"`
	BestBid       float64         `json:"bestBid"`
	BestAsk       float64         `json:"bestAsk"`
	StartDate     string          `json:"startDate"`
	CreatedAt     string          `json:"createdAt"`
}

// MarketEvent groups related markets under a single event.
type MarketEvent struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Slug        string   `json:"slug"`
	Description string   `json:"description"`
	Markets     []Market `json:"markets"`
	Volume      float64  `json:"volume"`
	Liquidity   float64  `json:"liquidity"`
	StartDate   string   `json:"startDate"`
	EndDate     string   `json:"endDate"`
	CreatedAt   string   `json:"createdAt"`
}
