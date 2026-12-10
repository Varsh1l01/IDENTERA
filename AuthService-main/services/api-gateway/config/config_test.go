package config

import "testing"

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("AUTH_RL_LOGIN_PER_15M", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	c := Load()
	if c.LoginLimit != 50 || c.RegisterLimit != 20 || c.ForgotLimit != 5 {
		t.Fatalf("unexpected default limits: %+v", c)
	}
	if len(c.CORSAllowedOrigins) != 1 || c.CORSAllowedOrigins[0] != "*" {
		t.Fatalf("unexpected default CORS: %v", c.CORSAllowedOrigins)
	}

	t.Setenv("AUTH_RL_LOGIN_PER_15M", "1000")
	t.Setenv("CORS_ALLOWED_ORIGINS", " https://a.test , https://b.test ,")
	c = Load()
	if c.LoginLimit != 1000 {
		t.Fatalf("login limit override ignored: %d", c.LoginLimit)
	}
	if len(c.CORSAllowedOrigins) != 2 || c.CORSAllowedOrigins[1] != "https://b.test" {
		t.Fatalf("origins not parsed: %v", c.CORSAllowedOrigins)
	}

	t.Setenv("AUTH_RL_LOGIN_PER_15M", "-5")
	if Load().LoginLimit != 50 {
		t.Fatal("invalid limit should fall back to default")
	}
}
