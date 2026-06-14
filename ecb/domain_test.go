package ecb

import (
	"testing"
)

// These tests are offline: they exercise the URI driver's pure string functions.
// The client's HTTP behaviour is covered in ecb_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "ecb" {
		t.Errorf("Scheme = %q, want ecb", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "ecb" {
		t.Errorf("Identity.Binary = %q, want ecb", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		in   string
		typ  string
		id   string
		fail bool
	}{
		{"USD", "currency", "USD", false},
		{"usd", "currency", "USD", false},
		{"GBP", "currency", "GBP", false},
		{"EXR/M.USD.EUR.SP00.A", "series", "EXR/M.USD.EUR.SP00.A", false},
		{"latest", "query", "latest", false},
		{"LATEST", "query", "latest", false},
		{"EURUSD", "", "", true},  // 6 chars, not valid
		{"1234", "", "", true},    // not alpha
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if tc.fail {
			if err == nil {
				t.Errorf("Classify(%q) expected error, got (%q, %q, nil)", tc.in, typ, id)
			}
			continue
		}
		if err != nil {
			t.Errorf("Classify(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if typ != tc.typ {
			t.Errorf("Classify(%q).type = %q, want %q", tc.in, typ, tc.typ)
		}
		if id != tc.id {
			t.Errorf("Classify(%q).id = %q, want %q", tc.in, id, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType string
		id      string
		want    string
		fail    bool
	}{
		{"currency", "USD", "https://data.ecb.europa.eu/data/datasets/EXR/data/USD.EUR", false},
		{"series", "EXR/M.USD.EUR.SP00.A", "https://data.ecb.europa.eu/data/datasets/EXR/M.USD.EUR.SP00.A", false},
		{"query", "latest", "https://data.ecb.europa.eu/", false},
		{"unknown", "foo", "", true},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if tc.fail {
			if err == nil {
				t.Errorf("Locate(%q, %q) expected error, got %q", tc.uriType, tc.id, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Locate(%q, %q) unexpected error: %v", tc.uriType, tc.id, err)
			continue
		}
		if got != tc.want {
			t.Errorf("Locate(%q, %q) = %q, want %q", tc.uriType, tc.id, got, tc.want)
		}
	}
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.BaseURL != BaseURL {
		t.Errorf("DefaultConfig().BaseURL = %q, want %q", cfg.BaseURL, BaseURL)
	}
	if cfg.Retries != 3 {
		t.Errorf("DefaultConfig().Retries = %d, want 3", cfg.Retries)
	}
	if cfg.Rate == 0 {
		t.Error("DefaultConfig().Rate is zero")
	}
	if cfg.Timeout == 0 {
		t.Error("DefaultConfig().Timeout is zero")
	}
}

func TestKnownCurrencies(t *testing.T) {
	if len(KnownCurrencies) == 0 {
		t.Error("KnownCurrencies is empty")
	}
	found := false
	for _, c := range KnownCurrencies {
		if c == "USD" {
			found = true
			break
		}
	}
	if !found {
		t.Error("KnownCurrencies does not contain USD")
	}
}
