package cmd

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// FlightsCmd manages flight log entries.
type FlightsCmd struct {
	List   FlightsListCmd   `cmd:"" help:"List flight logs."`
	Get    FlightsGetCmd    `cmd:"" help:"Get one flight log by ID."`
	Log    FlightsLogCmd    `cmd:"" help:"Log a completed flight (personal API key)."`
	Update FlightsUpdateCmd `cmd:"" help:"Update a flight log (personal API key)."`
}

// FlightsListCmd calls GET /api/v1/flights.
type FlightsListCmd struct {
	AircraftID    string `name:"aircraft-id" help:"Filter by aircraft ID."`
	Tail          string `help:"Filter by tail number."`
	PilotMemberID string `name:"pilot-member-id" help:"Filter by pilot member ID."`
	Pilot         string `help:"Filter by pilot name or email."`
	Limit         int    `default:"50" help:"Page size (1..100)."`
	All           bool   `help:"Fetch all pages automatically."`
}

func (c *FlightsListCmd) Run(g *Globals) error {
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
	memberID, err := resolveOptionalMember(g, client, c.PilotMemberID, c.Pilot, false)
	if err != nil {
		return err
	}
	if memberID != "" {
		q.Set("pilot_member_id", memberID)
	}
	env, err := api.ListAll[api.Flight](g.Ctx, client, "/flights", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "flight_date", "aircraft_id", "pilot_member_id", "hobbs_out", "hobbs_in", "tach_out", "tach_in", "billable_hours"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// FlightsGetCmd calls GET /api/v1/flights/{id}.
type FlightsGetCmd struct {
	ID string `arg:"" help:"Flight ID (flt_...)."`
}

func (c *FlightsGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("flight id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Flight
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/flights/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "flight_date", "aircraft_id", "pilot_member_id", "hobbs_out", "hobbs_in", "tach_out", "tach_in", "billable_hours")
}

// FlightsLogCmd calls POST /api/v1/flights.
type FlightsLogCmd struct {
	AircraftID     string   `name:"aircraft-id" help:"Aircraft ID (aircraft_...)."`
	Tail           string   `help:"Aircraft tail number."`
	ReservationID  string   `name:"reservation-id" help:"Optional reservation ID (rsv_...)."`
	Date           string   `required:"" help:"Flight date (YYYY-MM-DD)."`
	HobbsOut       *float64 `name:"hobbs-out" help:"Starting Hobbs reading."`
	HobbsIn        *float64 `name:"hobbs-in" help:"Ending Hobbs reading."`
	TachOut        *float64 `name:"tach-out" help:"Starting tach reading."`
	TachIn         *float64 `name:"tach-in" help:"Ending tach reading."`
	DeviationNote  string   `name:"deviation-note" help:"Optional meter continuity deviation note."`
	IdempotencyKey string   `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *FlightsLogCmd) Run(g *Globals) error {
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
		"flight_date": strings.TrimSpace(c.Date),
	}
	if strings.TrimSpace(c.ReservationID) != "" {
		rsvID, vErr := api.ValidateResourceID("reservation id", c.ReservationID)
		if vErr != nil {
			return vErr
		}
		payload["reservation_id"] = rsvID
	}
	if c.HobbsOut != nil {
		payload["hobbs_out"] = *c.HobbsOut
	}
	if c.HobbsIn != nil {
		payload["hobbs_in"] = *c.HobbsIn
	}
	if c.TachOut != nil {
		payload["tach_out"] = *c.TachOut
	}
	if c.TachIn != nil {
		payload["tach_in"] = *c.TachIn
	}
	if strings.TrimSpace(c.DeviationNote) != "" {
		payload["deviation_note"] = strings.TrimSpace(c.DeviationNote)
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would POST /api/v1/flights")
		return g.Out.Write(map[string]any{"dry_run": true, "endpoint": "POST /api/v1/flights", "payload": payload})
	}
	var out api.Flight
	if err := client.DoJSON(g.Ctx, http.MethodPost, "/flights", nil, payload, c.IdempotencyKey, &out); err != nil {
		return err
	}
	g.Out.Success("logged flight %s", out.ID)
	return g.Out.Write(out, "id", "flight_date", "aircraft_id", "hobbs_out", "hobbs_in", "tach_out", "tach_in", "billable_hours")
}

// FlightsUpdateCmd calls PATCH /api/v1/flights/{id}.
type FlightsUpdateCmd struct {
	ID             string   `arg:"" help:"Flight ID (flt_...)."`
	AircraftID     string   `name:"aircraft-id" help:"Aircraft ID (aircraft_...)."`
	Tail           string   `help:"Aircraft tail number."`
	Date           string   `required:"" help:"Flight date (YYYY-MM-DD)."`
	HobbsOut       *float64 `name:"hobbs-out" help:"Starting Hobbs reading."`
	HobbsIn        *float64 `name:"hobbs-in" help:"Ending Hobbs reading."`
	TachOut        *float64 `name:"tach-out" help:"Starting tach reading."`
	TachIn         *float64 `name:"tach-in" help:"Ending tach reading."`
	IdempotencyKey string   `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *FlightsUpdateCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("flight id", c.ID)
	if err != nil {
		return err
	}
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
		"flight_date": strings.TrimSpace(c.Date),
	}
	if c.HobbsOut != nil {
		payload["hobbs_out"] = *c.HobbsOut
	}
	if c.HobbsIn != nil {
		payload["hobbs_in"] = *c.HobbsIn
	}
	if c.TachOut != nil {
		payload["tach_out"] = *c.TachOut
	}
	if c.TachIn != nil {
		payload["tach_in"] = *c.TachIn
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would PATCH /api/v1/flights/%s", id)
		return g.Out.Write(map[string]any{"dry_run": true, "endpoint": "PATCH /api/v1/flights/" + id, "payload": payload})
	}
	var out api.Flight
	if err := client.DoJSON(g.Ctx, http.MethodPatch, "/flights/"+id, nil, payload, c.IdempotencyKey, &out); err != nil {
		return err
	}
	g.Out.Success("updated flight %s", out.ID)
	return g.Out.Write(out, "id", "flight_date", "aircraft_id", "hobbs_out", "hobbs_in", "tach_out", "tach_in", "billable_hours")
}
