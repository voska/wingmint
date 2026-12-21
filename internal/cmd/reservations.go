package cmd

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// ReservationsCmd manages aircraft reservations.
type ReservationsCmd struct {
	List   ReservationsListCmd   `cmd:"" help:"List reservations."`
	Get    ReservationsGetCmd    `cmd:"" help:"Get one reservation by ID."`
	Create ReservationsCreateCmd `cmd:"" help:"Create (or --dry-run preview) a reservation."`
	Update ReservationsUpdateCmd `cmd:"" help:"Update (or --dry-run preview) a reservation."`
	Cancel ReservationsCancelCmd `cmd:"" help:"Cancel a reservation."`
}

// ReservationsListCmd calls GET /api/v1/reservations.
type ReservationsListCmd struct {
	Status     string `enum:",active,cancelled" default:"" help:"Filter by status (active, cancelled)."`
	AircraftID string `name:"aircraft-id" help:"Filter by aircraft ID."`
	Tail       string `help:"Filter by aircraft tail number (resolved via /aircraft)."`
	MemberID   string `name:"member-id" help:"Filter by pilot member ID."`
	Pilot      string `help:"Filter by pilot name or email (resolved via /members)."`
	From       string `help:"Filter start_at >= timestamp (RFC3339 or club-local YYYY-MM-DD[ HH:MM])."`
	To         string `help:"Filter start_at <= timestamp (RFC3339 or club-local YYYY-MM-DD[ HH:MM])."`
	Limit      int    `default:"50" help:"Page size (1..100)."`
	All        bool   `help:"Fetch all pages automatically."`
}

func (c *ReservationsListCmd) Run(g *Globals) error {
	client, _, prof, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	q := url.Values{}
	if c.Status != "" {
		q.Set("status", c.Status)
	}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	if aircraftID != "" {
		q.Set("aircraft_id", aircraftID)
	}
	memberID, err := resolveOptionalMember(g, client, c.MemberID, c.Pilot, false)
	if err != nil {
		return err
	}
	if memberID != "" {
		q.Set("member_id", memberID)
	}
	if c.From != "" || c.To != "" {
		tz, tzErr := g.ClubTimezone(client, prof)
		if tzErr != nil {
			return tzErr
		}
		if c.From != "" {
			iso, pErr := api.ParseTimestamp(c.From, tz)
			if pErr != nil {
				return pErr
			}
			q.Set("start_at[gte]", iso)
		}
		if c.To != "" {
			iso, pErr := api.ParseTimestamp(c.To, tz)
			if pErr != nil {
				return pErr
			}
			q.Set("start_at[lte]", iso)
		}
	}

	env, err := api.ListAll[api.Reservation](g.Ctx, client, "/reservations", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "status", "aircraft_id", "member_id", "instructor_member_id", "start_at", "end_at", "purpose"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// ReservationsGetCmd calls GET /api/v1/reservations/{id}.
type ReservationsGetCmd struct {
	ID string `arg:"" help:"Reservation ID (rsv_...)."`
}

func (c *ReservationsGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("reservation id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Reservation
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/reservations/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "status", "aircraft_id", "member_id", "instructor_member_id", "start_at", "end_at", "purpose", "notes")
}

// ReservationsCreateCmd calls POST /api/v1/reservations (with ?dry_run=true when --dry-run).
type ReservationsCreateCmd struct {
	AircraftID     string `name:"aircraft-id" help:"Aircraft ID (aircraft_...)."`
	Tail           string `help:"Aircraft tail number (e.g. N017WM), resolved via /aircraft."`
	MemberID       string `name:"member-id" help:"Pilot member ID (member_...); required for service keys, admin-only for other members."`
	Pilot          string `help:"Pilot name or email (resolved via /members)."`
	InstructorID   string `name:"instructor-id" help:"Instructor member ID (member_...)."`
	Instructor     string `help:"Instructor name or email (resolved via /members?is_instructor=true)."`
	Start          string `required:"" help:"Start time (RFC3339 or club-local YYYY-MM-DD HH:MM)."`
	End            string `required:"" help:"End time (RFC3339 or club-local YYYY-MM-DD HH:MM)."`
	Purpose        string `default:"solo" enum:"solo,dual,checkride,maintenance_ferry,club_event" help:"Booking purpose (solo, dual, checkride, maintenance_ferry, club_event)."`
	Notes          string `help:"Optional booking notes (max 500 chars)."`
	IdempotencyKey string `name:"idempotency-key" help:"Optional Idempotency-Key (auto-UUIDv4 if omitted)."`
}

func (c *ReservationsCreateCmd) Run(g *Globals) error {
	if strings.TrimSpace(c.AircraftID) == "" && strings.TrimSpace(c.Tail) == "" {
		return errfmt.Usage("either --aircraft-id or --tail is required")
	}
	client, _, prof, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	memberID, err := resolveOptionalMember(g, client, c.MemberID, c.Pilot, false)
	if err != nil {
		return err
	}
	instructorID, err := resolveOptionalMember(g, client, c.InstructorID, c.Instructor, true)
	if err != nil {
		return err
	}
	tz, err := g.ClubTimezone(client, prof)
	if err != nil {
		return err
	}
	startISO, err := api.ParseTimestamp(c.Start, tz)
	if err != nil {
		return err
	}
	endISO, err := api.ParseTimestamp(c.End, tz)
	if err != nil {
		return err
	}

	payload := map[string]any{
		"aircraft_id": aircraftID,
		"start_at":    startISO,
		"end_at":      endISO,
		"purpose":     c.Purpose,
	}
	if memberID != "" {
		payload["member_id"] = memberID
	}
	if instructorID != "" {
		payload["instructor_member_id"] = instructorID
	}
	if strings.TrimSpace(c.Notes) != "" {
		payload["notes"] = strings.TrimSpace(c.Notes)
	}

	if g.DryRun {
		q := url.Values{"dry_run": []string{"true"}}
		var preview api.ReservationPreview
		if err := client.DoJSON(g.Ctx, http.MethodPost, "/reservations", q, payload, "", &preview); err != nil {
			return err
		}
		g.Out.Success("dry-run passed (no reservation written)")
		return g.Out.Write(preview, "object", "dry_run", "ok", "aircraft_id", "member_id", "instructor_member_id", "start_at", "end_at", "purpose")
	}

	var created api.Reservation
	if err := client.DoJSON(g.Ctx, http.MethodPost, "/reservations", nil, payload, c.IdempotencyKey, &created); err != nil {
		return err
	}
	g.Out.Success("created reservation %s", created.ID)
	return g.Out.Write(created, "id", "status", "aircraft_id", "member_id", "instructor_member_id", "start_at", "end_at", "purpose", "notes")
}

// ReservationsUpdateCmd calls PATCH /api/v1/reservations/{id}.
type ReservationsUpdateCmd struct {
	ID              string  `arg:"" help:"Reservation ID (rsv_...)."`
	AircraftID      string  `name:"aircraft-id" help:"New aircraft ID."`
	Tail            string  `help:"New aircraft tail number."`
	InstructorID    string  `name:"instructor-id" help:"New instructor member ID."`
	Instructor      string  `help:"New instructor name or email."`
	ClearInstructor bool    `name:"clear-instructor" help:"Remove assigned instructor."`
	Start           string  `help:"New start time (RFC3339 or club-local YYYY-MM-DD HH:MM)."`
	End             string  `help:"New end time (RFC3339 or club-local YYYY-MM-DD HH:MM)."`
	Purpose         string  `enum:",solo,dual,checkride,maintenance_ferry,club_event" default:"" help:"New booking purpose."`
	Notes           *string `help:"New booking notes."`
	IdempotencyKey  string  `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *ReservationsUpdateCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("reservation id", c.ID)
	if err != nil {
		return err
	}
	if c.ClearInstructor && (c.InstructorID != "" || c.Instructor != "") {
		return errfmt.Usage("--clear-instructor cannot be combined with --instructor or --instructor-id")
	}
	client, _, prof, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	payload := map[string]any{}
	aircraftID, err := resolveOptionalAircraft(g, client, c.AircraftID, c.Tail)
	if err != nil {
		return err
	}
	if aircraftID != "" {
		payload["aircraft_id"] = aircraftID
	}
	if c.ClearInstructor {
		payload["instructor_member_id"] = nil
	} else {
		instructorID, iErr := resolveOptionalMember(g, client, c.InstructorID, c.Instructor, true)
		if iErr != nil {
			return iErr
		}
		if instructorID != "" {
			payload["instructor_member_id"] = instructorID
		}
	}
	if c.Start != "" || c.End != "" {
		tz, tzErr := g.ClubTimezone(client, prof)
		if tzErr != nil {
			return tzErr
		}
		if c.Start != "" {
			iso, pErr := api.ParseTimestamp(c.Start, tz)
			if pErr != nil {
				return pErr
			}
			payload["start_at"] = iso
		}
		if c.End != "" {
			iso, pErr := api.ParseTimestamp(c.End, tz)
			if pErr != nil {
				return pErr
			}
			payload["end_at"] = iso
		}
	}
	if c.Purpose != "" {
		payload["purpose"] = c.Purpose
	}
	if c.Notes != nil {
		payload["notes"] = *c.Notes
	}
	if len(payload) == 0 {
		return errfmt.Usage("no fields specified to update")
	}

	if g.DryRun {
		q := url.Values{"dry_run": []string{"true"}}
		var preview api.ReservationPreview
		if err := client.DoJSON(g.Ctx, http.MethodPatch, "/reservations/"+id, q, payload, "", &preview); err != nil {
			return err
		}
		g.Out.Success("dry-run passed (no reservation modified)")
		return g.Out.Write(preview, "object", "dry_run", "ok", "id", "aircraft_id", "start_at", "end_at", "purpose")
	}

	var updated api.Reservation
	if err := client.DoJSON(g.Ctx, http.MethodPatch, "/reservations/"+id, nil, payload, c.IdempotencyKey, &updated); err != nil {
		return err
	}
	g.Out.Success("updated reservation %s", updated.ID)
	return g.Out.Write(updated, "id", "status", "aircraft_id", "member_id", "instructor_member_id", "start_at", "end_at", "purpose", "notes")
}

// ReservationsCancelCmd calls DELETE /api/v1/reservations/{id}.
type ReservationsCancelCmd struct {
	ID             string `arg:"" help:"Reservation ID (rsv_...)."`
	Reason         string `help:"Optional cancellation reason (max 200 chars)."`
	IdempotencyKey string `name:"idempotency-key" help:"Optional Idempotency-Key."`
}

func (c *ReservationsCancelCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("reservation id", c.ID)
	if err != nil {
		return err
	}
	if g.DryRun {
		g.Out.Hint("dry-run: would cancel reservation %s", id)
		return g.Out.Write(map[string]any{
			"dry_run": true,
			"action":  "cancel_reservation",
			"id":      id,
			"reason":  c.Reason,
		}, "dry_run", "action", "id", "reason")
	}
	if err := g.RequireConfirmation("cancelling reservation " + id); err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var body any
	if strings.TrimSpace(c.Reason) != "" {
		body = map[string]any{"reason": strings.TrimSpace(c.Reason)}
	}
	var cancelled api.Reservation
	if err := client.DoJSON(g.Ctx, http.MethodDelete, "/reservations/"+id, nil, body, c.IdempotencyKey, &cancelled); err != nil {
		return err
	}
	g.Out.Success("cancelled reservation %s", cancelled.ID)
	return g.Out.Write(cancelled, "id", "status", "cancelled_at", "cancel_reason")
}

func resolveOptionalAircraft(g *Globals, c *api.Client, idFlag, tailFlag string) (string, error) {
	if strings.TrimSpace(idFlag) != "" && strings.TrimSpace(tailFlag) != "" {
		return "", errfmt.Usage("specify either --aircraft-id or --tail, not both")
	}
	if strings.TrimSpace(idFlag) != "" {
		return api.ValidateResourceID("aircraft id", idFlag)
	}
	if strings.TrimSpace(tailFlag) != "" {
		return c.ResolveAircraftByTail(g.Ctx, tailFlag)
	}
	return "", nil
}

func resolveOptionalMember(g *Globals, c *api.Client, idFlag, queryFlag string, requireInstructor bool) (string, error) {
	if strings.TrimSpace(idFlag) != "" && strings.TrimSpace(queryFlag) != "" {
		if requireInstructor {
			return "", errfmt.Usage("specify either --instructor-id or --instructor, not both")
		}
		return "", errfmt.Usage("specify either --member-id or --pilot, not both")
	}
	if strings.TrimSpace(idFlag) != "" {
		return api.ValidateResourceID("member id", idFlag)
	}
	if strings.TrimSpace(queryFlag) != "" {
		m, err := c.ResolveMember(g.Ctx, queryFlag, requireInstructor)
		if err != nil {
			return "", err
		}
		return m.ID, nil
	}
	return "", nil
}
