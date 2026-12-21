package config

import "testing"

// setValid populates every required env var with a valid value; individual tests
// override or clear one var to exercise a single validation.
func setValid(t *testing.T) {
	t.Helper()
	t.Setenv("LIDMO_BASE_URL", "https://api.lidmo.test")
	t.Setenv("LIDMO_API_KEY", "key_abc")
	t.Setenv("LIDMO_ASSET_FROM", "1555000111")
	t.Setenv("LIDMO_WEBHOOK_SECRET", "whsec_x")
	t.Setenv("TYPEBOT_BASE_URL", "https://bot.lidmo.test")
	t.Setenv("TYPEBOT_PUBLIC_ID", "my-flow")
	t.Setenv("TYPEBOT_API_TOKEN", "tok_123")
	t.Setenv("PUBLIC_BASE_URL", "https://bridge.lidmo.test")
	t.Setenv("PORT", "")
	// no prefill vars by default
}

func TestLoad_RejectsNonHTTPSLidmoBaseURL(t *testing.T) {
	setValid(t)
	t.Setenv("LIDMO_BASE_URL", "http://api.lidmo.test")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for non-https LIDMO_BASE_URL")
	}
}

func TestLoad_RejectsNonHTTPSTypebotBaseURL(t *testing.T) {
	setValid(t)
	t.Setenv("TYPEBOT_BASE_URL", "ftp://bot.lidmo.test")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for non-https TYPEBOT_BASE_URL")
	}
}

func TestLoad_RejectsNonHTTPSPublicBaseURL(t *testing.T) {
	setValid(t)
	t.Setenv("PUBLIC_BASE_URL", "http://bridge.lidmo.test")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for non-https PUBLIC_BASE_URL")
	}
}

func TestLoad_RejectsMissingAPIKey(t *testing.T) {
	setValid(t)
	t.Setenv("LIDMO_API_KEY", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing LIDMO_API_KEY")
	}
}

func TestLoad_RejectsMissingTypebotPublicIDOrToken(t *testing.T) {
	setValid(t)
	t.Setenv("TYPEBOT_PUBLIC_ID", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing TYPEBOT_PUBLIC_ID")
	}
	setValid(t)
	t.Setenv("TYPEBOT_API_TOKEN", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing TYPEBOT_API_TOKEN")
	}
}

func TestLoad_TrimsTrailingSlashFromBaseURLs(t *testing.T) {
	setValid(t)
	t.Setenv("LIDMO_BASE_URL", "https://api.lidmo.test/")
	t.Setenv("TYPEBOT_BASE_URL", "https://bot.lidmo.test/")
	t.Setenv("PUBLIC_BASE_URL", "https://bridge.lidmo.test/")
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.LidmoBaseURL != "https://api.lidmo.test" {
		t.Errorf("LidmoBaseURL not trimmed: %q", c.LidmoBaseURL)
	}
	if c.TypebotBaseURL != "https://bot.lidmo.test" {
		t.Errorf("TypebotBaseURL not trimmed: %q", c.TypebotBaseURL)
	}
	if c.PublicBaseURL != "https://bridge.lidmo.test" {
		t.Errorf("PublicBaseURL not trimmed: %q", c.PublicBaseURL)
	}
}

func TestLoad_DefaultsPortTo8080(t *testing.T) {
	setValid(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Port != 8080 {
		t.Errorf("Port = %d, want 8080", c.Port)
	}
}

func TestLoad_ParsesPrefillMapFromEnv(t *testing.T) {
	setValid(t)
	t.Setenv("TYPEBOT_PREFILL_PHONE", "wa_phone")
	t.Setenv("TYPEBOT_PREFILL_NAME", "wa_name")
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := c.PrefillMap["phone"]; got != "wa_phone" {
		t.Errorf(`PrefillMap["phone"] = %q, want "wa_phone"`, got)
	}
	if got := c.PrefillMap["name"]; got != "wa_name" {
		t.Errorf(`PrefillMap["name"] = %q, want "wa_name"`, got)
	}
	if len(c.PrefillMap) != 2 {
		t.Errorf("PrefillMap len = %d, want 2", len(c.PrefillMap))
	}
}

func TestLoad_ParsesPrefillMapAbsentIsEmptyNoError(t *testing.T) {
	setValid(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(c.PrefillMap) != 0 {
		t.Errorf("PrefillMap len = %d, want 0", len(c.PrefillMap))
	}
}

func TestLoad_HappyPath(t *testing.T) {
	setValid(t)
	t.Setenv("PORT", "9090")
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.LidmoAPIKey != "key_abc" || c.LidmoAssetFrom != "1555000111" || c.LidmoWebhookSecret != "whsec_x" {
		t.Errorf("lidmo fields wrong: %+v", c)
	}
	if c.TypebotPublicID != "my-flow" || c.TypebotAPIToken != "tok_123" {
		t.Errorf("typebot fields wrong: %+v", c)
	}
	if c.Port != 9090 {
		t.Errorf("Port = %d, want 9090", c.Port)
	}
}
