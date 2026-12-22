package config

import (
	"strconv"
	"testing"
	"testing/quick"
)

func TestConfigSaveAndLoad(t *testing.T) {
	t.Setenv("WINGMINT_CONFIG_DIR", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	cfg.DefaultProfile = "mintwood"
	cfg.Profiles["mintwood"] = Profile{
		BaseURL:  DefaultBaseURL,
		ClubSlug: "mintwood",
		ClubName: "Mintwood Flying Club",
		Timezone: "America/Chicago",
	}
	if err := Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load saved: %v", err)
	}
	if got.DefaultProfile != "mintwood" {
		t.Fatalf("DefaultProfile = %q, want mintwood", got.DefaultProfile)
	}
	if got.Profiles["mintwood"].ClubSlug != "mintwood" {
		t.Fatalf("ClubSlug = %q, want mintwood", got.Profiles["mintwood"].ClubSlug)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", DefaultBaseURL, false},
		{"https://www.wingmint.com/", "https://www.wingmint.com", false},
		{"https://www.wingmint.com/api/v1/", "https://www.wingmint.com", false},
		{"http://localhost:3100", "http://localhost:3100", false},
		{"http://127.0.0.1:3100", "http://127.0.0.1:3100", false},
		{"http://remote.example.com", "", true},
		{"https://user:pass@wingmint.com", "", true},
		{"ftp://bad.example", "", true},
		{"not-a-url", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeBaseURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("NormalizeBaseURL(%q) succeeded (%q), want error", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeBaseURL(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestValidateProfileName(t *testing.T) {
	if err := ValidateProfileName("mintwood-prod"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, bad := range []string{"", "../etc", "a/b", "bad name", "?x"} {
		if err := ValidateProfileName(bad); err == nil {
			t.Fatalf("ValidateProfileName(%q) = nil, want error", bad)
		}
	}
}

func TestOriginPortIsolation(t *testing.T) {
	if err := quick.Check(func(port uint16) bool {
		got := Origin("https://EXAMPLE.test:" + strconv.Itoa(int(port)) + "/api/v1/")
		return (got == Origin("https://example.test")) == (port == 443)
	}, nil); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "https://:443", "http://example.test", "https://host:99999", "https://user@host"} {
		if Origin(invalid) != "" {
			t.Errorf("accepted invalid origin %q", invalid)
		}
	}
}
