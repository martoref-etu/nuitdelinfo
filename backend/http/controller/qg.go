package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"goyave.dev/goyave/v5"
	v "goyave.dev/goyave/v5/validation"

	"nuitdelinfo/backend/internal/service"
)

type QG struct{ base }

func NewQG(svc *service.Service) *QG { return &QG{base{Svc: svc}} }

func (c *QG) RegisterRoutes(router *goyave.Router) {
	router.Get("/status", c.Status)
	router.Get("/overview", c.Overview)
	router.Get("/weather", c.Weather).ValidateQuery(c.WeatherRules)
	router.Get("/events", c.Events).ValidateQuery(c.EventsRules)
	router.Get("/confirmations", c.Confirmations)
}

func (c *QG) Confirmations(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, c.Svc.ListConfirmations())
}

func (c *QG) Status(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, map[string]string{"message": "OK"})
}

func (c *QG) Overview(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, c.Svc.Overview())
}

func (c *QG) WeatherRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: "lat", Rules: v.List{v.Float64(), v.Between(-90, 90)}},
		{Path: "lon", Rules: v.List{v.Float64(), v.Between(-180, 180)}},
	}
}

func (c *QG) Weather(response *goyave.Response, request *goyave.Request) {
	camp := c.Svc.Camp()
	lat, okLat := request.Query["lat"].(float64)
	lon, okLon := request.Query["lon"].(float64)
	if !okLat || !okLon {
		lat, lon = camp.Lat, camp.Lon
	}
	response.JSON(http.StatusOK, c.Svc.Weather(request.Context(), lat, lon))
}

func (c *QG) EventsRules(_ *goyave.Request) v.RuleSet {
	return v.RuleSet{
		{Path: "explorerId", Rules: v.List{v.String(), v.Max(64)}},
	}
}

func (c *QG) Events(response *goyave.Response, request *goyave.Request) {
	explorerID, _ := request.Query["explorerId"].(string)
	events, unsubscribe := c.Svc.Events.Subscribe()
	defer unsubscribe()

	h := response.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	response.WriteHeader(http.StatusOK)
	fmt.Fprint(response, "retry: 3000\n\n")
	response.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	ctx := request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(response, ": ping\n\n")
			response.Flush()
		case e, ok := <-events:
			if !ok {
				return
			}
			if explorerID != "" && e.ExplorerID != "" && e.ExplorerID != explorerID {
				continue
			}
			data, err := json.Marshal(e)
			if err != nil {
				continue
			}
			fmt.Fprintf(response, "event: %s\ndata: %s\n\n", e.Type, data)
			response.Flush()
		}
	}
}
