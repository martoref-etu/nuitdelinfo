package controller

import (
	"net/http"

	"goyave.dev/goyave/v5"
	v "goyave.dev/goyave/v5/validation"

	"nuitdelinfo/backend/internal/model"
	"nuitdelinfo/backend/internal/service"
)

type Explorer struct{ base }

func NewExplorer(svc *service.Service) *Explorer { return &Explorer{base{Svc: svc}} }

func (c *Explorer) RegisterRoutes(router *goyave.Router) {
	r := router.Subrouter("/explorers")
	r.Get("/", c.Index)
	r.Post("/", c.Create).ValidateBody(c.CreateRules)
	r.Get("/{id}", c.Show)
	r.Get("/{id}/cockpit", c.Cockpit)
	r.Get("/{id}/history", c.History).ValidateQuery(c.HistoryRules)
	r.Post("/{id}/telemetry", c.Telemetry).ValidateBody(c.TelemetryRules)
	r.Post("/{id}/vigilance", c.Vigilance).ValidateBody(c.VigilanceRules)
	r.Post("/{id}/sos", c.SOS).ValidateBody(c.SOSRules)
}

func (c *Explorer) Index(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, c.Svc.ListExplorers())
}

func (c *Explorer) CreateRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "name", Rules: v.List{v.Required(), v.String(), v.Trim(), v.Min(1), v.Max(60)}},
		{Path: "role", Rules: v.List{v.String(), v.Trim(), v.Max(60)}},
	}
}

func (c *Explorer) Create(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}](request)
	response.JSON(http.StatusCreated, c.Svc.CreateExplorer(in.Name, in.Role))
}

func (c *Explorer) Show(response *goyave.Response, request *goyave.Request) {
	e, err := c.Svc.GetExplorer(request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, e)
}

func (c *Explorer) Cockpit(response *goyave.Response, request *goyave.Request) {
	cp, err := c.Svc.Cockpit(request.Context(), request.RouteParams["id"])
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, cp)
}

func (c *Explorer) HistoryRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: "limit", Rules: v.List{v.Int(), v.Between(1, 1000)}},
	}
}

func (c *Explorer) History(response *goyave.Response, request *goyave.Request) {
	limit, _ := request.Query["limit"].(int)
	h, err := c.Svc.History(request.RouteParams["id"], limit)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, h)
}

func (c *Explorer) TelemetryRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "lat", Rules: v.List{v.RequiredIf(func(ctx *v.Context) bool { return hasField(ctx, "lon") }), v.Float64(), v.Between(-90, 90)}},
		{Path: "lon", Rules: v.List{v.RequiredIf(func(ctx *v.Context) bool { return hasField(ctx, "lat") }), v.Float64(), v.Between(-180, 180)}},
		{Path: "accuracy", Rules: v.List{v.Float64(), v.Between(0, 100000)}},
		{Path: "altitude", Rules: v.List{v.Float64(), v.Between(-500, 9000)}},
		{Path: "battery", Rules: v.List{v.Int(), v.Between(0, 100)}},
		{Path: "charging", Rules: v.List{v.Bool()}},
		{Path: "activity", Rules: v.List{v.String(), v.In([]string{model.ActivityImmobile, model.ActivityWalking, model.ActivityRunning})}},
		{Path: "heartRate", Rules: v.List{v.Int(), v.Between(20, 250)}},
		{Path: "fall", Rules: v.List{v.Bool()}},
	}
}

func (c *Explorer) Telemetry(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Lat       *float64 `json:"lat"`
		Lon       *float64 `json:"lon"`
		Accuracy  *float64 `json:"accuracy"`
		Altitude  *float64 `json:"altitude"`
		Battery   *int     `json:"battery"`
		Charging  *bool    `json:"charging"`
		Activity  string   `json:"activity"`
		HeartRate *int     `json:"heartRate"`
		Fall      bool     `json:"fall"`
	}](request)
	res, err := c.Svc.IngestTelemetry(request.RouteParams["id"], service.TelemetryInput(in))
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, res)
}

func (c *Explorer) VigilanceRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Required(), v.Object()}},
		{Path: "missed", Rules: v.List{v.Bool()}},
		{Path: "reactionMs", Rules: v.List{
			v.RequiredIf(func(ctx *v.Context) bool { m, _ := field(ctx, "missed").(bool); return !m }),
			v.Int(), v.Between(80, 10000),
		}},
	}
}

func (c *Explorer) Vigilance(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		ReactionMs int  `json:"reactionMs"`
		Missed     bool `json:"missed"`
	}](request)
	res, err := c.Svc.RecordVigilance(request.RouteParams["id"], in.ReactionMs, in.Missed)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusOK, res)
}

func (c *Explorer) SOSRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: v.CurrentElement, Rules: v.List{v.Object()}},
		{Path: "message", Rules: v.List{v.String(), v.Trim(), v.Max(280)}},
	}
}

func (c *Explorer) SOS(response *goyave.Response, request *goyave.Request) {
	in := bind[struct {
		Message string `json:"message"`
	}](request)
	a, err := c.Svc.SOS(request.RouteParams["id"], in.Message)
	if err != nil {
		renderError(response, err)
		return
	}
	response.JSON(http.StatusCreated, a)
}

func field(ctx *v.Context, name string) any {
	if m, ok := ctx.Parent.(map[string]any); ok {
		return m[name]
	}
	return nil
}

func hasField(ctx *v.Context, name string) bool {
	if m, ok := ctx.Parent.(map[string]any); ok {
		_, exists := m[name]
		return exists
	}
	return false
}
