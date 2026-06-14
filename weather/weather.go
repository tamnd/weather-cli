// Package weather is the library behind the weather command line:
// the HTTP client, request shaping, and the typed data models for the US
// National Weather Service API (api.weather.gov). No API key required.
package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Host is the API host this client talks to.
const Host = "api.weather.gov"

// Config holds all tunable parameters for the Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://api.weather.gov",
		UserAgent: "weather-cli/0.1.0 (github.com/tamnd/weather-cli)",
		Rate:      200 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the NWS API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// Period is one forecast period (half-day or hourly).
type Period struct {
	Number           int    `json:"number"`
	Name             string `json:"name"`
	StartTime        string `json:"startTime"`
	EndTime          string `json:"endTime"`
	IsDaytime        bool   `json:"isDaytime"`
	Temperature      int    `json:"temperature"`
	TemperatureUnit  string `json:"temperatureUnit"`
	WindSpeed        string `json:"windSpeed"`
	WindDirection    string `json:"windDirection"`
	ShortForecast    string `json:"shortForecast"`
	DetailedForecast string `json:"detailedForecast,omitempty"`
}

// Alert is an active weather alert.
type Alert struct {
	ID          string `json:"id"`
	Event       string `json:"event"`
	Severity    string `json:"severity"`
	Certainty   string `json:"certainty"`
	Urgency     string `json:"urgency"`
	Headline    string `json:"headline"`
	Description string `json:"description,omitempty"`
	Instruction string `json:"instruction,omitempty"`
	Effective   string `json:"effective"`
	Expires     string `json:"expires"`
}

// Station is a weather observation station.
type Station struct {
	StationIdentifier string  `json:"stationIdentifier"`
	Name              string  `json:"name"`
	Elevation         float64 `json:"elevation,omitempty"`
	Latitude          float64 `json:"latitude,omitempty"`
	Longitude         float64 `json:"longitude,omitempty"`
}

// --- wire types ---

type wirePoint struct {
	Properties struct {
		Forecast       string `json:"forecast"`
		ForecastHourly string `json:"forecastHourly"`
		GridId         string `json:"gridId"`
		GridX          int    `json:"gridX"`
		GridY          int    `json:"gridY"`
	} `json:"properties"`
}

type wirePeriod struct {
	Number           int    `json:"number"`
	Name             string `json:"name"`
	StartTime        string `json:"startTime"`
	EndTime          string `json:"endTime"`
	IsDaytime        bool   `json:"isDaytime"`
	Temperature      int    `json:"temperature"`
	TemperatureUnit  string `json:"temperatureUnit"`
	WindSpeed        string `json:"windSpeed"`
	WindDirection    string `json:"windDirection"`
	ShortForecast    string `json:"shortForecast"`
	DetailedForecast string `json:"detailedForecast"`
}

type wireForecast struct {
	Properties struct {
		Periods []wirePeriod `json:"periods"`
	} `json:"properties"`
}

type wireAlert struct {
	ID          string `json:"@id"`
	Event       string `json:"event"`
	Severity    string `json:"severity"`
	Certainty   string `json:"certainty"`
	Urgency     string `json:"urgency"`
	Headline    string `json:"headline"`
	Description string `json:"description"`
	Instruction string `json:"instruction"`
	Effective   string `json:"effective"`
	Expires     string `json:"expires"`
}

type wireAlertsResp struct {
	Features []struct {
		Properties wireAlert `json:"properties"`
	} `json:"features"`
}

type wireStation struct {
	StationIdentifier string `json:"stationIdentifier"`
	Name              string `json:"name"`
	Elevation         struct {
		Value float64 `json:"value"`
	} `json:"elevation"`
	Geometry *struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"geometry"`
}

type wireStationsResp struct {
	Features []struct {
		Properties wireStation `json:"properties"`
		Geometry   *struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// point resolves lat/lon to NWS grid metadata.
func (c *Client) point(ctx context.Context, lat, lon float64) (*wirePoint, error) {
	url := fmt.Sprintf("%s/points/%g,%g", c.cfg.BaseURL, lat, lon)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var wp wirePoint
	if err := json.Unmarshal(body, &wp); err != nil {
		return nil, fmt.Errorf("decode point: %w", err)
	}
	return &wp, nil
}

// Forecast fetches the 7-day forecast for the given coordinates.
// It first calls /points to resolve the forecast URL, then fetches it.
func (c *Client) Forecast(ctx context.Context, lat, lon float64) ([]Period, error) {
	pt, err := c.point(ctx, lat, lon)
	if err != nil {
		return nil, err
	}
	forecastURL := pt.Properties.Forecast
	if forecastURL == "" {
		return nil, fmt.Errorf("no forecast URL in /points response")
	}
	body, err := c.get(ctx, forecastURL)
	if err != nil {
		return nil, err
	}
	var wf wireForecast
	if err := json.Unmarshal(body, &wf); err != nil {
		return nil, fmt.Errorf("decode forecast: %w", err)
	}
	out := make([]Period, len(wf.Properties.Periods))
	for i, p := range wf.Properties.Periods {
		out[i] = Period{
			Number: p.Number, Name: p.Name,
			StartTime: p.StartTime, EndTime: p.EndTime,
			IsDaytime: p.IsDaytime, Temperature: p.Temperature,
			TemperatureUnit: p.TemperatureUnit,
			WindSpeed: p.WindSpeed, WindDirection: p.WindDirection,
			ShortForecast: p.ShortForecast, DetailedForecast: p.DetailedForecast,
		}
	}
	return out, nil
}

// Hourly fetches the hourly forecast for the given coordinates.
func (c *Client) Hourly(ctx context.Context, lat, lon float64) ([]Period, error) {
	pt, err := c.point(ctx, lat, lon)
	if err != nil {
		return nil, err
	}
	hourlyURL := pt.Properties.ForecastHourly
	if hourlyURL == "" {
		return nil, fmt.Errorf("no forecastHourly URL in /points response")
	}
	body, err := c.get(ctx, hourlyURL)
	if err != nil {
		return nil, err
	}
	var wf wireForecast
	if err := json.Unmarshal(body, &wf); err != nil {
		return nil, fmt.Errorf("decode hourly forecast: %w", err)
	}
	out := make([]Period, len(wf.Properties.Periods))
	for i, p := range wf.Properties.Periods {
		out[i] = Period{
			Number: p.Number, Name: p.Name,
			StartTime: p.StartTime, EndTime: p.EndTime,
			IsDaytime: p.IsDaytime, Temperature: p.Temperature,
			TemperatureUnit: p.TemperatureUnit,
			WindSpeed: p.WindSpeed, WindDirection: p.WindDirection,
			ShortForecast: p.ShortForecast,
		}
	}
	return out, nil
}

// Alerts fetches active weather alerts for the given US state abbreviation.
func (c *Client) Alerts(ctx context.Context, state string) ([]Alert, error) {
	url := fmt.Sprintf("%s/alerts/active?area=%s", c.cfg.BaseURL, state)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var wa wireAlertsResp
	if err := json.Unmarshal(body, &wa); err != nil {
		return nil, fmt.Errorf("decode alerts: %w", err)
	}
	out := make([]Alert, 0, len(wa.Features))
	for _, f := range wa.Features {
		p := f.Properties
		out = append(out, Alert{
			ID: p.ID, Event: p.Event,
			Severity: p.Severity, Certainty: p.Certainty, Urgency: p.Urgency,
			Headline: p.Headline, Description: p.Description,
			Instruction: p.Instruction,
			Effective: p.Effective, Expires: p.Expires,
		})
	}
	return out, nil
}

// Stations fetches weather stations for the given US state abbreviation.
func (c *Client) Stations(ctx context.Context, state string, limit int) ([]Station, error) {
	if limit <= 0 {
		limit = 10
	}
	url := fmt.Sprintf("%s/stations?state=%s&limit=%d", c.cfg.BaseURL, state, limit)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var ws wireStationsResp
	if err := json.Unmarshal(body, &ws); err != nil {
		return nil, fmt.Errorf("decode stations: %w", err)
	}
	out := make([]Station, 0, len(ws.Features))
	for _, f := range ws.Features {
		p := f.Properties
		st := Station{
			StationIdentifier: p.StationIdentifier,
			Name:              p.Name,
			Elevation:         p.Elevation.Value,
		}
		// geometry may come from feature or properties
		geom := f.Geometry
		if geom != nil && len(geom.Coordinates) >= 2 {
			st.Longitude = geom.Coordinates[0]
			st.Latitude = geom.Coordinates[1]
		}
		out = append(out, st)
	}
	return out, nil
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/geo+json")
	resp, err := c.http.Do(req)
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
	return b, err != nil, err
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
