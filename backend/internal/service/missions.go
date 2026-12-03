package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"nuitdelinfo/backend/internal/model"
)

// ListTemplates renvoie les modèles de mission.
func (s *Service) ListTemplates() []model.MissionTemplate {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.MissionTemplate, 0, len(s.st.Templates))
	for _, t := range s.st.Templates {
		out = append(out, *t)
	}
	slices.SortFunc(out, func(a, b model.MissionTemplate) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// GetTemplate renvoie un modèle de mission.
func (s *Service) GetTemplate(id string) (model.MissionTemplate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.st.Templates[id]
	if !ok {
		return model.MissionTemplate{}, notFound("modèle de mission %q introuvable", id)
	}
	return *t, nil
}

// MissionFilter filtre la liste des missions.
type MissionFilter struct {
	Status     string
	ExplorerID string
}

// ListMissions renvoie les missions, les plus récentes d'abord.
func (s *Service) ListMissions(f MissionFilter) []model.Mission {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []model.Mission{}
	for _, m := range s.st.Missions {
		if (f.Status != "" && m.Status != f.Status) || (f.ExplorerID != "" && m.ExplorerID != f.ExplorerID) {
			continue
		}
		out = append(out, m.Clone())
	}
	slices.SortFunc(out, func(a, b model.Mission) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

// GetMission renvoie une mission.
func (s *Service) GetMission(id string) (model.Mission, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.st.Missions[id]
	if !ok {
		return model.Mission{}, notFound("mission %q introuvable", id)
	}
	return m.Clone(), nil
}

// CreateMissionInput décrit une mission à planifier.
type CreateMissionInput struct {
	TemplateID   string
	ExplorerID   string
	Title        string
	DurationMin  int // 0 = durée par défaut du modèle
	Difficulty   int // 0 = difficulté par défaut du modèle
	PlannedStart *time.Time
	CreatedBy    string // "ia" si planifiée via le serveur MCP
}

// CreateMission planifie une mission et génère sa check-list,
// adaptée à la durée et à la difficulté.
func (s *Service) CreateMission(in CreateMissionInput) (model.Mission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.st.Templates[in.TemplateID]
	if !ok {
		return model.Mission{}, notFound("modèle de mission %q introuvable", in.TemplateID)
	}
	e, ok := s.st.Explorers[in.ExplorerID]
	if !ok {
		return model.Mission{}, notFound("explorateur %q introuvable", in.ExplorerID)
	}
	m := &model.Mission{
		ID:           newID(),
		TemplateID:   t.ID,
		Title:        strings.TrimSpace(in.Title),
		Kind:         t.Kind,
		ExplorerID:   e.ID,
		Status:       model.MissionPlanned,
		DurationMin:  cmpOr(in.DurationMin, t.DefaultDurationMin),
		Difficulty:   cmpOr(in.Difficulty, t.DefaultDifficulty),
		PlannedStart: in.PlannedStart,
		CreatedBy:    in.CreatedBy,
		CreatedAt:    s.now(),
	}
	if m.Title == "" {
		m.Title = fmt.Sprintf("%s — %s", t.Name, e.Name)
	}
	m.Checklist = buildChecklist(t, m.DurationMin, m.Difficulty)
	s.st.Missions[m.ID] = m
	s.markDirty()
	s.Events.Publish(Event{Type: EventMission, ExplorerID: e.ID, Data: m.Clone()})
	return m.Clone(), nil
}

// UpdateChecklistItem coche/décoche un élément ou y ajoute une note.
func (s *Service) UpdateChecklistItem(missionID, itemID string, done *bool, note *string) (model.Mission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.st.Missions[missionID]
	if !ok {
		return model.Mission{}, notFound("mission %q introuvable", missionID)
	}
	if m.Status == model.MissionCompleted || m.Status == model.MissionAborted {
		return model.Mission{}, conflict(nil, "la mission est %s, sa check-list ne peut plus être modifiée", m.Status)
	}
	idx := slices.IndexFunc(m.Checklist, func(it model.ChecklistItem) bool { return it.ID == itemID })
	if idx < 0 {
		return model.Mission{}, notFound("élément %q introuvable dans la check-list", itemID)
	}
	it := &m.Checklist[idx]
	if done != nil && *done != it.Done {
		it.Done = *done
		it.DoneAt = nil
		if *done {
			it.DoneAt = ptr(s.now())
		}
	}
	if note != nil {
		it.Note = strings.TrimSpace(*note)
	}
	s.markDirty()
	s.Events.Publish(Event{Type: EventMission, ExplorerID: m.ExplorerID, Data: m.Clone()})
	return m.Clone(), nil
}

// CheckResult est le résultat d'une vérification avant départ.
type CheckResult struct {
	ItemID   string `json:"itemId"`
	Label    string `json:"label"`
	Critical bool   `json:"critical"`
	Auto     string `json:"auto,omitempty"`
	OK       bool   `json:"ok"`
	Detail   string `json:"detail,omitempty"`
}

// Readiness indique si une mission peut démarrer.
type Readiness struct {
	MissionID string        `json:"missionId"`
	Ready     bool          `json:"ready"`
	Summary   string        `json:"summary"`
	Blockers  []CheckResult `json:"blockers"`
	Warnings  []CheckResult `json:"warnings"`
	Checks    []CheckResult `json:"checks"`
}

// Readiness vérifie la check-list : éléments cochés à la main et vérifications
// automatiques (batterie, GPS, réseau, météo, vigilance).
func (s *Service) Readiness(ctx context.Context, missionID string) (Readiness, error) {
	s.mu.RLock()
	m, ok := s.st.Missions[missionID]
	if !ok {
		s.mu.RUnlock()
		return Readiness{}, notFound("mission %q introuvable", missionID)
	}
	mission := m.Clone()
	var explorer model.Explorer
	if e, ok := s.st.Explorers[mission.ExplorerID]; ok {
		explorer = *e
	}
	s.mu.RUnlock()

	start := s.now()
	if mission.PlannedStart != nil && mission.PlannedStart.After(start) {
		start = *mission.PlannedStart
	}
	end := start.Add(time.Duration(mission.DurationMin) * time.Minute)

	// La météo peut nécessiter un appel réseau : on la récupère hors du verrou.
	var weather *model.Weather
	if slices.ContainsFunc(mission.Checklist, func(it model.ChecklistItem) bool { return it.Auto == model.AutoWeather }) {
		lat, lon := s.cfg.CampLat, s.cfg.CampLon
		if explorer.Position != nil {
			lat, lon = explorer.Position.Lat, explorer.Position.Lon
		}
		w := s.weather.get(ctx, lat, lon)
		weather = &w
	}

	r := Readiness{MissionID: mission.ID, Blockers: []CheckResult{}, Warnings: []CheckResult{}, Checks: []CheckResult{}}
	for _, it := range mission.Checklist {
		c := CheckResult{ItemID: it.ID, Label: it.Label, Critical: it.Critical, Auto: it.Auto, OK: it.Done}
		if it.Quantity != "" {
			c.Label += " (" + it.Quantity + ")"
		}
		if it.Auto != "" {
			if okAuto, detail, known := s.autoCheck(it.Auto, explorer, weather, start, end, mission.DurationMin); known {
				c.OK, c.Detail = okAuto, detail
			} else {
				c.Detail = detail + " — à vérifier manuellement"
			}
		}
		r.Checks = append(r.Checks, c)
		if !c.OK {
			if c.Critical {
				r.Blockers = append(r.Blockers, c)
			} else {
				r.Warnings = append(r.Warnings, c)
			}
		}
	}
	r.Ready = len(r.Blockers) == 0
	switch {
	case r.Ready && len(r.Warnings) == 0:
		r.Summary = "Tout est prêt, bonne mission !"
	case r.Ready:
		r.Summary = fmt.Sprintf("Départ possible, mais %d point(s) non critique(s) à vérifier.", len(r.Warnings))
	default:
		r.Summary = fmt.Sprintf("Départ impossible : %d point(s) critique(s) non validé(s).", len(r.Blockers))
	}
	return r, nil
}

// autoCheck évalue une vérification automatique. known=false si les données manquent.
func (s *Service) autoCheck(kind string, e model.Explorer, w *model.Weather, start, end time.Time, durationMin int) (ok bool, detail string, known bool) {
	now := s.now()
	switch kind {
	case model.AutoBattery:
		if e.Battery == nil {
			return false, "niveau de batterie inconnu", false
		}
		need := batteryNeeded(time.Duration(durationMin) * time.Minute)
		return *e.Battery >= need, fmt.Sprintf("batterie %d %%, besoin estimé %d %%", *e.Battery, need), true
	case model.AutoGPS:
		if e.Position == nil {
			return false, "aucune position GPS reçue", false
		}
		if age := now.Sub(e.Position.At); age > 5*time.Minute {
			return false, fmt.Sprintf("dernière position il y a %s", humanDuration(age)), true
		}
		if e.Position.Accuracy != nil && *e.Position.Accuracy > 100 {
			return false, fmt.Sprintf("précision insuffisante (%.0f m)", *e.Position.Accuracy), true
		}
		if e.Position.Accuracy != nil {
			return true, fmt.Sprintf("position précise à %.0f m", *e.Position.Accuracy), true
		}
		return true, "position récente", true
	case model.AutoNetwork:
		if e.LastSeenAt == nil {
			return false, "le téléphone n'a jamais contacté le QG", false
		}
		if age := now.Sub(*e.LastSeenAt); age > onlineThreshold {
			return false, fmt.Sprintf("dernier contact il y a %s", humanDuration(age)), true
		}
		return true, "liaison avec le QG active", true
	case model.AutoWeather:
		if w == nil {
			return false, "météo indisponible", false
		}
		for _, r := range w.Risks {
			if r.Severity == model.SeverityCritical && !r.At.Before(start.Add(-time.Hour)) && r.At.Before(end) {
				return false, r.Message, true
			}
		}
		return true, "pas de risque météo majeur pendant la mission (" + w.Source + ")", true
	case model.AutoVigilance:
		if e.Vigilance == nil {
			return false, "aucun test de vigilance effectué", true
		}
		if age := now.Sub(e.Vigilance.LastTestAt); age > 2*time.Hour {
			return false, fmt.Sprintf("dernier test il y a %s, à refaire", humanDuration(age)), true
		}
		if e.Vigilance.Score < 50 {
			return false, fmt.Sprintf("score de vigilance trop bas (%d/100)", e.Vigilance.Score), true
		}
		return true, fmt.Sprintf("score de vigilance %d/100", e.Vigilance.Score), true
	}
	return false, "vérification inconnue", false
}

// StartMission démarre une mission. Si des points critiques ne sont pas validés,
// le départ est refusé, sauf avec force=true et une raison (une alerte est alors
// envoyée au QG).
func (s *Service) StartMission(ctx context.Context, id string, force bool, reason string) (model.Mission, *Readiness, error) {
	r, err := s.Readiness(ctx, id)
	if err != nil {
		return model.Mission{}, nil, err
	}
	if !r.Ready && !force {
		return model.Mission{}, &r, conflict(r, "%s", r.Summary)
	}
	if !r.Ready && strings.TrimSpace(reason) == "" {
		return model.Mission{}, &r, invalid("une raison est obligatoire pour forcer un départ avec des points critiques non validés")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.st.Missions[id]
	if !ok {
		return model.Mission{}, nil, notFound("mission %q introuvable", id)
	}
	if m.Status != model.MissionPlanned {
		return model.Mission{}, nil, conflict(nil, "la mission est %s, elle ne peut pas être démarrée", m.Status)
	}
	e, ok := s.st.Explorers[m.ExplorerID]
	if !ok {
		return model.Mission{}, nil, notFound("explorateur %q introuvable", m.ExplorerID)
	}
	if e.MissionID != "" {
		if other, ok := s.st.Missions[e.MissionID]; ok && other.Status == model.MissionActive {
			return model.Mission{}, nil, conflict(nil, "%s est déjà en mission (%s)", e.Name, other.Title)
		}
	}

	now := s.now()
	m.Status = model.MissionActive
	m.StartedAt = ptr(now)
	m.ExpectedReturn = ptr(now.Add(time.Duration(m.DurationMin) * time.Minute))
	m.ForcedStart = !r.Ready
	// Les vérifications automatiques réussies sont cochées.
	for i := range m.Checklist {
		for _, c := range r.Checks {
			if c.ItemID == m.Checklist[i].ID && c.OK && !m.Checklist[i].Done {
				m.Checklist[i].Done = true
				m.Checklist[i].DoneAt = ptr(now)
			}
		}
	}
	e.MissionID = m.ID
	if m.Kind == model.KindOuting {
		e.Status = model.StatusOut
	}
	s.vigilanceAsked[e.ID] = now

	if m.ForcedStart {
		labels := make([]string, len(r.Blockers))
		for i, b := range r.Blockers {
			labels[i] = b.Label
		}
		s.raiseLocked(model.Alert{
			ExplorerID: e.ID, MissionID: m.ID, Type: model.AlertForcedStart, Severity: model.SeverityWarning,
			Title:   "Départ forcé",
			Message: fmt.Sprintf("%s est parti(e) malgré : %s. Raison : « %s »", e.Name, strings.Join(labels, ", "), strings.TrimSpace(reason)),
		})
	}
	s.markDirty()
	s.Events.Publish(Event{Type: EventMission, ExplorerID: e.ID, Data: m.Clone()})
	s.Events.Publish(Event{Type: EventExplorer, ExplorerID: e.ID, Data: s.viewLocked(e)})
	return m.Clone(), &r, nil
}

// CompleteMission termine une mission (retour au camp).
func (s *Service) CompleteMission(id string) (model.Mission, error) {
	return s.endMission(id, model.MissionCompleted, "")
}

// AbortMission annule une mission planifiée ou en cours.
func (s *Service) AbortMission(id, reason string) (model.Mission, error) {
	return s.endMission(id, model.MissionAborted, reason)
}

func (s *Service) endMission(id, status, reason string) (model.Mission, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.st.Missions[id]
	if !ok {
		return model.Mission{}, notFound("mission %q introuvable", id)
	}
	if m.Status == model.MissionCompleted || m.Status == model.MissionAborted {
		return model.Mission{}, conflict(nil, "la mission est déjà %s", m.Status)
	}
	if status == model.MissionCompleted && m.Status != model.MissionActive {
		return model.Mission{}, conflict(nil, "seule une mission en cours peut être terminée")
	}
	m.Status = status
	m.EndedAt = ptr(s.now())
	if e, ok := s.st.Explorers[m.ExplorerID]; ok && e.MissionID == m.ID {
		e.MissionID = ""
		e.Status = model.StatusCamp
		e.ImmobileSince = nil
		for _, k := range []string{"silence:", "silence-critical:", "immobile:", "immobile-critical:", "battery:", "battery-critical:"} {
			s.resolveLocked(k + e.ID)
		}
		s.resolveLocked("late:" + m.ID)
		for hid := range s.st.Hazards {
			s.resolveLocked("hazard:" + hid + ":" + e.ID)
		}
		s.Events.Publish(Event{Type: EventExplorer, ExplorerID: e.ID, Data: s.viewLocked(e)})
	}
	if reason = strings.TrimSpace(reason); reason != "" {
		m.Checklist = append(m.Checklist, model.ChecklistItem{
			ID: "annulation", Label: "Annulation : " + reason, Category: "materiel", Done: true, DoneAt: m.EndedAt,
		})
	}
	s.markDirty()
	s.Events.Publish(Event{Type: EventMission, ExplorerID: m.ExplorerID, Data: m.Clone()})
	return m.Clone(), nil
}

// ---------------------------------------------------------------------------

var difficultyFactor = map[int]float64{1: 1, 2: 1.25, 3: 1.5}

// buildChecklist génère la check-list d'une mission à partir de son modèle.
func buildChecklist(t *model.MissionTemplate, durationMin, difficulty int) []model.ChecklistItem {
	items := []model.ChecklistItem{}
	for _, ti := range t.Items {
		if ti.MinDifficulty > difficulty || ti.MinDuration > durationMin {
			continue
		}
		it := model.ChecklistItem{
			ID:       "c" + strconv.Itoa(len(items)+1),
			Label:    ti.Label,
			Category: ti.Category,
			Critical: ti.Critical,
			Auto:     ti.Auto,
		}
		if ti.PerHour > 0 {
			q := ti.PerHour * float64(durationMin) / 60 * difficultyFactor[difficulty]
			if ti.Unit == "L" {
				q = math.Ceil(q*2) / 2 // au demi-litre supérieur
			} else {
				q = math.Ceil(q)
			}
			it.Quantity = strings.Replace(strconv.FormatFloat(q, 'f', -1, 64), ".", ",", 1) + " " + ti.Unit
		}
		items = append(items, it)
	}
	return items
}

func cmpOr(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}
