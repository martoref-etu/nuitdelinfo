// Package service contient toute la logique métier de l'assistant de l'explorateur.
//
// Elle est utilisée à la fois par l'API HTTP (contrôleurs Goyave) et par le
// serveur MCP : les deux passent par les mêmes méthodes, donc les mêmes
// vérifications.
package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	gslog "goyave.dev/goyave/v5/slog"

	"nuitdelinfo/backend/internal/model"
	"nuitdelinfo/backend/internal/store"
)

// Config de la couche métier.
type Config struct {
	DataFile    string  // chemin du fichier JSON de persistance
	CampLat     float64 // position du camp de base
	CampLon     float64
	WeatherMode string // auto (Open-Meteo puis simulation), online, offline
	SeedDemo    bool   // créer des explorateurs de démo au premier démarrage
}

// Limites mémoire : tout est borné pour que la RAM ne grossisse pas avec le temps.
const (
	maxAlerts          = 500
	maxHistoryPerUser  = 360 // ~1 h d'échantillons à 10 s
	onlineThreshold    = 2 * time.Minute
	silenceWarning     = 5 * time.Minute
	silenceCritical    = 15 * time.Minute
	immobileWarning    = 10 * time.Minute
	immobileCritical   = 20 * time.Minute
	lateGrace          = 15 * time.Minute
	vigilanceInterval  = 45 * time.Minute
	weatherCheckPeriod = 10 * time.Minute
)

// Service est le cœur de l'application.
type Service struct {
	cfg Config
	log *gslog.Logger

	mu      sync.RWMutex
	st      *store.State
	history map[string]*ring

	// demandes de test de vigilance déjà envoyées (non persisté)
	vigilanceAsked map[string]time.Time
	lastWeatherRun time.Time

	confirm confirmations

	dirty   atomic.Bool
	Events  *Broker
	weather *weatherClient
	now     func() time.Time
}

// New charge l'état depuis le disque (ou l'initialise).
func New(cfg Config, log *gslog.Logger) (*Service, error) {
	st, found, err := store.Load(cfg.DataFile)
	if err != nil {
		return nil, fmt.Errorf("chargement de %s : %w", cfg.DataFile, err)
	}
	s := &Service{
		cfg:            cfg,
		log:            log,
		st:             st,
		history:        map[string]*ring{},
		vigilanceAsked: map[string]time.Time{},
		Events:         NewBroker(),
		weather:        newWeatherClient(cfg.WeatherMode),
		now:            time.Now,
	}
	// Les modèles de mission sont toujours remis à jour depuis le code.
	for _, t := range defaultTemplates() {
		s.st.Templates[t.ID] = t
	}
	if !found && cfg.SeedDemo {
		s.seedDemo()
	}
	s.dirty.Store(true)
	return s, nil
}

// Run lance les tâches de fond (sauvegarde, surveillance) jusqu'à l'annulation du contexte.
func (s *Service) Run(ctx context.Context) {
	save := time.NewTicker(5 * time.Second)
	monitor := time.NewTicker(15 * time.Second)
	defer save.Stop()
	defer monitor.Stop()
	s.monitor(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-save.C:
			if err := s.Flush(); err != nil {
				s.log.Error(err)
			}
		case <-monitor.C:
			s.monitor(ctx)
		}
	}
}

// Flush écrit l'état sur disque s'il a changé.
func (s *Service) Flush() error {
	if !s.dirty.Swap(false) {
		return nil
	}
	s.mu.RLock()
	data, err := json.Marshal(s.st)
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	if err := store.Save(s.cfg.DataFile, data); err != nil {
		s.dirty.Store(true)
		return err
	}
	return nil
}

// Camp renvoie la position du camp de base.
func (s *Service) Camp() model.Position {
	return model.Position{Lat: s.cfg.CampLat, Lon: s.cfg.CampLon}
}

func (s *Service) markDirty() { s.dirty.Store(true) }

// ---------------------------------------------------------------------------
// Erreurs métier

// ErrorKind permet de traduire une erreur métier en code HTTP ou en erreur MCP.
type ErrorKind int

const (
	KindNotFound ErrorKind = iota + 1
	KindConflict
	KindInvalid
)

// Error est une erreur métier lisible par un humain (et par une IA).
type Error struct {
	Kind    ErrorKind
	Message string
	Details any
}

func (e *Error) Error() string { return e.Message }

func notFound(format string, args ...any) error {
	return &Error{Kind: KindNotFound, Message: fmt.Sprintf(format, args...)}
}

func conflict(details any, format string, args ...any) error {
	return &Error{Kind: KindConflict, Message: fmt.Sprintf(format, args...), Details: details}
}

func invalid(format string, args ...any) error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

// ---------------------------------------------------------------------------
// Utilitaires

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func ptr[T any](v T) *T { return &v }

// ring est un tampon circulaire de télémétrie, de taille fixe.
type ring struct {
	data []model.Telemetry
	next int
	full bool
}

func (r *ring) push(t model.Telemetry) {
	if r.data == nil {
		r.data = make([]model.Telemetry, maxHistoryPerUser)
	}
	r.data[r.next] = t
	r.next = (r.next + 1) % len(r.data)
	if r.next == 0 {
		r.full = true
	}
}

// last renvoie au plus n échantillons, du plus ancien au plus récent.
func (r *ring) last(n int) []model.Telemetry {
	size := r.next
	if r.full {
		size = len(r.data)
	}
	if n <= 0 || n > size {
		n = size
	}
	out := make([]model.Telemetry, 0, n)
	for i := size - n; i < size; i++ {
		idx := i
		if r.full {
			idx = (r.next + i) % len(r.data)
		}
		out = append(out, r.data[idx])
	}
	return out
}
