package model

import "time"

type ExplorerStatus string

const (
	StatusCamp ExplorerStatus = "au_camp"
	StatusOut  ExplorerStatus = "en_sortie"
)

const (
	ActivityImmobile = "immobile"
	ActivityWalking  = "marche"
	ActivityRunning  = "course"
)

type Position struct {
	Lat      float64   `json:"lat"`
	Lon      float64   `json:"lon"`
	Altitude *float64  `json:"altitude,omitempty"`
	Accuracy *float64  `json:"accuracy,omitempty"`
	At       time.Time `json:"at"`
}

type Vigilance struct {
	Score          int       `json:"score"`
	LastReactionMs int       `json:"lastReactionMs"`
	BaselineMs     int       `json:"baselineMs"`
	Tests          int       `json:"tests"`
	LastTestAt     time.Time `json:"lastTestAt"`
}

type Explorer struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Role          string         `json:"role,omitempty"`
	Status        ExplorerStatus `json:"status"`
	MissionID     string         `json:"missionId,omitempty"`
	Position      *Position      `json:"position,omitempty"`
	Battery       *int           `json:"battery,omitempty"`
	Charging      bool           `json:"charging"`
	Activity      string         `json:"activity,omitempty"`
	HeartRate     *int           `json:"heartRate,omitempty"`
	Vigilance     *Vigilance     `json:"vigilance,omitempty"`
	LastSeenAt    *time.Time     `json:"lastSeenAt,omitempty"`
	ImmobileSince *time.Time     `json:"immobileSince,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

type Telemetry struct {
	At        time.Time `json:"at"`
	Lat       *float64  `json:"lat,omitempty"`
	Lon       *float64  `json:"lon,omitempty"`
	Battery   *int      `json:"battery,omitempty"`
	Activity  string    `json:"activity,omitempty"`
	HeartRate *int      `json:"heartRate,omitempty"`
}

const (
	KindOuting      = "sortie"
	KindMaintenance = "maintenance"
	KindHealth      = "sante"
	KindCamp        = "camp"
)

const (
	AutoBattery   = "batterie"
	AutoGPS       = "gps"
	AutoNetwork   = "reseau"
	AutoWeather   = "meteo"
	AutoVigilance = "vigilance"
)

type TemplateItem struct {
	Label         string  `json:"label"`
	Category      string  `json:"category"`
	Critical      bool    `json:"critical"`
	PerHour       float64 `json:"perHour,omitempty"`
	Unit          string  `json:"unit,omitempty"`
	Auto          string  `json:"auto,omitempty"`
	MinDifficulty int     `json:"minDifficulty,omitempty"`
	MinDuration   int     `json:"minDuration,omitempty"`
}

type MissionTemplate struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	Kind               string         `json:"kind"`
	DefaultDurationMin int            `json:"defaultDurationMin"`
	DefaultDifficulty  int            `json:"defaultDifficulty"`
	Items              []TemplateItem `json:"items"`
}

const (
	MissionPlanned   = "planifiee"
	MissionActive    = "en_cours"
	MissionCompleted = "terminee"
	MissionAborted   = "annulee"
)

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
	CreatedBy      string          `json:"createdBy,omitempty"`
	Checklist      []ChecklistItem `json:"checklist"`
	CreatedAt      time.Time       `json:"createdAt"`
}

func (m *Mission) Clone() Mission {
	c := *m
	c.Checklist = append([]ChecklistItem(nil), m.Checklist...)
	return c
}

const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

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

type Alert struct {
	ID             string     `json:"id"`
	ExplorerID     string     `json:"explorerId,omitempty"`
	MissionID      string     `json:"missionId,omitempty"`
	Type           string     `json:"type"`
	Severity       string     `json:"severity"`
	Title          string     `json:"title"`
	Message        string     `json:"message"`
	Key            string     `json:"key,omitempty"`
	Source         string     `json:"source,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	AcknowledgedBy string     `json:"acknowledgedBy,omitempty"`
}

func (a *Alert) Open() bool { return a.AcknowledgedAt == nil }

var HazardTypes = []string{"serpent", "orage", "eboulement", "crue", "faune", "terrain", "autre"}

type Hazard struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	Lat        float64   `json:"lat"`
	Lon        float64   `json:"lon"`
	RadiusM    int       `json:"radiusM"`
	Note       string    `json:"note,omitempty"`
	ReportedBy string    `json:"reportedBy,omitempty"`
	Source     string    `json:"source,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

type WeatherHour struct {
	Time                     time.Time `json:"time"`
	Temperature              float64   `json:"temperature"`
	PrecipitationProbability int       `json:"precipitationProbability"`
	WindSpeed                float64   `json:"windSpeed"`
	Code                     int       `json:"code"`
	Description              string    `json:"description"`
}

type WeatherRisk struct {
	Type     string    `json:"type"`
	Severity string    `json:"severity"`
	At       time.Time `json:"at"`
	Message  string    `json:"message"`
}

type Weather struct {
	Source  string        `json:"source"`
	Lat     float64       `json:"lat"`
	Lon     float64       `json:"lon"`
	Current WeatherHour   `json:"current"`
	Hourly  []WeatherHour `json:"hourly"`
	Risks   []WeatherRisk `json:"risks"`
}
