package service

import (
	"context"
	"fmt"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// monitor surveille en continu les explorateurs en mission, sans intervention humaine :
// silence radio, immobilité prolongée, retard, batterie, météo, tests de vigilance.
func (s *Service) monitor(ctx context.Context) {
	type target struct {
		explorerID, missionID string
		lat, lon              float64
	}
	var weatherTargets []target
	now := s.now()

	s.mu.Lock()
	s.purgeHazardsLocked()
	runWeather := now.Sub(s.lastWeatherRun) >= weatherCheckPeriod
	for _, e := range s.st.Explorers {
		m, ok := s.st.Missions[e.MissionID]
		if !ok || m.Status != model.MissionActive {
			continue
		}
		base := model.Alert{ExplorerID: e.ID, MissionID: m.ID}

		// Silence radio : le téléphone n'envoie plus rien.
		if m.Kind == model.KindOuting {
			since := *m.StartedAt
			if e.LastSeenAt != nil && e.LastSeenAt.After(since) {
				since = *e.LastSeenAt
			}
			switch silent := now.Sub(since); {
			case silent >= silenceCritical:
				a := base
				a.Type, a.Severity, a.Key = model.AlertSilence, model.SeverityCritical, "silence-critical:"+e.ID
				a.Title = "Silence radio prolongé"
				a.Message = fmt.Sprintf("Aucune nouvelle de %s depuis %s.%s", e.Name, humanDuration(silent), lastPosition(e))
				s.raiseLocked(a)
			case silent >= silenceWarning:
				a := base
				a.Type, a.Severity, a.Key = model.AlertSilence, model.SeverityWarning, "silence:"+e.ID
				a.Title = "Silence radio"
				a.Message = fmt.Sprintf("Aucune nouvelle de %s depuis %s.%s", e.Name, humanDuration(silent), lastPosition(e))
				s.raiseLocked(a)
			}
		}

		// Immobilité prolongée.
		if e.ImmobileSince != nil {
			switch still := now.Sub(*e.ImmobileSince); {
			case still >= immobileCritical:
				a := base
				a.Type, a.Severity, a.Key = model.AlertImmobile, model.SeverityCritical, "immobile-critical:"+e.ID
				a.Title = "Immobilité prolongée"
				a.Message = fmt.Sprintf("%s ne bouge plus depuis %s.%s", e.Name, humanDuration(still), lastPosition(e))
				s.raiseLocked(a)
			case still >= immobileWarning:
				a := base
				a.Type, a.Severity, a.Key = model.AlertImmobile, model.SeverityWarning, "immobile:"+e.ID
				a.Title = "Immobilité"
				a.Message = fmt.Sprintf("%s ne bouge plus depuis %s.", e.Name, humanDuration(still))
				s.raiseLocked(a)
			}
		}

		// Retard sur l'heure de retour prévue.
		if m.ExpectedReturn != nil && now.After(m.ExpectedReturn.Add(lateGrace)) {
			a := base
			a.Type, a.Severity, a.Key = model.AlertLate, model.SeverityWarning, "late:"+m.ID
			a.Title = "Retour en retard"
			a.Message = fmt.Sprintf("%s devait rentrer à %s (%s de retard).", e.Name, m.ExpectedReturn.Format("15h04"), humanDuration(now.Sub(*m.ExpectedReturn)))
			s.raiseLocked(a)
		}

		// Batterie (la mission avance, le besoin diminue mais la batterie aussi).
		for _, a := range s.batteryCheckLocked(e) {
			a.ExplorerID, a.MissionID = e.ID, m.ID
			s.raiseLocked(a)
		}

		// Test de vigilance régulier pendant les sorties.
		if m.Kind == model.KindOuting {
			last := s.vigilanceAsked[e.ID]
			if e.Vigilance != nil && e.Vigilance.LastTestAt.After(last) {
				last = e.Vigilance.LastTestAt
			}
			if now.Sub(last) >= vigilanceInterval {
				s.vigilanceAsked[e.ID] = now
				s.Events.Publish(Event{Type: EventVigilanceRequest, ExplorerID: e.ID, Data: map[string]string{
					"message": "Petit test de vigilance : touchez la cible dès qu'elle apparaît.",
				}})
			}
		}

		if runWeather && e.Position != nil && m.Kind == model.KindOuting {
			weatherTargets = append(weatherTargets, target{e.ID, m.ID, e.Position.Lat, e.Position.Lon})
		}
	}
	if runWeather {
		s.lastWeatherRun = now
	}
	s.mu.Unlock()

	// Météo : appels réseau hors du verrou.
	for _, t := range weatherTargets {
		w := s.weather.get(ctx, t.lat, t.lon)
		s.mu.Lock()
		m, ok := s.st.Missions[t.missionID]
		if ok && m.Status == model.MissionActive && m.ExpectedReturn != nil {
			for _, r := range w.Risks {
				if r.Severity != model.SeverityCritical || r.At.After(m.ExpectedReturn.Add(time.Hour)) {
					continue
				}
				s.raiseLocked(model.Alert{
					ExplorerID: t.explorerID, MissionID: t.missionID, Type: model.AlertWeather,
					Severity: model.SeverityWarning, Key: "weather:" + r.Type + ":" + t.missionID,
					Title: "Alerte météo : " + r.Type, Message: r.Message,
				})
			}
		}
		s.mu.Unlock()
	}
}

func lastPosition(e *model.Explorer) string {
	if e.Position == nil {
		return ""
	}
	return fmt.Sprintf(" Dernière position : %.5f, %.5f (%s).", e.Position.Lat, e.Position.Lon, e.Position.At.Format("15h04"))
}
