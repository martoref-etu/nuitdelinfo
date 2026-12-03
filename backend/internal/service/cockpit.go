package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// MissionProgress est une mission en cours avec son avancement.
type MissionProgress struct {
	model.Mission
	ElapsedMin   int `json:"elapsedMin"`
	RemainingMin int `json:"remainingMin"` // négatif = en retard
	Progress     int `json:"progress"`     // %
}

// CampInfo indique comment rentrer au camp.
type CampInfo struct {
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	DistanceM  *int    `json:"distanceM,omitempty"`
	BearingDeg *int    `json:"bearingDeg,omitempty"`
	Direction  string  `json:"direction,omitempty"`
}

// Cockpit est le tableau de bord de l'explorateur : tout ce qu'il doit savoir, sur un écran.
type Cockpit struct {
	Explorer      ExplorerView     `json:"explorer"`
	Level         string           `json:"level"`
	Headline      string           `json:"headline"`
	Mission       *MissionProgress `json:"mission,omitempty"`
	Camp          CampInfo         `json:"camp"`
	Weather       model.Weather    `json:"weather"`
	Alerts        []model.Alert    `json:"alerts"`
	NearbyHazards []NearbyHazard   `json:"nearbyHazards"`
}

// Cockpit assemble le tableau de bord d'un explorateur.
func (s *Service) Cockpit(ctx context.Context, explorerID string) (Cockpit, error) {
	s.mu.RLock()
	e, ok := s.st.Explorers[explorerID]
	if !ok {
		s.mu.RUnlock()
		return Cockpit{}, notFound("explorateur %q introuvable", explorerID)
	}
	now := s.now()
	c := Cockpit{
		Explorer:      s.viewLocked(e),
		Alerts:        s.openAlertsLocked(e.ID),
		NearbyHazards: []NearbyHazard{},
		Camp:          CampInfo{Lat: s.cfg.CampLat, Lon: s.cfg.CampLon},
	}
	if m, ok := s.st.Missions[e.MissionID]; ok && m.Status == model.MissionActive {
		c.Mission = progress(m, now)
	}
	lat, lon := s.cfg.CampLat, s.cfg.CampLon
	if e.Position != nil {
		lat, lon = e.Position.Lat, e.Position.Lon
		c.NearbyHazards = s.nearbyHazardsLocked(lat, lon, 3000)
		d := distanceM(lat, lon, s.cfg.CampLat, s.cfg.CampLon)
		b := bearingDeg(lat, lon, s.cfg.CampLat, s.cfg.CampLon)
		c.Camp.DistanceM = ptr(int(math.Round(d)))
		c.Camp.BearingDeg = ptr(int(math.Round(b)))
		c.Camp.Direction = cardinal(b)
	}
	s.mu.RUnlock()

	c.Weather = s.weather.get(ctx, lat, lon)
	c.Level, c.Headline = headline(c)
	return c, nil
}

func progress(m *model.Mission, now time.Time) *MissionProgress {
	p := &MissionProgress{Mission: m.Clone()}
	if m.StartedAt != nil {
		p.ElapsedMin = int(now.Sub(*m.StartedAt).Minutes())
	}
	if m.ExpectedReturn != nil {
		p.RemainingMin = int(math.Ceil(m.ExpectedReturn.Sub(now).Minutes()))
	}
	if m.DurationMin > 0 {
		p.Progress = min(100, max(0, p.ElapsedMin*100/m.DurationMin))
	}
	return p
}

// headline choisit LE message le plus important à afficher en gros.
func headline(c Cockpit) (string, string) {
	for _, a := range c.Alerts {
		if a.Severity == model.SeverityCritical {
			return LevelDanger, a.Title + " : " + a.Message
		}
	}
	for _, a := range c.Alerts {
		if a.Severity == model.SeverityWarning {
			return LevelWarning, a.Title + " : " + a.Message
		}
	}
	for _, h := range c.NearbyHazards {
		if h.Inside {
			return LevelWarning, fmt.Sprintf("Zone dangereuse (%s) autour de vous.", h.Type)
		}
	}
	if c.Mission != nil {
		end := time.Now().Add(time.Duration(max(c.Mission.RemainingMin, 0)) * time.Minute)
		for _, r := range c.Weather.Risks {
			if r.Severity == model.SeverityCritical && r.At.Before(end.Add(time.Hour)) {
				return LevelWarning, r.Message
			}
		}
		if c.Mission.RemainingMin < 0 {
			return LevelWarning, fmt.Sprintf("Retour prévu dépassé de %d min.", -c.Mission.RemainingMin)
		}
		return c.Explorer.Level, fmt.Sprintf("Mission en cours : retour au camp dans %s.", humanDuration(time.Duration(c.Mission.RemainingMin)*time.Minute))
	}
	if c.Explorer.Level != LevelOK {
		return c.Explorer.Level, "Vérifiez votre état et vos alertes."
	}
	return LevelOK, "Tout va bien."
}

// Overview est la vue d'ensemble du QG.
type Overview struct {
	Camp           CampInfo          `json:"camp"`
	Explorers      []ExplorerView    `json:"explorers"`
	ActiveMissions []MissionProgress `json:"activeMissions"`
	OpenAlerts     []model.Alert     `json:"openAlerts"`
	Hazards        []model.Hazard    `json:"hazards"`
	Counts         map[string]int    `json:"counts"`
}

// Overview renvoie la vue d'ensemble du QG.
func (s *Service) Overview() Overview {
	explorers := s.ListExplorers()
	hazards := s.ListHazards()

	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.now()
	o := Overview{
		Camp:           CampInfo{Lat: s.cfg.CampLat, Lon: s.cfg.CampLon},
		Explorers:      explorers,
		ActiveMissions: []MissionProgress{},
		OpenAlerts:     []model.Alert{},
		Hazards:        hazards,
		Counts:         map[string]int{},
	}
	for _, m := range s.st.Missions {
		if m.Status == model.MissionActive {
			o.ActiveMissions = append(o.ActiveMissions, *progress(m, now))
		}
	}
	for _, a := range s.st.Alerts {
		if a.Open() {
			o.OpenAlerts = append(o.OpenAlerts, *a)
		}
	}
	sortAlerts(o.OpenAlerts)
	for _, e := range explorers {
		o.Counts[e.Level]++
		o.Counts[string(e.Status)]++
	}
	o.Counts["explorers"] = len(explorers)
	o.Counts["activeMissions"] = len(o.ActiveMissions)
	o.Counts["openAlerts"] = len(o.OpenAlerts)
	return o
}
