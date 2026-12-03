// Package model contient les types métier partagés par l'API HTTP et le serveur MCP.
package model

import "time"

// ---------------------------------------------------------------------------
// Explorateurs

// ExplorerStatus indique où se trouve l'explorateur.
type ExplorerStatus string

const (
	StatusCamp ExplorerStatus = "au_camp"
	StatusOut  ExplorerStatus = "en_sortie"
)

// Activités détectées par le téléphone (accéléromètre).
const (
	ActivityImmobile = "immobile"
	ActivityWalking  = "marche"
	ActivityRunning  = "course"
)

// Position GPS.
type Position struct {
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Altitude *float64  `json:"altitude,omitempty"`
	Accuracy *float64  `json:"accuracy,omitempty"` // en mètres
	At       time.Time `json:"at"`
}

// Vigilance résume les tests de réaction de l'explorateur.
type Vigilance struct {
	Score          int       `json:"score"` // 0 (endormi) à 100 (en pleine forme)
	LastReactionMs int       `json:"lastReactionMs"`
	BaselineMs     int       `json:"baselineMs"` // référence personnelle, calculée sur les premiers tests
	Tests          int       `json:"tests"`
	LastTestAt     time.Time `json:"lastTestAt"`
}

// Explorer est une personne suivie par le QG.
//
// Les champs pointeurs (Position, Vigilance…) sont remplacés, jamais modifiés
// sur place : une copie superficielle de la structure est donc sûre.
type Explorer struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Role          string         `json:"role,omitempty"`
	Status        ExplorerStatus `json:"status"`
	MissionID     string         `json:"missionId,omitempty"`
	Position      *Position      `json:"position,omitempty"`
	Battery       *int           `json:"battery,omitempty"` // %
	Charging      bool           `json:"charging"`
	Activity      string         `json:"activity,omitempty"`
	HeartRate     *int           `json:"heartRate,omitempty"` // bpm
	Vigilance     *Vigilance     `json:"vigilance,omitempty"`
	LastSeenAt    *time.Time     `json:"lastSeenAt,omitempty"`
	ImmobileSince *time.Time     `json:"immobileSince,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

// Telemetry est un échantillon envoyé périodiquement par le téléphone.
type Telemetry struct {
	At        time.Time `json:"at"`
	Lat       *float64  `json:"lat,omitempty"`
	Lon       *float64  `json:"lon,omitempty"`
	Battery   *int      `json:"battery,omitempty"`
	Activity  string    `json:"activity,omitempty"`
	HeartRate *int      `json:"heartRate,omitempty"`
}

// ---------------------------------------------------------------------------
// Missions et check-lists

// Types de mission.
const (
	KindOuting      = "sortie"
	KindMaintenance = "maintenance"
	KindHealth      = "sante"
	KindCamp        = "camp"
)

// Vérifications automatiques possibles sur un élément de check-list.
const (
	AutoBattery   = "batterie"  // le téléphone a assez de batterie pour la durée de la mission
	AutoGPS       = "gps"       // position récente et précise
	AutoNetwork   = "reseau"    // le téléphone a communiqué avec le QG récemment
	AutoWeather   = "meteo"     // pas de risque météo majeur pendant la mission
	AutoVigilance = "vigilance" // test de vigilance récent et satisfaisant
)

// TemplateItem est un élément de check-list dans un modèle de mission.
type TemplateItem struct {
	Label         string  `json:"label"`
	Category      string  `json:"category"` // eau, alimentation, communication, securite, energie, sante, materiel
	Critical      bool    `json:"critical"`
	PerHour       float64 `json:"perHour,omitempty"` // quantité nécessaire par heure de mission
	Unit          string  `json:"unit,omitempty"`
	Auto          string  `json:"auto,omitempty"`
	MinDifficulty int     `json:"minDifficulty,omitempty"` // n'apparaît qu'à partir de cette difficulté
	MinDuration   int     `json:"minDuration,omitempty"`   // n'apparaît qu'à partir de cette durée (minutes)
}

// MissionTemplate est un protocole prédéfini (sortie, maintenance, bilan…).
type MissionTemplate struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	Kind               string         `json:"kind"`
	DefaultDurationMin int            `json:"defaultDurationMin"`
	DefaultDifficulty  int            `json:"defaultDifficulty"` // 1 facile, 2 moyenne, 3 difficile
	Items              []TemplateItem `json:"items"`
}

// Statuts de mission.
const (
	MissionPlanned   = "planifiee"
	MissionActive    = "en_cours"
	MissionCompleted = "terminee"
	MissionAborted   = "annulee"
)

// ChecklistItem est un élément de la check-list d'une mission.
type ChecklistItem struct {
	ID       string     `json:"id"`
	Label    string     `json:"label"`
	Category string     `json:"category"`
	Critical bool       `json:"critical"`
	Quantity string     `json:"quantity,omitempty"`
	Auto     string     `json:"auto,omitempty"`
	Done     bool       `json:"done"`
	DoneAt   *time.Time `json:"doneAt,omitempty"`
	Note     string     `json:"note,omitempty"`
}

// Mission est une instance de modèle affectée à un explorateur.
type Mission struct {
	ID             string          `json:"id"`
	TemplateID     string          `json:"templateId"`
	Title          string          `json:"title"`
	Kind           string          `json:"kind"`
	ExplorerID     string          `json:"explorerId"`
	Status         string          `json:"status"`
	DurationMin    int             `json:"durationMin"`
	Difficulty     int             `json:"difficulty"`
	PlannedStart   *time.Time      `json:"plannedStart,omitempty"`
	StartedAt      *time.Time      `json:"startedAt,omitempty"`
	ExpectedReturn *time.Time      `json:"expectedReturn,omitempty"`
	EndedAt        *time.Time      `json:"endedAt,omitempty"`
	ForcedStart    bool            `json:"forcedStart,omitempty"`
	CreatedBy      string          `json:"createdBy,omitempty"` // "ia" si planifiée via le serveur MCP
	Checklist      []ChecklistItem `json:"checklist"`
	CreatedAt      time.Time       `json:"createdAt"`
}

// Clone renvoie une copie indépendante (la check-list est copiée).
func (m *Mission) Clone() Mission {
	c := *m
	c.Checklist = append([]ChecklistItem(nil), m.Checklist...)
	return c
}

// ---------------------------------------------------------------------------
// Alertes et dangers

// Niveaux de gravité.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Types d'alerte.
const (
	AlertSilence     = "silence_radio"
	AlertImmobile    = "immobilite"
	AlertFall        = "chute"
	AlertSOS         = "sos"
	AlertBattery     = "batterie"
	AlertVigilance   = "vigilance"
	AlertWeather     = "meteo"
	AlertHazard      = "danger_proximite"
	AlertLate        = "retard"
	AlertForcedStart = "depart_force"
	AlertMessage     = "message_qg"
)

// Alert est un événement qui demande l'attention de l'explorateur ou du QG.
type Alert struct {
	ID             string     `json:"id"`
	ExplorerID     string     `json:"explorerId,omitempty"` // vide = diffusée à tous
	MissionID      string     `json:"missionId,omitempty"`
	Type           string     `json:"type"`
	Severity       string     `json:"severity"`
	Title          string     `json:"title"`
	Message        string     `json:"message"`
	Key            string     `json:"key,omitempty"`    // déduplication : une seule alerte ouverte par clé
	Source         string     `json:"source,omitempty"` // "ia" si créée via le serveur MCP
	CreatedAt      time.Time  `json:"createdAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
}

// Open indique si l'alerte n'a pas encore été acquittée.
func (a *Alert) Open() bool { return a.AcknowledgedAt == nil }

// Types de danger signalé.
var HazardTypes = []string{"serpent", "orage", "eboulement", "crue", "faune", "terrain", "autre"}

// Hazard est un danger géolocalisé signalé par un explorateur ou le QG.
type Hazard struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Lat        float64   `json:"lat"`
	Lon        float64   `json:"lon"`
	RadiusM    int       `json:"radiusM"`
	Note       string    `json:"note,omitempty"`
	ReportedBy string    `json:"reportedBy,omitempty"`
	Source     string    `json:"source,omitempty"` // "ia" si signalé via le serveur MCP
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

// ---------------------------------------------------------------------------
// Météo

// WeatherHour est une prévision horaire.
type WeatherHour struct {
	Time                     time.Time `json:"time"`
	Temperature              float64   `json:"temperature"`              // °C
	PrecipitationProbability int       `json:"precipitationProbability"` // %
	WindSpeed                float64   `json:"windSpeed"`                // km/h
	Code                     int       `json:"code"`                     // code WMO
	Description              string    `json:"description"`
}

// WeatherRisk est un risque détecté dans les prévisions.
type WeatherRisk struct {
	Type     string    `json:"type"` // orage, vent, chaleur, froid, pluie
	Severity string    `json:"severity"`
	At       time.Time `json:"at"`
	Message  string    `json:"message"`
}

// Weather regroupe la météo actuelle, les prévisions et les risques.
type Weather struct {
	Source  string        `json:"source"` // open-meteo ou simulation (hors ligne)
	Lat     float64       `json:"lat"`
	Lon     float64       `json:"lon"`
	Current WeatherHour   `json:"current"`
	Hourly  []WeatherHour `json:"hourly"`
	Risks   []WeatherRisk `json:"risks"`
}
