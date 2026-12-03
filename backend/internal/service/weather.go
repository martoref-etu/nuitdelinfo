package service

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// Weather renvoie la météo et les risques pour une position.
func (s *Service) Weather(ctx context.Context, lat, lon float64) model.Weather {
	return s.weather.get(ctx, lat, lon)
}

// weatherClient interroge Open-Meteo (gratuit, sans clé) et bascule sur une
// simulation déterministe quand il n'y a pas d'accès Internet.
type weatherClient struct {
	mode   string // auto, online, offline
	http   *http.Client
	mu     sync.Mutex
	cache  map[string]weatherEntry
	failAt time.Time
}

type weatherEntry struct {
	w  model.Weather
	at time.Time
}

const (
	weatherTTL      = 10 * time.Minute
	weatherBackoff  = 5 * time.Minute
	weatherMaxCache = 128
)

func newWeatherClient(mode string) *weatherClient {
	if mode == "" {
		mode = "auto"
	}
	return &weatherClient{
		mode:  mode,
		http:  &http.Client{Timeout: 3 * time.Second},
		cache: map[string]weatherEntry{},
	}
}

func (c *weatherClient) get(ctx context.Context, lat, lon float64) model.Weather {
	// Cache par zone d'environ 5 km.
	key := fmt.Sprintf("%.2f,%.2f", math.Round(lat*20)/20, math.Round(lon*20)/20)
	now := time.Now()

	c.mu.Lock()
	if e, ok := c.cache[key]; ok && now.Sub(e.at) < weatherTTL {
		c.mu.Unlock()
		return e.w
	}
	tryOnline := c.mode == "online" || (c.mode == "auto" && now.Sub(c.failAt) > weatherBackoff)
	c.mu.Unlock()

	var w model.Weather
	var err error
	if tryOnline {
		w, err = c.fetchOpenMeteo(ctx, lat, lon)
	}
	if !tryOnline || err != nil {
		w = simulateWeather(lat, lon, now)
	}
	w.Risks = detectRisks(w.Hourly)

	c.mu.Lock()
	if err != nil {
		c.failAt = now
	}
	if len(c.cache) >= weatherMaxCache {
		clear(c.cache)
	}
	c.cache[key] = weatherEntry{w: w, at: now}
	c.mu.Unlock()
	return w
}

type openMeteoResponse struct {
	Current struct {
		Time          int64   `json:"time"`
		Temperature   float64 `json:"temperature_2m"`
		Precipitation float64 `json:"precipitation"`
		WindSpeed     float64 `json:"wind_speed_10m"`
		WeatherCode   int     `json:"weather_code"`
	} `json:"current"`
	Hourly struct {
		Time                     []int64   `json:"time"`
		Temperature              []float64 `json:"temperature_2m"`
		PrecipitationProbability []int     `json:"precipitation_probability"`
		WindSpeed                []float64 `json:"wind_speed_10m"`
		WeatherCode              []int     `json:"weather_code"`
	} `json:"hourly"`
}

func (c *weatherClient) fetchOpenMeteo(ctx context.Context, lat, lon float64) (model.Weather, error) {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', 4, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', 4, 64))
	q.Set("current", "temperature_2m,precipitation,wind_speed_10m,weather_code")
	q.Set("hourly", "temperature_2m,precipitation_probability,wind_speed_10m,weather_code")
	q.Set("forecast_hours", "12")
	q.Set("timeformat", "unixtime")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.open-meteo.com/v1/forecast?"+q.Encode(), nil)
	if err != nil {
		return model.Weather{}, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return model.Weather{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return model.Weather{}, fmt.Errorf("open-meteo : HTTP %d", res.StatusCode)
	}
	var body openMeteoResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return model.Weather{}, err
	}
	w := model.Weather{
		Source: "open-meteo",
		Lat:    lat,
		Lon:    lon,
		Current: model.WeatherHour{
			Time:        time.Unix(body.Current.Time, 0).UTC(),
			Temperature: body.Current.Temperature,
			WindSpeed:   body.Current.WindSpeed,
			Code:        body.Current.WeatherCode,
			Description: wmoDescription(body.Current.WeatherCode),
		},
	}
	h := body.Hourly
	for i := range h.Time {
		if i >= len(h.Temperature) || i >= len(h.PrecipitationProbability) || i >= len(h.WindSpeed) || i >= len(h.WeatherCode) {
			break
		}
		w.Hourly = append(w.Hourly, model.WeatherHour{
			Time:                     time.Unix(h.Time[i], 0).UTC(),
			Temperature:              h.Temperature[i],
			PrecipitationProbability: h.PrecipitationProbability[i],
			WindSpeed:                h.WindSpeed[i],
			Code:                     h.WeatherCode[i],
			Description:              wmoDescription(h.WeatherCode[i]),
		})
	}
	return w, nil
}

// simulateWeather génère une météo plausible et déterministe (hors ligne).
// Certains jours, un orage arrive quelques heures plus tard : pratique pour la démo.
func simulateWeather(lat, lon float64, now time.Time) model.Weather {
	h := fnv.New32a()
	fmt.Fprintf(h, "%.1f,%.1f,%s", lat, lon, now.UTC().Format("2006-01-02"))
	seed := h.Sum32()
	stormAt := -1
	if seed%2 == 0 {
		stormAt = 2 + int(seed/2%6) // orage dans 2 à 7 h
	}

	base := now.UTC().Truncate(time.Hour)
	w := model.Weather{Source: "simulation", Lat: lat, Lon: lon}
	for i := 0; i <= 12; i++ {
		t := base.Add(time.Duration(i) * time.Hour)
		hour := float64(t.Hour()) + 1 // ~UTC+1
		// Moyenne saisonnière (~5 °C en janvier, ~25 °C en juillet) + cycle jour/nuit.
		season := 15 - 10*math.Cos(2*math.Pi*float64(t.YearDay()-15)/365)
		temp := season + 6*math.Sin((hour-9)/24*2*math.Pi) + float64(seed%5) - 2
		wind := 12 + 6*math.Sin(hour/5) + float64(seed%7)
		prob, code := 5, 1
		switch d := i - stormAt; {
		case stormAt >= 0 && d == -1:
			prob, code, wind = 60, 3, wind+15
		case stormAt >= 0 && (d == 0 || d == 1):
			prob, code, wind, temp = 90, 95, wind+35, temp-6
		case stormAt >= 0 && d == 2:
			prob, code = 50, 61
		}
		wh := model.WeatherHour{
			Time:                     t,
			Temperature:              math.Round(temp*10) / 10,
			PrecipitationProbability: prob,
			WindSpeed:                math.Round(wind*10) / 10,
			Code:                     code,
			Description:              wmoDescription(code),
		}
		if i == 0 {
			w.Current = wh
			w.Current.Time = now.UTC()
		} else {
			w.Hourly = append(w.Hourly, wh)
		}
	}
	return w
}

// detectRisks repère les dangers météo (premier créneau de chaque type).
func detectRisks(hours []model.WeatherHour) []model.WeatherRisk {
	risks := []model.WeatherRisk{}
	seen := map[string]bool{}
	add := func(typ, sev string, h model.WeatherHour, msg string) {
		if seen[typ] {
			return
		}
		seen[typ] = true
		risks = append(risks, model.WeatherRisk{Type: typ, Severity: sev, At: h.Time, Message: msg})
	}
	for _, h := range hours {
		when := h.Time.Format("15h04") + " UTC"
		switch {
		case h.Code >= 95:
			add("orage", model.SeverityCritical, h, "Orage prévu vers "+when+" : rester à l'abri ou rentrer au camp avant.")
		case h.Code >= 61 && h.Code <= 82 && h.PrecipitationProbability >= 60:
			add("pluie", model.SeverityWarning, h, fmt.Sprintf("Pluie probable (%d %%) vers %s.", h.PrecipitationProbability, when))
		}
		switch {
		case h.WindSpeed >= 60:
			add("vent", model.SeverityCritical, h, fmt.Sprintf("Rafales à %.0f km/h vers %s.", h.WindSpeed, when))
		case h.WindSpeed >= 40:
			add("vent", model.SeverityWarning, h, fmt.Sprintf("Vent fort (%.0f km/h) vers %s.", h.WindSpeed, when))
		}
		switch {
		case h.Temperature >= 42:
			add("chaleur", model.SeverityCritical, h, fmt.Sprintf("Chaleur extrême (%.0f °C) vers %s.", h.Temperature, when))
		case h.Temperature >= 36:
			add("chaleur", model.SeverityWarning, h, fmt.Sprintf("Forte chaleur (%.0f °C) vers %s : prévoir plus d'eau.", h.Temperature, when))
		case h.Temperature <= 0:
			add("froid", model.SeverityWarning, h, fmt.Sprintf("Gel (%.0f °C) vers %s.", h.Temperature, when))
		}
	}
	return risks
}

func wmoDescription(code int) string {
	switch {
	case code == 0:
		return "Ciel dégagé"
	case code <= 2:
		return "Peu nuageux"
	case code == 3:
		return "Couvert"
	case code == 45 || code == 48:
		return "Brouillard"
	case code >= 51 && code <= 57:
		return "Bruine"
	case code >= 61 && code <= 67:
		return "Pluie"
	case code >= 71 && code <= 77:
		return "Neige"
	case code >= 80 && code <= 82:
		return "Averses"
	case code >= 85 && code <= 86:
		return "Averses de neige"
	case code >= 95:
		return "Orage"
	}
	return "Inconnu"
}
