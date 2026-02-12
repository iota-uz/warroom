package polymarket

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const gammaBaseURL = "https://gamma-api.polymarket.com"

// Client fetches data from the public Polymarket Gamma API (no auth required).
type Client struct {
	http *http.Client
}

// NewClient returns a Polymarket API client.
func NewClient() *Client {
	return &Client{http: &http.Client{Timeout: 15 * time.Second}}
}

// FetchActiveMarkets returns active markets optionally filtered by tag, ordered by volume descending.
func (c *Client) FetchActiveMarkets(tag string, limit int) ([]Market, error) {
	if limit <= 0 {
		limit = 20
	}
	params := url.Values{
		"active":    {"true"},
		"closed":    {"false"},
		"_limit":    {strconv.Itoa(limit)},
		"order":     {"volume"},
		"ascending": {"false"},
	}
	if tag != "" {
		params.Set("tag_slug", tag)
	}
	return c.fetchMarkets(params)
}

// SearchMarkets searches active markets by text query.
func (c *Client) SearchMarkets(query string, limit int) ([]Market, error) {
	if limit <= 0 {
		limit = 20
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("empty search query")
	}
	params := url.Values{
		"active":    {"true"},
		"closed":    {"false"},
		"_limit":    {strconv.Itoa(limit)},
		"order":     {"volume"},
		"ascending": {"false"},
	}
	// Gamma API supports text_query for search
	params.Set("text_query", query)
	return c.fetchMarkets(params)
}

// FetchMarketBySlug returns a single market by its slug.
func (c *Client) FetchMarketBySlug(slug string) (*Market, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, fmt.Errorf("empty slug")
	}
	params := url.Values{"slug": {slug}}
	markets, err := c.fetchMarkets(params)
	if err != nil {
		return nil, err
	}
	if len(markets) == 0 {
		return nil, fmt.Errorf("market not found: %s", slug)
	}
	return &markets[0], nil
}

// FetchEventBySlug returns an event with all its sub-markets.
func (c *Client) FetchEventBySlug(slug string) (*MarketEvent, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, fmt.Errorf("empty slug")
	}
	u := gammaBaseURL + "/events?" + url.Values{"slug": {slug}}.Encode()
	body, err := c.get(u)
	if err != nil {
		return nil, fmt.Errorf("fetch event: %w", err)
	}
	var events []MarketEvent
	if err := json.Unmarshal(body, &events); err != nil {
		return nil, fmt.Errorf("decode events: %w", err)
	}
	if len(events) == 0 {
		return nil, fmt.Errorf("event not found: %s", slug)
	}
	return &events[0], nil
}

func (c *Client) fetchMarkets(params url.Values) ([]Market, error) {
	u := gammaBaseURL + "/markets?" + params.Encode()
	body, err := c.get(u)
	if err != nil {
		return nil, fmt.Errorf("fetch markets: %w", err)
	}
	var markets []Market
	if err := json.Unmarshal(body, &markets); err != nil {
		return nil, fmt.Errorf("decode markets: %w", err)
	}
	return markets, nil
}

func (c *Client) get(u string) ([]byte, error) {
	resp, err := c.http.Get(u)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, u)
	}
	return io.ReadAll(resp.Body)
}

// FormatMarket returns a human-readable summary of a market for LLM consumption.
func FormatMarket(m *Market) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("**%s**\n", m.Question))
	sb.WriteString(fmt.Sprintf("Slug: %s\n", m.Slug))
	if len(m.Outcomes) > 0 && len(m.OutcomePrices) >= len(m.Outcomes) {
		for i, outcome := range m.Outcomes {
			sb.WriteString(fmt.Sprintf("  %s: %s\n", outcome, m.OutcomePrices[i]))
		}
	}
	sb.WriteString(fmt.Sprintf("Volume: $%.0f | 24h: $%.0f | Liquidity: $%.0f\n", m.Volume, m.Volume24hr, m.Liquidity))
	if m.EndDate != "" {
		sb.WriteString(fmt.Sprintf("End: %s\n", m.EndDate))
	}
	return sb.String()
}

// FormatEvent returns a human-readable summary of an event with all sub-markets.
func FormatEvent(e *MarketEvent) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# %s\n", e.Title))
	sb.WriteString(fmt.Sprintf("Volume: $%.0f | Liquidity: $%.0f\n", e.Volume, e.Liquidity))
	sb.WriteString(fmt.Sprintf("Markets: %d\n\n", len(e.Markets)))
	for i, m := range e.Markets {
		sb.WriteString(fmt.Sprintf("## Market %d\n", i+1))
		sb.WriteString(FormatMarket(&m))
		sb.WriteString("\n")
	}
	return sb.String()
}

// FormatMarketList returns a numbered list of markets.
func FormatMarketList(markets []Market) string {
	var sb strings.Builder
	for i, m := range markets {
		sb.WriteString(fmt.Sprintf("%d. %s", i+1, FormatMarket(&m)))
		sb.WriteString("\n")
	}
	return sb.String()
}
