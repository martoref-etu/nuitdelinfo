package service

import (
	"slices"
	"strings"

	"nuitdelinfo/backend/internal/model"
)

type AlertFilter struct {
	Open       *bool
	ExplorerID string
	Limit      int
}

func (s *Service) ListAlerts(f AlertFilter) []model.Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []model.Alert{}
	for i := len(s.st.Alerts) - 1; i >= 0; i-- {
		a := s.st.Alerts[i]
		if f.Open != nil && a.Open() != *f.Open {
			continue
		}
		if f.ExplorerID != "" && a.ExplorerID != "" && a.ExplorerID != f.ExplorerID {
			continue
		}
		out = append(out, *a)
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
	}
	return out
}

type CreateAlertInput struct {
	ExplorerID string
	Severity   string
	Title      string
	Message    string
	Source     string
}

func (s *Service) CreateAlert(in CreateAlertInput) (model.Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if in.ExplorerID != "" {
		if _, ok := s.st.Explorers[in.ExplorerID]; !ok {
			return model.Alert{}, notFound("explorateur %q introuvable", in.ExplorerID)
		}
	}
	a, _ := s.raiseLocked(model.Alert{
		ExplorerID: in.ExplorerID,
		Type:       model.AlertMessage,
		Severity:   in.Severity,
		Title:      strings.TrimSpace(in.Title),
		Message:    strings.TrimSpace(in.Message),
		Source:     in.Source,
	})
	return *a, nil
}

func (s *Service) AckAlert(id, by string) (model.Alert, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.st.Alerts {
		if a.ID != id {
			continue
		}
		if a.Open() {
			a.AcknowledgedAt = ptr(s.now())
			a.AcknowledgedBy = by
			s.markDirty()
			s.Events.Publish(Event{Type: EventAlert, ExplorerID: a.ExplorerID, Data: *a})
		}
		return *a, nil
	}
	return model.Alert{}, notFound("alerte %q introuvable", id)
}

func (s *Service) raiseLocked(a model.Alert) (*model.Alert, bool) {
	if a.Key != "" {
		for _, existing := range s.st.Alerts {
			if existing.Key == a.Key && existing.Open() {
				return existing, false
			}
		}
	}
	a.ID = newID()
	a.CreatedAt = s.now()
	if a.Severity == "" {
		a.Severity = model.SeverityWarning
	}
	s.st.Alerts = append(s.st.Alerts, &a)
	s.trimAlertsLocked()
	s.markDirty()
	s.Events.Publish(Event{Type: EventAlert, ExplorerID: a.ExplorerID, Data: a})
	return &a, true
}

func (s *Service) resolveLocked(key string) {
	for _, a := range s.st.Alerts {
		if a.Key == key && a.Open() {
			a.AcknowledgedAt = ptr(s.now())
			a.AcknowledgedBy = "auto"
			s.markDirty()
			s.Events.Publish(Event{Type: EventAlert, ExplorerID: a.ExplorerID, Data: *a})
		}
	}
}

func (s *Service) trimAlertsLocked() {
	for len(s.st.Alerts) > maxAlerts {
		idx := slices.IndexFunc(s.st.Alerts, func(a *model.Alert) bool { return !a.Open() })
		if idx < 0 {
			idx = 0
		}
		s.st.Alerts = slices.Delete(s.st.Alerts, idx, idx+1)
	}
}

func (s *Service) openAlertsLocked(explorerID string) []model.Alert {
	out := []model.Alert{}
	for i := len(s.st.Alerts) - 1; i >= 0; i-- {
		a := s.st.Alerts[i]
		if a.Open() && (a.ExplorerID == explorerID || a.ExplorerID == "") {
			out = append(out, *a)
		}
	}
	sortAlerts(out)
	return out
}

var severityRank = map[string]int{model.SeverityCritical: 0, model.SeverityWarning: 1, model.SeverityInfo: 2}

func sortAlerts(alerts []model.Alert) {
	slices.SortStableFunc(alerts, func(a, b model.Alert) int {
		if d := severityRank[a.Severity] - severityRank[b.Severity]; d != 0 {
			return d
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
}

func (s *Service) GetAlert(id string) (model.Alert, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range s.st.Alerts {
		if a.ID == id {
			return *a, nil
		}
	}
	return model.Alert{}, notFound("alerte %q introuvable", id)
}
