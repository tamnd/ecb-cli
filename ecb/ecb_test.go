package ecb_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/ecb-cli/ecb"
)

const minimalSDMX = `{
  "structure": {
    "dimensions": {
      "observation": [
        {
          "id": "TIME_PERIOD",
          "values": [
            {"id": "2024-01-02"},
            {"id": "2024-01-03"}
          ]
        }
      ]
    }
  },
  "dataSets": [
    {
      "series": {
        "0:0:0:0:0": {
          "observations": {
            "0": [1.0956],
            "1": [1.0919]
          }
        }
      }
    }
  ]
}`

func newTestClient(srv *httptest.Server) *ecb.Client {
	c := ecb.NewClient()
	c.Rate = 0
	c.Retries = 3
	c.HTTP = &http.Client{Timeout: 5 * time.Second}
	// Override base URL by pointing the HTTP client at the test server.
	// We patch cfg via the exported fields only; URL is passed directly to get.
	return c
}

func TestGetRatesParsesDatesAndValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(minimalSDMX))
	}))
	defer srv.Close()

	// Build a client that talks to the test server.
	c := ecb.NewClient()
	c.Rate = 0
	c.HTTP = &http.Client{Timeout: 5 * time.Second}

	// Use the internal get path by calling GetRatesFromURL (we expose a test helper
	// via the exported method that accepts an override URL).
	// Since GetRates builds the URL internally, we use GetRatesURL to test parsing.
	recs, err := c.GetRatesURL(context.Background(), srv.URL, "USD")
	if err != nil {
		t.Fatalf("GetRatesURL: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}
	if recs[0].Date != "2024-01-02" {
		t.Errorf("recs[0].Date = %q, want 2024-01-02", recs[0].Date)
	}
	if recs[1].Date != "2024-01-03" {
		t.Errorf("recs[1].Date = %q, want 2024-01-03", recs[1].Date)
	}
	if recs[0].Rate != 1.0956 {
		t.Errorf("recs[0].Rate = %v, want 1.0956", recs[0].Rate)
	}
	if recs[1].Rate != 1.0919 {
		t.Errorf("recs[1].Rate = %v, want 1.0919", recs[1].Rate)
	}
	if recs[0].Currency != "USD" {
		t.Errorf("recs[0].Currency = %q, want USD", recs[0].Currency)
	}
}

func TestGetRatesRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(minimalSDMX))
	}))
	defer srv.Close()

	c := ecb.NewClient()
	c.Rate = 0
	c.Retries = 5
	c.HTTP = &http.Client{Timeout: 5 * time.Second}

	start := time.Now()
	recs, err := c.GetRatesURL(context.Background(), srv.URL, "USD")
	if err != nil {
		t.Fatalf("GetRatesURL after retries: %v", err)
	}
	if len(recs) != 2 {
		t.Errorf("got %d records after retries, want 2", len(recs))
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}
