package controller

import (
	"net/http"
	"time"

	"goyave.dev/goyave/v5"
	v "goyave.dev/goyave/v5/validation"

	"nuitdelinfo/backend/internal/model"
	"nuitdelinfo/backend/internal/service"
)

// Mission gère les modèles de mission, les missions et leurs check-lists.
type Mission struct{ base }

// NewMission crée le contrôleur.
func NewMission(svc *service.Service) *Mission { return &Mission{base{Svc: svc}} }

var missionStatuses = []string{model.MissionPlanned, model.MissionActive, model.MissionCompleted, model.MissionAborted}

// RegisterRoutes enregistre les routes /templates et /missions.
func (c *Mission) RegisterRoutes(router *goyave.Router) {
	t := router.Subrouter("/templates")
	t.Get("/", c.Templates)
	t.Get("/{id}", c.Template)

	r := router.Subrouter("/missions")
	r.Get("/", c.Index).ValidateQuery(c.IndexRules)
	r.Post("/", c.Create).ValidateBody(c.CreateRules)
	r.Get("/{id}", c.Show)
	r.Get("/{id}/readiness", c.Readiness)
	r.Patch("/{id}/checklist/{itemId}", c.UpdateItem).ValidateBody(c.UpdateItemRules)
	r.Post("/{id}/start", c.Start).ValidateBody(c.StartRules)
	r.Post("/{id}/complete", c.Complete)
	r.Post("/{id}/abort", c.Abort).ValidateBody(c.AbortRules)
}

// Templates liste les modèles de mission.
func (c *Mission) Templates(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, c.Svc.ListTemplates())
}

// Template renvoie un modèle de mission.
func (c *Mission) Template(response *goyave.Response, request *goyave.Request) {
	t, err := c.Svc.GetTemplate(request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, t)
}

// IndexRules valide les filtres de la liste.
func (c *Mission) IndexRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: "status", Rules: v.List{v.String(), v.In(missionStatuses)}},
		{Path: "explorerId", Rules: v.List{v.String(), v.Max(64)}},
	}
}

// Index liste les missions.
func (c *Mission) Index(response *goyave.Response, request *goyave.Request) {
	status, _ := request.Query["status"].(string)
	explorerID, _ := request.Query["explorerId"].(string)
	response.JSON(http.StatusOK, c.Svc.ListMissions(service.MissionFilter{Status: status, ExplorerID: explorerID}))
}

// CreateRules valide la création d'une mission.
func (c *Mission) CreateRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "templateId", Rules: v.List{v.Required(), v.String(), v.Max(64)}},
		{Path: "explorerId", Rules: v.List{v.Required(), v.String(), v.Max(64)}},
		{Path: "title", Rules: v.List{v.String(), v.Trim(), v.Max(120)}},
		{Path: "durationMin", Rules: v.List{v.Int(), v.Between(5, 72*60)}},
		{Path: "difficulty", Rules: v.List{v.Int(), v.Between(1, 3)}},
		{Path: "plannedStart", Rules: v.List{v.Date(time.RFC3339)}},
	}
}

// Create planifie une mission.
func (c *Mission) Create(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		TemplateID   string     `json:"templateId"`
		ExplorerID   string     `json:"explorerId"`
		Title        string     `json:"title"`
		DurationMin  int        `json:"durationMin"`
		Difficulty   int        `json:"difficulty"`
		PlannedStart *time.Time `json:"plannedStart"`
		CreatedBy    string     `json:"-"`
	}](request)
	m, err := c.Svc.CreateMission(service.CreateMissionInput(in))
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusCreated, m)
}

// Show renvoie une mission.
func (c *Mission) Show(response *goyave.Response, request *goyave.Request) {
	m, err := c.Svc.GetMission(request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, m)
}

// Readiness vérifie si la mission peut démarrer.
func (c *Mission) Readiness(response *goyave.Response, request *goyave.Request) {
	r, err := c.Svc.Readiness(request.Context(), request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, r)
}

// UpdateItemRules valide la mise à jour d'un élément de check-list.
func (c *Mission) UpdateItemRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "done", Rules: v.List{v.Bool()}},
		{Path: "note", Rules: v.List{v.String(), v.Trim(), v.Max(280)}},
	}
}

// UpdateItem coche/décoche un élément de la check-list.
func (c *Mission) UpdateItem(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Done *bool   `json:"done"`
		Note *string `json:"note"`
	}](request)
	m, err := c.Svc.UpdateChecklistItem(request.RouteParams["id"], request.RouteParams["itemId"], in.Done, in.Note)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, m)
}

// StartRules valide le démarrage d'une mission.
func (c *Mission) StartRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Object()}},
		{Path: "force", Rules: v.List{v.Bool()}},
		{Path: "reason", Rules: v.List{v.String(), v.Trim(), v.Max(280)}},
	}
}

// Start démarre la mission (refusé si des points critiques ne sont pas validés, sauf force).
func (c *Mission) Start(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Force  bool   `json:"force"`
		Reason string `json:"reason"`
	}](request)
	m, readiness, err := c.Svc.StartMission(request.Context(), request.RouteParams["id"], in.Force, in.Reason)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, map[string]any{"mission": m, "readiness": readiness})
}

// Complete termine une mission.
func (c *Mission) Complete(response *goyave.Response, request *goyave.Request) {
	m, err := c.Svc.CompleteMission(request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, m)
}

// AbortRules valide l'annulation d'une mission.
func (c *Mission) AbortRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Object()}},
		{Path: "reason", Rules: v.List{v.String(), v.Trim(), v.Max(280)}},
	}
}

// Abort annule une mission.
func (c *Mission) Abort(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Reason string `json:"reason"`
	}](request)
	m, err := c.Svc.AbortMission(request.RouteParams["id"], in.Reason)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, m)
}
