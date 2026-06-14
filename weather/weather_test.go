package weather_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/weather-cli/weather"
)

const pointsJSON = `{
  "properties": {
    "forecast": "%s/forecast",
    "forecastHourly": "%s/hourly",
    "gridId": "LWX",
    "gridX": 97,
    "gridY": 71
  }
}`

const forecastJSON = `{
  "properties": {
    "periods": [
      {
        "number": 1,
        "name": "Tonight",
        "startTime": "2024-01-15T18:00:00-05:00",
        "endTime": "2024-01-16T06:00:00-05:00",
        "isDaytime": false,
        "temperature": 32,
        "temperatureUnit": "F",
        "windSpeed": "10 mph",
        "windDirection": "NW",
        "shortForecast": "Mostly Cloudy",
        "detailedForecast": "Mostly cloudy, with a low around 32."
      }
    ]
  }
}`

const alertsJSON = `{
  "features": [
    {
      "properties": {
        "@id": "https://api.weather.gov/alerts/urn:oid:2.49.0.1.840.0.123",
        "event": "Winter Storm Warning",
        "severity": "Severe",
        "certainty": "Likely",
        "urgency": "Expected",
        "headline": "Winter Storm Warning issued for Virginia",
        "description": "Heavy snow expected.",
        "instruction": "Avoid travel if possible.",
        "effective": "2024-01-15T06:00:00-05:00",
        "expires": "2024-01-16T06:00:00-05:00"
      }
    }
  ]
}`

const stationsJSON = `{
  "features": [
    {
      "properties": {
        "stationIdentifier": "KIAD",
        "name": "Washington Dulles International Airport",
        "elevation": { "value": 93.0 }
      },
      "geometry": {
        "coordinates": [-77.4558, 38.9531]
      }
    }
  ]
}`

func newTestMux(t *testing.T) (*httptest.Server, *weather.Client) {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	srv = httptest.NewServer(mux)

	mux.HandleFunc("/points/", func(w http.ResponseWriter, r *http.Request) {
		body := fmt.Sprintf(pointsJSON, srv.URL, srv.URL)
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, body)
	})
	mux.HandleFunc("/forecast", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, forecastJSON)
	})
	mux.HandleFunc("/hourly", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, forecastJSON)
	})
	mux.HandleFunc("/alerts/active", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, alertsJSON)
	})
	mux.HandleFunc("/stations", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, stationsJSON)
	})

	cfg := weather.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	return srv, weather.NewClient(cfg)
}

func TestForecastTwoHopCall(t *testing.T) {
	srv, c := newTestMux(t)
	defer srv.Close()

	periods, err := c.Forecast(context.Background(), 38.8894, -77.0352)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 1 {
		t.Fatalf("len(periods) = %d, want 1", len(periods))
	}
	if periods[0].Name != "Tonight" {
		t.Errorf("Name = %q, want Tonight", periods[0].Name)
	}
	if periods[0].Temperature != 32 {
		t.Errorf("Temperature = %d, want 32", periods[0].Temperature)
	}
	if periods[0].ShortForecast != "Mostly Cloudy" {
		t.Errorf("ShortForecast = %q, want Mostly Cloudy", periods[0].ShortForecast)
	}
}

func TestHourlyCall(t *testing.T) {
	srv, c := newTestMux(t)
	defer srv.Close()

	periods, err := c.Hourly(context.Background(), 38.8894, -77.0352)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 1 {
		t.Fatalf("len(periods) = %d, want 1", len(periods))
	}
	if periods[0].TemperatureUnit != "F" {
		t.Errorf("TemperatureUnit = %q, want F", periods[0].TemperatureUnit)
	}
}

func TestAlertsParsesResponse(t *testing.T) {
	srv, c := newTestMux(t)
	defer srv.Close()

	alerts, err := c.Alerts(context.Background(), "VA")
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 1 {
		t.Fatalf("len(alerts) = %d, want 1", len(alerts))
	}
	if alerts[0].Event != "Winter Storm Warning" {
		t.Errorf("Event = %q, want Winter Storm Warning", alerts[0].Event)
	}
	if alerts[0].Severity != "Severe" {
		t.Errorf("Severity = %q, want Severe", alerts[0].Severity)
	}
}

func TestStationsParsesResponse(t *testing.T) {
	srv, c := newTestMux(t)
	defer srv.Close()

	stations, err := c.Stations(context.Background(), "VA", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(stations) != 1 {
		t.Fatalf("len(stations) = %d, want 1", len(stations))
	}
	if stations[0].StationIdentifier != "KIAD" {
		t.Errorf("StationIdentifier = %q, want KIAD", stations[0].StationIdentifier)
	}
	if stations[0].Latitude != 38.9531 {
		t.Errorf("Latitude = %v, want 38.9531", stations[0].Latitude)
	}
}

func TestRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, alertsJSON)
	}))
	defer srv.Close()

	cfg := weather.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 3
	c := weather.NewClient(cfg)

	alerts, err := c.Alerts(context.Background(), "VA")
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) == 0 {
		t.Error("expected at least one alert")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}

func TestUserAgentSent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/geo+json")
		_, _ = fmt.Fprint(w, alertsJSON)
	}))
	defer srv.Close()

	cfg := weather.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := weather.NewClient(cfg)

	_, _ = c.Alerts(context.Background(), "VA")
	if gotUA == "" {
		t.Error("User-Agent not sent")
	}
}
