package service

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// ListHazards renvoie les dangers encore actifs, les plus récents d'abord.
func (s *Service) ListHazards() []model.Hazard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := s.now()
	out := []model.Hazard{}
	for _, h := range s.st.Hazards {
		if h.ExpiresAt.After(now) {
			out = append(out, *h)
		}
	}
	slices.SortFunc(out, func(a, b model.Hazard) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

// CreateHazardInput décrit un danger signalé.
type CreateHazardInput struct {
	Type       string
	Lat, Lon   float64
	RadiusM    int
	Note       string
	ReportedBy string // ID d'explorateur, ou vide si signalé par le QG
	TTLMinutes int
	Source     string // "ia" si signalé via le serveur MCP
}

// CreateHazard enregistre un danger et prévient immédiatement les explorateurs
// en sortie qui se trouvent dans la zone.
func (s *Service) CreateHazard(in CreateHazardInput) (model.Hazard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.ReportedBy != "" {
		if _, ok := s.st.Explorers[in.ReportedBy]; !ok {
			return model.Hazard{}, notFound("explorateur %q introuvable", in.ReportedBy)
		}
	}
	now := s.now()
	h := &model.Hazard{
		ID:         newID(),
		Type:       in.Type,
		Lat:        in.Lat,
		Lon:        in.Lon,
		RadiusM:    cmpOr(in.RadiusM, 200),
		Note:       strings.TrimSpace(in.Note),
		ReportedBy: in.ReportedBy,
		Source:     in.Source,
		CreatedAt:  now,
		ExpiresAt:  now.Add(time.Duration(cmpOr(in.TTLMinutes, 24*60)) * time.Minute),
	}
	s.st.Hazards[h.ID] = h
	s.markDirty()
	s.Events.Publish(Event{Type: EventHazard, Data: *h})
	for _, e := range s.st.Explorers {
		if e.ID == in.ReportedBy {
			continue
		}
		for _, a := range s.hazardProximityLocked(e) {
			a.ExplorerID, a.MissionID = e.ID, e.MissionID
			s.raiseLocked(a)
		}
	}
	return *h, nil
}

// DeleteHazard supprime un danger (fausse alerte, zone sécurisée…).
func (s *Service) DeleteHazard(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.st.Hazards[id]
	if !ok {
		return notFound("danger %q introuvable", id)
	}
	delete(s.st.Hazards, id)
	for _, e := range s.st.Explorers {
		s.resolveLocked("hazard:" + id + ":" + e.ID)
	}
	s.markDirty()
	h.ExpiresAt = s.now()
	s.Events.Publish(Event{Type: EventHazard, Data: *h})
	return nil
}

// NearbyHazard est un danger avec sa distance par rapport à l'explorateur.
type NearbyHazard struct {
	model.Hazard
	DistanceM int    `json:"distanceM"`
	Direction string `json:"direction"`
	Inside    bool   `json:"inside"`
}

// nearbyHazardsLocked renvoie les dangers actifs à moins de maxM mètres.
func (s *Service) nearbyHazardsLocked(lat, lon, maxM float64) []NearbyHazard {
	now := s.now()
	out := []NearbyHazard{}
	for _, h := range s.st.Hazards {
		if !h.ExpiresAt.After(now) {
			continue
		}
		d := distanceM(lat, lon, h.Lat, h.Lon)
		if d > maxM {
			continue
		}
		out = append(out, NearbyHazard{
			Hazard:    *h,
			DistanceM: int(math.Round(d)),
			Direction: cardinal(bearingDeg(lat, lon, h.Lat, h.Lon)),
			Inside:    d <= float64(h.RadiusM),
		})
	}
	slices.SortFunc(out, func(a, b NearbyHazard) int { return a.DistanceM - b.DistanceM })
	return out
}

// hazardProximityLocked génère une alerte par danger dans lequel l'explorateur se trouve.
func (s *Service) hazardProximityLocked(e *model.Explorer) []model.Alert {
	if e.Position == nil || e.Status != model.StatusOut {
		return nil
	}
	var out []model.Alert
	for _, h := range s.nearbyHazardsLocked(e.Position.Lat, e.Position.Lon, 5000) {
		if !h.Inside {
			continue
		}
		msg := fmt.Sprintf("%s se trouve dans une zone signalée « %s » (à %d m du centre, rayon %d m).", e.Name, h.Type, h.DistanceM, h.RadiusM)
		if h.Note != "" {
			msg += " Note : " + h.Note
		}
		out = append(out, model.Alert{
			Type: model.AlertHazard, Severity: model.SeverityWarning, Key: "hazard:" + h.ID + ":" + e.ID,
			Title: "Zone dangereuse : " + h.Type, Message: msg,
		})
	}
	return out
}

// purgeHazardsLocked supprime les dangers expirés depuis plus d'une heure.
func (s *Service) purgeHazardsLocked() {
	limit := s.now().Add(-time.Hour)
	for id, h := range s.st.Hazards {
		if h.ExpiresAt.Before(limit) {
			delete(s.st.Hazards, id)
			s.markDirty()
		}
	}
}
