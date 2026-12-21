package cmd

// ClubCmd inspects authenticated club metadata.
type ClubCmd struct {
	Show ClubShowCmd `cmd:"" help:"Show authenticated club details and timezone."`
}

// ClubShowCmd fetches GET /api/v1/club.
type ClubShowCmd struct{}

func (c *ClubShowCmd) Run(g *Globals) error {
	client, _, _, _, err := g.ClientAndProfile()
	if err != nil {
		return err
	}
	club, err := client.GetClub(g.Ctx)
	if err != nil {
		return err
	}
	return g.Out.Write(club, "id", "slug", "name", "timezone", "home_airport", "auth.key_type", "auth.role", "auth.scope")
}
