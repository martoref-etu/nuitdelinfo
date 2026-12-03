package service

import (
	"sync"
	"time"
)

// Types d'événements temps réel (diffusés en SSE au QG et aux explorateurs).
const (
	EventExplorer         = "explorer"
	EventMission          = "mission"
	EventAlert            = "alert"
	EventHazard           = "hazard"
	EventVigilanceRequest = "vigilance_request"
)

// Event est un événement temps réel.
type Event struct {
	Type       string    `json:"type"`
	ExplorerID string    `json:"explorerId,omitempty"`
	At         time.Time `json:"at"`
	Data       any       `json:"data"`
}

// Broker diffuse les événements à tous les abonnés.
// Un abonné trop lent perd des événements plutôt que de bloquer le serveur.
type Broker struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// NewBroker crée un broker vide.
func NewBroker() *Broker {
	return &Broker{subs: map[chan Event]struct{}{}}
}

// Subscribe renvoie un canal d'événements et une fonction pour se désabonner.
func (b *Broker) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 32)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
}

// Subscribers renvoie le nombre d'abonnés connectés.
func (b *Broker) Subscribers() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs)
}

// Publish envoie l'événement sans jamais bloquer.
func (b *Broker) Publish(e Event) {
	if e.At.IsZero() {
		e.At = time.Now()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- e:
		default:
		}
	}
}
