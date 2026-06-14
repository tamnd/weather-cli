// Package weather exposes the US National Weather Service API as a kit Domain driver.
//
// A multi-domain host (ant) enables it with a single blank import:
//
//	import _ "github.com/tamnd/weather-cli/weather"
//
// The same Domain also builds the standalone weather binary (see cli.NewApp).
package weather

import (
	"context"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the weather driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "weather",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "weather",
			Short:  "US National Weather Service forecasts and alerts",
			Long: `weather fetches 7-day forecasts, hourly forecasts, active alerts,
and station listings from the free US National Weather Service API
(api.weather.gov). No API key required.`,
			Site: Host,
			Repo: "https://github.com/tamnd/weather-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// forecast: 7-day forecast by lat/lon
	kit.Handle(app, kit.OpMeta{
		Name:    "forecast",
		Group:   "read",
		List:    true,
		Summary: "Fetch 7-day forecast for a lat/lon coordinate (two NWS calls)",
	}, forecastOp)

	// hourly: hourly forecast by lat/lon
	kit.Handle(app, kit.OpMeta{
		Name:    "hourly",
		Group:   "read",
		List:    true,
		Summary: "Fetch hourly forecast for a lat/lon coordinate",
	}, hourlyOp)

	// alerts: active alerts by state
	kit.Handle(app, kit.OpMeta{
		Name:    "alerts",
		Group:   "read",
		List:    true,
		Summary: "Fetch active weather alerts for a US state (e.g. VA, CA)",
	}, alertsOp)

	// stations: weather stations by state
	kit.Handle(app, kit.OpMeta{
		Name:    "stations",
		Group:   "read",
		List:    true,
		Summary: "List weather stations for a US state",
	}, stationsOp)
}

// newClient builds the client from host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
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
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type forecastInput struct {
	Lat    float64 `kit:"flag" help:"latitude in decimal degrees (e.g. 38.8894)"`
	Lon    float64 `kit:"flag" help:"longitude in decimal degrees (e.g. -77.0352)"`
	Client *Client `kit:"inject"`
}

type hourlyInput struct {
	Lat    float64 `kit:"flag" help:"latitude in decimal degrees"`
	Lon    float64 `kit:"flag" help:"longitude in decimal degrees"`
	Client *Client `kit:"inject"`
}

type alertsInput struct {
	State  string  `kit:"flag" help:"US state abbreviation (e.g. VA, CA, TX)"`
	Client *Client `kit:"inject"`
}

type stationsInput struct {
	State  string  `kit:"flag" help:"US state abbreviation (e.g. VA, CA, TX)"`
	Limit  int     `kit:"flag" help:"maximum number of stations to return"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func forecastOp(ctx context.Context, in forecastInput, emit func(Period) error) error {
	periods, err := in.Client.Forecast(ctx, in.Lat, in.Lon)
	if err != nil {
		return err
	}
	for _, p := range periods {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func hourlyOp(ctx context.Context, in hourlyInput, emit func(Period) error) error {
	periods, err := in.Client.Hourly(ctx, in.Lat, in.Lon)
	if err != nil {
		return err
	}
	for _, p := range periods {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func alertsOp(ctx context.Context, in alertsInput, emit func(Alert) error) error {
	alerts, err := in.Client.Alerts(ctx, in.State)
	if err != nil {
		return err
	}
	for _, a := range alerts {
		if err := emit(a); err != nil {
			return err
		}
	}
	return nil
}

func stationsOp(ctx context.Context, in stationsInput, emit func(Station) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	stations, err := in.Client.Stations(ctx, in.State, limit)
	if err != nil {
		return err
	}
	for _, s := range stations {
		if err := emit(s); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns an input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty weather reference")
	}
	return "forecast", input, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "forecast":
		return "https://" + Host + "/points/" + id, nil
	default:
		return "", errs.Usage("weather has no resource type %q", uriType)
	}
}
