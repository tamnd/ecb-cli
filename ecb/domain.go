package ecb

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the ecb driver. It carries no state.
type Domain struct{}

// Info describes the scheme and identity for this domain.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "ecb",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "ecb",
			Short:  "A command line for ECB exchange rates.",
			Long: `A command line for ECB exchange rates.

ecb reads public data from the European Central Bank Statistical Data Warehouse
over plain HTTPS, shapes it into clean records, and prints output that pipes into
the rest of your tools. No API key required.`,
			Site: "data.ecb.europa.eu",
			Repo: "https://github.com/tamnd/ecb-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "rates",
		Group:   "read",
		Summary: "Fetch exchange rates for a currency pair",
	}, getRates)

	kit.Handle(app, kit.OpMeta{
		Name:    "latest",
		Group:   "read",
		Summary: "Latest rate for every major currency",
	}, getLatest)
}

// newClient builds the Client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type ratesInput struct {
	Currency string  `kit:"flag" help:"currency code (USD, GBP, JPY, etc.)"`
	Freq     string  `kit:"flag" help:"frequency: D=daily, M=monthly, A=annual (default M)"`
	Start    string  `kit:"flag" help:"start period (YYYY-MM-DD or YYYY-MM)"`
	End      string  `kit:"flag" help:"end period (YYYY-MM-DD or YYYY-MM)"`
	Limit    int     `kit:"flag,inherit" help:"max observations"`
	Client   *Client `kit:"inject"`
}

type latestInput struct {
	Client *Client `kit:"inject"`
}

// --- handlers ---

func getRates(ctx context.Context, in ratesInput, emit func(*RateRecord) error) error {
	currency := in.Currency
	if currency == "" {
		currency = "USD"
	}
	freq := in.Freq
	if freq == "" {
		freq = "M"
	}
	recs, err := in.Client.GetRates(ctx, currency, freq, in.Start, in.End, in.Limit)
	if err != nil {
		return err
	}
	for i := range recs {
		if err := emit(&recs[i]); err != nil {
			return err
		}
	}
	return nil
}

func getLatest(ctx context.Context, in latestInput, emit func(*RateRecord) error) error {
	recs, err := in.Client.GetLatest(ctx)
	if err != nil {
		return err
	}
	for i := range recs {
		if err := emit(&recs[i]); err != nil {
			return err
		}
	}
	return nil
}

// --- Classify / Locate ---

// Classify turns an input string into a (type, id) pair.
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	// EXR series key
	if strings.HasPrefix(input, "EXR/") {
		return "series", input, nil
	}
	// 3-letter currency code (all alpha)
	if len(input) == 3 && isAlpha(input) {
		return "currency", strings.ToUpper(input), nil
	}
	// "latest" keyword
	if strings.EqualFold(input, "latest") {
		return "query", "latest", nil
	}
	return "", "", errs.Usage("unrecognized ecb reference: %q", input)
}

// Locate returns the live https URL for a (type, id) pair.
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "currency":
		return "https://data.ecb.europa.eu/data/datasets/EXR/data/" + id + ".EUR", nil
	case "series":
		return "https://data.ecb.europa.eu/data/datasets/" + id, nil
	case "query":
		return "https://data.ecb.europa.eu/", nil
	default:
		return "", errs.Usage("ecb has no resource type %q", uriType)
	}
}

func isAlpha(s string) bool {
	for _, r := range s {
		if (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}
