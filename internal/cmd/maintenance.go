package cmd

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// MaintenanceCmd groups maintenance inspections and squawks.
type MaintenanceCmd struct {
	Inspections MaintenanceInspectionsCmd `cmd:"" help:"List and inspect recurring aircraft inspections."`
	Squawks     MaintenanceSquawksCmd     `cmd:"" help:"List, report, and resolve aircraft squawks."`
}

// MaintenanceInspectionsCmd inspects recurring inspections.
type MaintenanceInspectionsCmd struct {
	List MaintenanceInspectionsListCmd `cmd:"" help:"List inspections."`
	Get  MaintenanceInspectionsGetCmd  `cmd:"" help:"Get one inspection by ID."`
}

// MaintenanceInspectionsListCmd calls GET /api/v1/maintenance/inspections.
type MaintenanceInspectionsListCmd struct {
	AircraftID string `name:"aircraft-id" help:"Filter by aircraft ID."`
	Tail       string `help:"Filter by tail number."`
	Limit      int    `default:"50" help:"Page size (1..100)."`
	All        bool   `help:"Fetch all pages automatically."`
}

func (c *MaintenanceInspectionsListCmd) Run(g *Globals) error {
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	q := url.Values{}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	if aircraftID != "" {
		q.Set("aircraft_id", aircraftID)
	}
	env, err := api.ListAll[api.Inspection](g.Ctx, client, "/maintenance/inspections", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "aircraft_id", "title", "type", "drives_on", "next_due_on", "next_due_tis", "active"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// MaintenanceInspectionsGetCmd calls GET /api/v1/maintenance/inspections/{id}.
type MaintenanceInspectionsGetCmd struct {
	ID string `arg:"" help:"Inspection ID (insp_...)."`
}

func (c *MaintenanceInspectionsGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("inspection id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Inspection
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/maintenance/inspections/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "aircraft_id", "title", "type", "drives_on", "next_due_on", "next_due_tis", "active")
}

// MaintenanceSquawksCmd manages aircraft squawks (discrepancies).
type MaintenanceSquawksCmd struct {
	List    MaintenanceSquawksListCmd    `cmd:"" help:"List aircraft squawks."`
	Get     MaintenanceSquawksGetCmd     `cmd:"" help:"Get one squawk by ID."`
	Create  MaintenanceSquawksCreateCmd  `cmd:"" help:"Report a new squawk (personal API key)."`
	Resolve MaintenanceSquawksResolveCmd `cmd:"" help:"Resolve a squawk (admin personal API key)."`
}

// MaintenanceSquawksListCmd calls GET /api/v1/maintenance/squawks.
type MaintenanceSquawksListCmd struct {
	AircraftID string `name:"aircraft-id" help:"Filter by aircraft ID."`
	Tail       string `help:"Filter by tail number."`
	Status     string `enum:",open,resolved" default:"" help:"Filter by status (open, resolved)."`
	Hazardous  string `enum:",true,false" default:"" help:"Filter by hazardous flag (true or false)."`
	Limit      int    `default:"50" help:"Page size (1..100)."`
	All        bool   `help:"Fetch all pages automatically."`
}

func (c *MaintenanceSquawksListCmd) Run(g *Globals) error {
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	q := url.Values{}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	if aircraftID != "" {
		q.Set("aircraft_id", aircraftID)
	}
	if c.Status != "" {
		q.Set("status", c.Status)
	}
	if c.Hazardous != "" {
		q.Set("hazardous", c.Hazardous)
	}
	env, err := api.ListAll[api.Squawk](g.Ctx, client, "/maintenance/squawks", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "aircraft_id", "status", "hazardous", "title", "reported_by_name", "reported_at"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// MaintenanceSquawksGetCmd calls GET /api/v1/maintenance/squawks/{id}.
type MaintenanceSquawksGetCmd struct {
	ID string `arg:"" help:"Squawk ID (disc_...)."`
}

func (c *MaintenanceSquawksGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("squawk id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Squawk
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/maintenance/squawks/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "aircraft_id", "status", "hazardous", "title", "description", "reported_by_name", "resolution_notes")
}

// MaintenanceSquawksCreateCmd calls POST /api/v1/maintenance/squawks.
type MaintenanceSquawksCreateCmd struct {
	AircraftID     string `name:"aircraft-id" help:"Aircraft ID (aircraft_...)."`
	Tail           string `help:"Aircraft tail number."`
	Title          string `required:"" help:"Short squawk title (1..160 chars)."`
	Description    string `help:"Detailed squawk notes."`
	Origin         string `default:"pilot_squawk" enum:"pilot_squawk,inspection_disapproval,mechanic_observation" help:"Squawk origin."`
	Hazardous      bool   `help:"Ground the aircraft until resolved."`
	IdempotencyKey string `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *MaintenanceSquawksCreateCmd) Run(g *Globals) error {
	if strings.TrimSpace(c.AircraftID) == "" && strings.TrimSpace(c.Tail) == "" {
		return errfmt.Usage("either --aircraft-id or --tail is required")
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"aircraft_id": aircraftID,
		"title":       strings.TrimSpace(c.Title),
		"origin":      c.Origin,
		"hazardous":   c.Hazardous,
	}
	if strings.TrimSpace(c.Description) != "" {
		payload["description"] = strings.TrimSpace(c.Description)
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would POST /api/v1/maintenance/squawks")
		return g.Out.Write(map[string]any{"dry_run": true, "endpoint": "POST /api/v1/maintenance/squawks", "payload": payload})
	}
	var out api.Squawk
	if err := client.DoJSON(g.Ctx, http.MethodPost, "/maintenance/squawks", nil, payload, c.IdempotencyKey, &out); err != nil {
		return err
	}
	g.Out.Success("opened squawk %s", out.ID)
	return g.Out.Write(out, "id", "aircraft_id", "status", "hazardous", "title")
}

// MaintenanceSquawksResolveCmd calls POST /api/v1/maintenance/squawks/{id}/resolutions.
type MaintenanceSquawksResolveCmd struct {
	ID             string `arg:"" help:"Squawk ID (disc_...)."`
	Notes          string `help:"Resolution notes."`
	IdempotencyKey string `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *MaintenanceSquawksResolveCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("squawk id", c.ID)
	if err != nil {
		return err
	}
	payload := map[string]any{}
	if strings.TrimSpace(c.Notes) != "" {
		payload["resolution_notes"] = strings.TrimSpace(c.Notes)
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would resolve squawk %s", id)
		return g.Out.Write(map[string]any{"dry_run": true, "action": "resolve_squawk", "id": id, "payload": payload})
	}
	if err := g.RequireConfirmation("resolving squawk " + id); err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Squawk
	if err := client.DoJSON(g.Ctx, http.MethodPost, "/maintenance/squawks/"+id+"/resolutions", nil, payload, c.IdempotencyKey, &out); err != nil {
		return err
	}
	g.Out.Success("resolved squawk %s", out.ID)
	return g.Out.Write(out, "id", "aircraft_id", "status", "resolved_at", "resolution_notes")
}
