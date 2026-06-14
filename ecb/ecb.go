// Package ecb is the library behind the ecb command line:
// the HTTP client, request shaping, and the typed data models for ECB exchange rates.
//
// The Client talks to the ECB Statistical Data Warehouse (data-api.ecb.europa.eu),
// returns SDMX-JSON responses, and decodes them into clean RateRecord values.
// It paces requests, retries transient failures, and sets an honest User-Agent.
package ecb

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"
)

const Host = "data-api.ecb.europa.eu"
const BaseURL = "https://data-api.ecb.europa.eu/service/data"

// KnownCurrencies is the fixed set of major currency codes this CLI supports.
var KnownCurrencies = []string{
	"USD", "GBP", "JPY", "CHF", "AUD", "CAD", "CNY", "SEK", "NOK", "DKK",
	"PLN", "HUF", "CZK", "RON", "BGN", "HRK", "INR", "KRW", "SGD", "HKD",
	"MXN", "BRL", "ZAR", "TRY",
}

// RateRecord is one exchange rate observation.
type RateRecord struct {
	Date     string  `json:"date" kit:"id"`
	Currency string  `json:"currency"`
	Rate     float64 `json:"rate"`
}

// Config holds all tunables for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   BaseURL,
		UserAgent: "tamnd-ecb-cli/0.1 (tamnd87@gmail.com)",
		Rate:      500 * time.Millisecond,
		Retries:   3,
		Timeout:   20 * time.Second,
	}
}

// Client talks to the ECB data API.
type Client struct {
	cfg  Config
	HTTP *http.Client
	// exported for newClient in domain.go to set
	UserAgent string
	Rate      time.Duration
	Retries   int

	last time.Time
}

// NewClient returns a Client with DefaultConfig settings.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		cfg:       cfg,
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		UserAgent: cfg.UserAgent,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
}

// GetRates returns exchange rates for a currency pair.
// freq: "D" (daily), "M" (monthly), or "A" (annual).
// start/end: date strings; empty means no bound.
// limit > 0: append lastNObservations param.
func (c *Client) GetRates(ctx context.Context, currency, freq, start, end string, limit int) ([]RateRecord, error) {
	if freq == "" {
		freq = "M"
	}
	series := freq + "." + currency + ".EUR.SP00.A"
	rawURL := c.cfg.BaseURL + "/EXR/" + series + "?format=jsondata"
	if start != "" {
		rawURL += "&startPeriod=" + start
	}
	if end != "" {
		rawURL += "&endPeriod=" + end
	}
	if limit > 0 {
		rawURL += "&lastNObservations=" + strconv.Itoa(limit)
	}

	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	return parseSDMX(body, currency)
}

// GetRatesURL fetches and parses an SDMX-JSON response from an arbitrary URL.
// This is mainly used in tests to point at a local httptest server.
func (c *Client) GetRatesURL(ctx context.Context, rawURL, currency string) ([]RateRecord, error) {
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	return parseSDMX(body, currency)
}

// GetLatest returns the most recent rate for each major currency (monthly freq).
func (c *Client) GetLatest(ctx context.Context) ([]RateRecord, error) {
	var out []RateRecord
	for _, cur := range KnownCurrencies {
		recs, err := c.GetRates(ctx, cur, "M", "", "", 1)
		if err != nil {
			// skip currencies with errors (some may not be available)
			continue
		}
		out = append(out, recs...)
	}
	return out, nil
}

// get fetches url and returns the response body. It paces and retries.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := min(time.Duration(attempt)*500*time.Millisecond, 5*time.Second)
	return d
}

// --- SDMX-JSON wire types ---

type wireSDMX struct {
	Structure wireStructure `json:"structure"`
	DataSets  []wireDataSet `json:"dataSets"`
}

type wireStructure struct {
	Dimensions wireDimensions `json:"dimensions"`
}

type wireDimensions struct {
	Observation []wireDimension `json:"observation"`
}

type wireDimension struct {
	ID     string      `json:"id"`
	Values []wireValue `json:"values"`
}

type wireValue struct {
	ID string `json:"id"`
}

type wireDataSet struct {
	Series map[string]wireSeries `json:"series"`
}

type wireSeries struct {
	Observations map[string][]float64 `json:"observations"`
}

// parseSDMX decodes an SDMX-JSON body into RateRecords for the given currency.
func parseSDMX(body []byte, currency string) ([]RateRecord, error) {
	var w wireSDMX
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("decode SDMX-JSON: %w", err)
	}

	// Find the TIME_PERIOD dimension (first observation dimension).
	var dates []string
	for _, dim := range w.Structure.Dimensions.Observation {
		if dim.ID == "TIME_PERIOD" {
			for _, v := range dim.Values {
				dates = append(dates, v.ID)
			}
			break
		}
	}
	if len(dates) == 0 {
		return nil, fmt.Errorf("no TIME_PERIOD dimension found")
	}

	if len(w.DataSets) == 0 {
		return nil, fmt.Errorf("no dataSets in response")
	}
	ds := w.DataSets[0]

	// Pick any series (usually just one for a specific currency query).
	var seriesKeys []string
	for k := range ds.Series {
		seriesKeys = append(seriesKeys, k)
	}
	sort.Strings(seriesKeys)

	var out []RateRecord
	for _, sk := range seriesKeys {
		s := ds.Series[sk]
		// Collect observation indices and sort them.
		var indices []int
		for idxStr := range s.Observations {
			idx, err := strconv.Atoi(idxStr)
			if err != nil {
				continue
			}
			indices = append(indices, idx)
		}
		sort.Ints(indices)

		for _, idx := range indices {
			if idx >= len(dates) {
				continue
			}
			vals := s.Observations[strconv.Itoa(idx)]
			if len(vals) == 0 {
				continue
			}
			out = append(out, RateRecord{
				Date:     dates[idx],
				Currency: currency,
				Rate:     vals[0],
			})
		}
	}
	return out, nil
}
