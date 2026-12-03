package service

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// Niveaux d'état global (feu tricolore du cockpit et du QG).
const (
	LevelOK      = "ok"
	LevelWarning = "attention"
	LevelDanger  = "danger"
)

// ExplorerView est un explorateur enrichi d'informations calculées.
type ExplorerView struct {
	model.Explorer
	Level           string `json:"level"`
	Online          bool   `json:"online"`
	OpenAlerts      int    `json:"openAlerts"`
	DistanceToCampM *int   `json:"distanceToCampM,omitempty"`
}

// ListExplorers renvoie tous les explorateurs, triés par nom.
func (s *Service) ListExplorers() []ExplorerView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ExplorerView, 0, len(s.st.Explorers))
	for _, e := range s.st.Explorers {
		out = append(out, s.viewLocked(e))
	}
	slices.SortFunc(out, func(a, b ExplorerView) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// GetExplorer renvoie un explorateur.
func (s *Service) GetExplorer(id string) (ExplorerView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.st.Explorers[id]
	if !ok {
		return ExplorerView{}, notFound("explorateur %q introuvable", id)
	}
	return s.viewLocked(e), nil
}

// CreateExplorer enregistre un nouvel explorateur.
func (s *Service) CreateExplorer(name, role string) model.Explorer {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := &model.Explorer{
		ID:        newID(),
		Name:      strings.TrimSpace(name),
		Role:      strings.TrimSpace(role),
		Status:    model.StatusCamp,
		CreatedAt: s.now(),
	}
	s.st.Explorers[e.ID] = e
	s.markDirty()
	s.Events.Publish(Event{Type: EventExplorer, ExplorerID: e.ID, Data: s.viewLocked(e)})
	return *e
}

// TelemetryInput est ce que le téléphone envoie périodiquement.
type TelemetryInput struct {
	Lat       *float64
	Lon       *float64
	Accuracy  *float64
	Altitude  *float64
	Battery   *int
	Charging  *bool
	Activity  string
	HeartRate *int
	Fall      bool // le téléphone a détecté une chute probable
}

// TelemetryResult est renvoyé au téléphone après un envoi de télémétrie.
type TelemetryResult struct {
	Explorer  ExplorerView  `json:"explorer"`
	NewAlerts []model.Alert `json:"newAlerts"`
}

// IngestTelemetry met à jour l'état de l'explorateur et déclenche les alertes automatiques.
func (s *Service) IngestTelemetry(id string, in TelemetryInput) (TelemetryResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.st.Explorers[id]
	if !ok {
		return TelemetryResult{}, notFound("explorateur %q introuvable", id)
	}
	now := s.now()
	var created []model.Alert
	raise := func(a model.Alert) {
		if a.ExplorerID == "" {
			a.ExplorerID = e.ID
		}
		a.MissionID = e.MissionID
		if na, isNew := s.raiseLocked(a); isNew {
			created = append(created, *na)
		}
	}

	e.LastSeenAt = ptr(now)
	s.resolveLocked("silence:" + e.ID)
	s.resolveLocked("silence-critical:" + e.ID)

	if in.Lat != nil && in.Lon != nil {
		e.Position = &model.Position{Lat: *in.Lat, Lon: *in.Lon, Accuracy: in.Accuracy, Altitude: in.Altitude, At: now}
	}
	if in.Battery != nil {
		e.Battery = ptr(*in.Battery)
	}
	if in.Charging != nil {
		e.Charging = *in.Charging
	}
	if in.HeartRate != nil {
		e.HeartRate = ptr(*in.HeartRate)
	}
	if in.Activity != "" {
		e.Activity = in.Activity
		if in.Activity == model.ActivityImmobile {
			if e.ImmobileSince == nil {
				e.ImmobileSince = ptr(now)
			}
		} else {
			e.ImmobileSince = nil
			s.resolveLocked("immobile:" + e.ID)
			s.resolveLocked("immobile-critical:" + e.ID)
		}
	}

	s.historyLocked(e.ID).push(model.Telemetry{
		At: now, Lat: in.Lat, Lon: in.Lon, Battery: in.Battery, Activity: in.Activity, HeartRate: in.HeartRate,
	})

	if in.Fall {
		raise(model.Alert{
			Type: model.AlertFall, Severity: model.SeverityCritical, Key: "fall:" + e.ID,
			Title:   "Chute détectée",
			Message: fmt.Sprintf("Le téléphone de %s a détecté une chute probable. Vérifier son état immédiatement.", e.Name),
		})
	}
	if hr := e.HeartRate; hr != nil && in.HeartRate != nil {
		if *hr > 180 || *hr < 40 {
			raise(model.Alert{
				Type: "frequence_cardiaque", Severity: model.SeverityWarning, Key: "heart:" + e.ID,
				Title:   "Fréquence cardiaque anormale",
				Message: fmt.Sprintf("%s : %d bpm.", e.Name, *hr),
			})
		} else {
			s.resolveLocked("heart:" + e.ID)
		}
	}
	for _, a := range s.batteryCheckLocked(e) {
		raise(a)
	}
	for _, a := range s.hazardProximityLocked(e) {
		raise(a)
	}

	s.markDirty()
	view := s.viewLocked(e)
	s.Events.Publish(Event{Type: EventExplorer, ExplorerID: e.ID, Data: view})
	if created == nil {
		created = []model.Alert{}
	}
	return TelemetryResult{Explorer: view, NewAlerts: created}, nil
}

// History renvoie les derniers échantillons de télémétrie (non persistés).
func (s *Service) History(id string, limit int) ([]model.Telemetry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.st.Explorers[id]; !ok {
		return nil, notFound("explorateur %q introuvable", id)
	}
	r, ok := s.history[id]
	if !ok {
		return []model.Telemetry{}, nil
	}
	return r.last(limit), nil
}

// VigilanceResult est le résultat d'un test de réaction.
type VigilanceResult struct {
	Vigilance model.Vigilance `json:"vigilance"`
	Alert     *model.Alert    `json:"alert,omitempty"`
	Verdict   string          `json:"verdict"`
}

// RecordVigilance enregistre un test de réaction.
// Les 3 premiers tests servent à calibrer le temps de référence de l'explorateur.
func (s *Service) RecordVigilance(id string, reactionMs int, missed bool) (VigilanceResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.st.Explorers[id]
	if !ok {
		return VigilanceResult{}, notFound("explorateur %q introuvable", id)
	}
	v := model.Vigilance{}
	if e.Vigilance != nil {
		v = *e.Vigilance
	}
	v.Tests++
	v.LastTestAt = s.now()
	if missed {
		v.LastReactionMs = 0
		v.Score = 0
	} else {
		v.LastReactionMs = reactionMs
		if v.Tests <= 3 || v.BaselineMs == 0 {
			n := min(v.Tests, 3)
			v.BaselineMs = (v.BaselineMs*(n-1) + reactionMs) / n
		}
		v.Score = vigilanceScore(reactionMs, v.BaselineMs)
	}
	e.Vigilance = &v
	e.LastSeenAt = ptr(s.now())

	res := VigilanceResult{Vigilance: v}
	switch {
	case v.Score < 20:
		res.Verdict = "Vigilance très faible : pause et retour au camp recommandés."
		a, _ := s.raiseLocked(model.Alert{
			ExplorerID: e.ID, MissionID: e.MissionID, Type: model.AlertVigilance, Severity: model.SeverityCritical,
			Key: "vigilance:" + e.ID, Title: "Vigilance très faible",
			Message: fmt.Sprintf("%s a un score de vigilance de %d/100 (réaction %d ms, référence %d ms).", e.Name, v.Score, v.LastReactionMs, v.BaselineMs),
		})
		res.Alert = a
	case v.Score < 40:
		res.Verdict = "Vigilance en baisse : faites une pause, buvez et mangez."
		a, _ := s.raiseLocked(model.Alert{
			ExplorerID: e.ID, MissionID: e.MissionID, Type: model.AlertVigilance, Severity: model.SeverityWarning,
			Key: "vigilance:" + e.ID, Title: "Vigilance en baisse",
			Message: fmt.Sprintf("%s a un score de vigilance de %d/100 (réaction %d ms, référence %d ms).", e.Name, v.Score, v.LastReactionMs, v.BaselineMs),
		})
		res.Alert = a
	default:
		if v.Tests <= 3 {
			res.Verdict = fmt.Sprintf("Calibrage en cours (%d/3).", v.Tests)
		} else {
			res.Verdict = "Vigilance correcte."
		}
		s.resolveLocked("vigilance:" + e.ID)
	}
	delete(s.vigilanceAsked, e.ID)
	s.markDirty()
	s.Events.Publish(Event{Type: EventExplorer, ExplorerID: e.ID, Data: s.viewLocked(e)})
	return res, nil
}

// vigilanceScore : 100 si la réaction est aussi rapide que la référence,
// 50 si elle est 1,5 fois plus lente, 0 si elle est 2 fois plus lente.
func vigilanceScore(reactionMs, baselineMs int) int {
	if baselineMs <= 0 {
		return 100
	}
	ratio := float64(reactionMs) / float64(baselineMs)
	score := 100 - (ratio-1)*100
	return int(math.Round(math.Max(0, math.Min(100, score))))
}

// SOS déclenche une alerte critique immédiate.
func (s *Service) SOS(id, message string) (model.Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.st.Explorers[id]
	if !ok {
		return model.Alert{}, notFound("explorateur %q introuvable", id)
	}
	msg := fmt.Sprintf("%s a déclenché un SOS.", e.Name)
	if m := strings.TrimSpace(message); m != "" {
		msg += " Message : « " + m + " »"
	}
	if e.Position != nil {
		msg += fmt.Sprintf(" Dernière position : %.5f, %.5f.", e.Position.Lat, e.Position.Lon)
	}
	a, _ := s.raiseLocked(model.Alert{
		ExplorerID: e.ID, MissionID: e.MissionID, Type: model.AlertSOS, Severity: model.SeverityCritical,
		Title: "SOS", Message: msg,
	})
	return *a, nil
}

// ---------------------------------------------------------------------------

func (s *Service) historyLocked(id string) *ring {
	r, ok := s.history[id]
	if !ok {
		r = &ring{}
		s.history[id] = r
	}
	return r
}

func (s *Service) viewLocked(e *model.Explorer) ExplorerView {
	v := ExplorerView{Explorer: *e, Level: LevelOK}
	v.Online = e.LastSeenAt != nil && s.now().Sub(*e.LastSeenAt) < onlineThreshold
	for _, a := range s.st.Alerts {
		if !a.Open() || a.ExplorerID != e.ID {
			continue
		}
		v.OpenAlerts++
		switch a.Severity {
		case model.SeverityCritical:
			v.Level = LevelDanger
		case model.SeverityWarning:
			if v.Level == LevelOK {
				v.Level = LevelWarning
			}
		}
	}
	if v.Level == LevelOK && e.Status == model.StatusOut && !v.Online {
		v.Level = LevelWarning
	}
	if e.Position != nil {
		v.DistanceToCampM = ptr(int(math.Round(distanceM(e.Position.Lat, e.Position.Lon, s.cfg.CampLat, s.cfg.CampLon))))
	}
	return v
}

// batteryNeeded estime le pourcentage de batterie nécessaire pour tenir
// la durée donnée (GPS + écran + radio ≈ 10 %/h, plus 15 % de marge).
func batteryNeeded(d time.Duration) int {
	return min(100, int(math.Ceil(d.Hours()*10))+15)
}

// batteryCheckLocked vérifie que la batterie tiendra jusqu'à la fin de la mission en cours.
func (s *Service) batteryCheckLocked(e *model.Explorer) []model.Alert {
	if e.Battery == nil || e.Status != model.StatusOut || e.Charging {
		s.resolveLocked("battery:" + e.ID)
		s.resolveLocked("battery-critical:" + e.ID)
		return nil
	}
	if *e.Battery > 10 {
		s.resolveLocked("battery-critical:" + e.ID)
	}
	m, ok := s.st.Missions[e.MissionID]
	if !ok || m.ExpectedReturn == nil {
		return nil
	}
	remaining := max(0, m.ExpectedReturn.Sub(s.now()))
	need := batteryNeeded(remaining)
	switch {
	case *e.Battery <= 10:
		return []model.Alert{{
			Type: model.AlertBattery, Severity: model.SeverityCritical, Key: "battery-critical:" + e.ID,
			Title:   "Batterie critique",
			Message: fmt.Sprintf("Il reste %d %% de batterie à %s. Passer en économie d'énergie et prévenir le QG.", *e.Battery, e.Name),
		}}
	case *e.Battery < need:
		return []model.Alert{{
			Type: model.AlertBattery, Severity: model.SeverityWarning, Key: "battery:" + e.ID,
			Title:   "Batterie insuffisante pour la fin de mission",
			Message: fmt.Sprintf("%d %% de batterie, environ %d %% nécessaires pour les %s restantes.", *e.Battery, need, humanDuration(remaining)),
		}}
	default:
		s.resolveLocked("battery:" + e.ID)
		return nil
	}
}

func humanDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	default:
		return fmt.Sprintf("%d h %02d", h, m)
	}
}

// FindExplorer retrouve un explorateur par son identifiant ou par son nom
// (insensible à la casse ; un début de nom suffit s'il est unique).
func (s *Service) FindExplorer(query string) (ExplorerView, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ExplorerView{}, invalid("indiquez un nom ou un identifiant d'explorateur")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e, ok := s.st.Explorers[query]; ok {
		return s.viewLocked(e), nil
	}
	var prefix []*model.Explorer
	names := make([]string, 0, len(s.st.Explorers))
	for _, e := range s.st.Explorers {
		n := strings.ToLower(e.Name)
		names = append(names, e.Name)
		if n == q {
			return s.viewLocked(e), nil
		}
		if strings.HasPrefix(n, q) {
			prefix = append(prefix, e)
		}
	}
	if len(prefix) == 1 {
		return s.viewLocked(prefix[0]), nil
	}
	slices.Sort(names)
	if len(prefix) > 1 {
		return ExplorerView{}, invalid("plusieurs explorateurs correspondent à %q : %s", query, strings.Join(names, ", "))
	}
	return ExplorerView{}, notFound("aucun explorateur ne correspond à %q (explorateurs : %s)", query, strings.Join(names, ", "))
}
