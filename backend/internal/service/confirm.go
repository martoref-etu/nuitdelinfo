package service

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"slices"
	"sync"
	"time"
)

// Événements liés aux actions faites par une IA.
const (
	EventAIAction            = "ai_action"
	EventConfirmationRequest = "confirmation_request"
)

const (
	confirmationTTL     = 2 * time.Minute
	confirmationTries   = 3
	maxPendingConfirmed = 20
)

// PendingAction est une action sensible demandée par une IA, en attente d'une
// confirmation humaine. Le code n'est affiché que sur l'écran du QG : l'IA ne
// le connaît pas et doit le demander à l'utilisateur.
type PendingAction struct {
	ID         string    `json:"id"`
	Summary    string    `json:"summary"`
	ExplorerID string    `json:"explorerId,omitempty"`
	Code       string    `json:"code"`
	ExpiresAt  time.Time `json:"expiresAt"`

	tries int
	run   func(context.Context) (any, error)
}

type confirmations struct {
	mu      sync.Mutex
	pending map[string]*PendingAction
}

// RequestConfirmation met une action en attente et affiche son code au QG.
// Renvoie l'identifiant de la demande (sans le code).
func (s *Service) RequestConfirmation(summary, explorerID string, run func(context.Context) (any, error)) (id string, expiresAt time.Time) {
	c := &s.confirm
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		c.pending = map[string]*PendingAction{}
	}
	now := s.now()
	for k, p := range c.pending {
		if now.After(p.ExpiresAt) {
			delete(c.pending, k)
		}
	}
	if len(c.pending) >= maxPendingConfirmed {
		// On retire la plus ancienne demande.
		var oldest *PendingAction
		for _, p := range c.pending {
			if oldest == nil || p.ExpiresAt.Before(oldest.ExpiresAt) {
				oldest = p
			}
		}
		delete(c.pending, oldest.ID)
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))
	p := &PendingAction{
		ID:         newID(),
		Summary:    summary,
		ExplorerID: explorerID,
		Code:       fmt.Sprintf("%06d", n.Int64()),
		ExpiresAt:  now.Add(confirmationTTL),
		run:        run,
	}
	c.pending[p.ID] = p
	s.Events.Publish(Event{Type: EventConfirmationRequest, ExplorerID: explorerID, Data: *p})
	return p.ID, p.ExpiresAt
}

// ListConfirmations renvoie les demandes en attente (avec leur code), pour l'écran du QG.
func (s *Service) ListConfirmations() []PendingAction {
	c := &s.confirm
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.now()
	out := []PendingAction{}
	for _, p := range c.pending {
		if now.Before(p.ExpiresAt) {
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b PendingAction) int { return a.ExpiresAt.Compare(b.ExpiresAt) })
	return out
}

// Confirm exécute l'action si le code est le bon. Après 3 essais faux, la
// demande est annulée.
func (s *Service) Confirm(ctx context.Context, id, code string) (any, error) {
	c := &s.confirm
	c.mu.Lock()
	p, ok := c.pending[id]
	if !ok || s.now().After(p.ExpiresAt) {
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, notFound("demande de confirmation %q introuvable ou expirée : relancez l'action", id)
	}
	if subtle.ConstantTimeCompare([]byte(p.Code), []byte(code)) != 1 {
		p.tries++
		left := confirmationTries - p.tries
		if left <= 0 {
			delete(c.pending, id)
			c.mu.Unlock()
			return nil, invalid("code incorrect : demande annulée après %d essais", confirmationTries)
		}
		c.mu.Unlock()
		return nil, invalid("code incorrect (%d essai(s) restant(s))", left)
	}
	delete(c.pending, id)
	c.mu.Unlock()
	return p.run(ctx)
}

// ReportAIAction signale au QG une action faite par une IA (traçabilité).
func (s *Service) ReportAIAction(tool, summary string) {
	s.log.Info("Action IA", "tool", tool, "summary", summary)
	s.Events.Publish(Event{Type: EventAIAction, Data: map[string]string{"tool": tool, "summary": summary}})
}
