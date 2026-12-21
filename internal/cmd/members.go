package cmd

import (
	"net/http"
	"net/url"

	"github.com/voska/wingmint/internal/api"
	"github.com/voska/wingmint/internal/errfmt"
	"github.com/voska/wingmint/internal/output"
)

// MembersCmd lists and retrieves club members.
type MembersCmd struct {
	List MembersListCmd `cmd:"" help:"List club members (admins/service keys see full roster)."`
	Get  MembersGetCmd  `cmd:"" help:"Get one club member by ID."`
}

// MembersListCmd calls GET /api/v1/members.
type MembersListCmd struct {
	Status     string `help:"Filter by status (active, paused, suspended, archived)."`
	Role       string `help:"Filter by role (owner, admin, member)."`
	Instructor string `name:"instructor" enum:",true,false" default:"" help:"Filter by instructor flag (true or false)."`
	Query      string `short:"s" name:"query" aliases:"search" help:"Case-insensitive search on member name or email."`
	Limit      int    `default:"50" help:"Page size (1..100)."`
	All        bool   `help:"Fetch all pages automatically."`
}

func (c *MembersListCmd) Run(g *Globals) error {
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	q := url.Values{}
	if c.Status != "" {
		q.Set("status", c.Status)
	}
	if c.Role != "" {
		q.Set("role", c.Role)
	}
	if c.Instructor != "" {
		q.Set("is_instructor", c.Instructor)
	}
	if c.Query != "" {
		q.Set("q", c.Query)
	}
	env, err := api.ListAll[api.Member](g.Ctx, client, "/members", q, c.Limit, c.All)
	if err != nil {
		return err
	}
	if err := g.Out.Write(env, "id", "name", "email", "role", "status", "is_instructor"); err != nil {
		return err
	}
	if output.IsEmptyList(env) {
		return errfmt.Empty()
	}
	return nil
}

// MembersGetCmd calls GET /api/v1/members/{id}.
type MembersGetCmd struct {
	ID string `arg:"" help:"Member ID (member_...)."`
}

func (c *MembersGetCmd) Run(g *Globals) error {
	id, err := api.ValidateResourceID("member id", c.ID)
	if err != nil {
		return err
	}
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	var out api.Member
	if err := client.DoJSON(g.Ctx, http.MethodGet, "/members/"+id, nil, nil, "", &out); err != nil {
		return err
	}
	return g.Out.Write(out, "id", "name", "email", "role", "status", "is_instructor")
}
