package cmd

import (
	"net/http"
	"net/url"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// AircraftCmd lists and retrieves club aircraft.
type AircraftCmd struct {
	List AircraftListCmd `cmd:"" help:"List club aircraft."`
	Get  AircraftGetCmd  `cmd:"" help:"Get one aircraft by ID."`
}

// AircraftListCmd calls GET /api/v1/aircraft.
type AircraftListCmd struct {
	Status string `help:"Filter by status (active, maintenance, grounded, archived)."`
	Limit  int    `default:"50" help:"Page size (1..100)."`
	All    bool   `help:"Fetch all pages automatically."`
}

func (c *AircraftListCmd) Run(g *Globals) error {
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	q := url.Values{}
	if c.Status != "" {
		q.Set("status", c.Status)
	}
	env, err := api.ListAll[api.Aircraft](g.Ctx, client, "/aircraft", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "tail_number", "make", "model", "status", "hobbs_hours", "tach_hours", "bill_on"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// AircraftGetCmd calls GET /api/v1/aircraft/{id}.
type AircraftGetCmd struct {
	ID string `arg:"" help:"Aircraft ID (aircraft_...)."`
}

func (c *AircraftGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("aircraft id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Aircraft
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/aircraft/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "tail_number", "make", "model", "status", "hobbs_hours", "tach_hours", "bill_on")
}
