package controller

import (
	"net/http"

	"goyave.dev/goyave/v5"
	v "goyave.dev/goyave/v5/validation"

	"nuitdelinfo/backend/internal/model"
	"nuitdelinfo/backend/internal/service"
)

// Alert gère les alertes et les dangers signalés.
type Alert struct{ base }

// NewAlert crée le contrôleur.
func NewAlert(svc *service.Service) *Alert { return &Alert{base{Svc: svc}} }

// RegisterRoutes enregistre les routes /alerts et /hazards.
func (c *Alert) RegisterRoutes(router *goyave.Router) {
	a := router.Subrouter("/alerts")
	a.Get("/", c.Index).ValidateQuery(c.IndexRules)
	a.Post("/", c.Create).ValidateBody(c.CreateRules)
	a.Post("/{id}/ack", c.Ack).ValidateBody(c.AckRules)

	h := router.Subrouter("/hazards")
	h.Get("/", c.Hazards)
	h.Post("/", c.CreateHazard).ValidateBody(c.CreateHazardRules)
	h.Delete("/{id}", c.DeleteHazard)
}

// IndexRules valide les filtres des alertes.
func (c *Alert) IndexRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: "open", Rules: v.List{v.Bool()}},
		{Path: "explorerId", Rules: v.List{v.String(), v.Max(64)}},
		{Path: "limit", Rules: v.List{v.Int(), v.Between(1, 500)}},
	}
}

// Index liste les alertes.
func (c *Alert) Index(response *goyave.Response, request *goyave.Request) {
	f := service.AlertFilter{Limit: 100}
	if open, ok := request.Query["open"].(bool); ok {
		f.Open = &open
	}
	f.ExplorerID, _ = request.Query["explorerId"].(string)
	if limit, ok := request.Query["limit"].(int); ok {
		f.Limit = limit
	}
	response.JSON(http.StatusOK, c.Svc.ListAlerts(f))
}

// CreateRules valide un message du QG.
func (c *Alert) CreateRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "explorerId", Rules: v.List{v.String(), v.Max(64)}},
		{Path: "severity", Rules: v.List{v.Required(), v.String(), v.In([]string{model.SeverityInfo, model.SeverityWarning, model.SeverityCritical})}},
		{Path: "title", Rules: v.List{v.Required(), v.String(), v.Trim(), v.Min(1), v.Max(80)}},
		{Path: "message", Rules: v.List{v.Required(), v.String(), v.Trim(), v.Min(1), v.Max(500)}},
	}
}

// Create envoie un message/alerte du QG.
func (c *Alert) Create(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		ExplorerID string `json:"explorerId"`
		Severity   string `json:"severity"`
		Title      string `json:"title"`
		Message    string `json:"message"`
		Source     string `json:"-"`
	}](request)
	a, err := c.Svc.CreateAlert(service.CreateAlertInput(in))
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusCreated, a)
}

// AckRules valide l'acquittement.
func (c *Alert) AckRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Object()}},
		{Path: "by", Rules: v.List{v.String(), v.Trim(), v.Max(60)}},
	}
}

// Ack acquitte une alerte.
func (c *Alert) Ack(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		By string `json:"by"`
	}](request)
	if in.By == "" {
		in.By = "QG"
	}
	a, err := c.Svc.AckAlert(request.RouteParams["id"], in.By)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, a)
}

// Hazards liste les dangers actifs.
func (c *Alert) Hazards(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, c.Svc.ListHazards())
}

// CreateHazardRules valide un signalement de danger.
func (c *Alert) CreateHazardRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "type", Rules: v.List{v.Required(), v.String(), v.In(model.HazardTypes)}},
		{Path: "lat", Rules: v.List{v.Required(), v.Float64(), v.Between(-90, 90)}},
		{Path: "lon", Rules: v.List{v.Required(), v.Float64(), v.Between(-180, 180)}},
		{Path: "radiusM", Rules: v.List{v.Int(), v.Between(10, 20000)}},
		{Path: "note", Rules: v.List{v.String(), v.Trim(), v.Max(280)}},
		{Path: "reportedBy", Rules: v.List{v.String(), v.Max(64)}},
		{Path: "ttlMinutes", Rules: v.List{v.Int(), v.Between(5, 7*24*60)}},
	}
}

// CreateHazard signale un danger.
func (c *Alert) CreateHazard(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Type       string  `json:"type"`
		Lat        float64 `json:"lat"`
		Lon        float64 `json:"lon"`
		RadiusM    int     `json:"radiusM"`
		Note       string  `json:"note"`
		ReportedBy string  `json:"reportedBy"`
		TTLMinutes int     `json:"ttlMinutes"`
		Source     string  `json:"-"`
	}](request)
	h, err := c.Svc.CreateHazard(service.CreateHazardInput(in))
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusCreated, h)
}

// DeleteHazard supprime un danger.
func (c *Alert) DeleteHazard(response *goyave.Response, request *goyave.Request) {
	if err := c.Svc.DeleteHazard(request.RouteParams["id"]); err != nil {
		renderError(response, err)
		return
	}
	response.Status(http.StatusNoContent)
}
