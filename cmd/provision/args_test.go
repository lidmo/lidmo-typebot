package main

import "testing"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validArgs() []string {
	return []string{"-lidmo-base", "https://api.test", "-asset", "111", "-public-base", "https://bridge.test"}
}

func TestParseProvisionArgs_RejectsNonHTTPS(t *testing.T) {
	args := []string{"-lidmo-base", "http://api.test", "-asset", "111", "-public-base", "https://bridge.test"}
	if _, err := parseProvisionArgs(args, env(map[string]string{"LIDMO_API_KEY": "k"})); err == nil {
		t.Fatal("expected error for non-https lidmo-base")
	}
	args = []string{"-lidmo-base", "https://api.test", "-asset", "111", "-public-base", "ftp://bridge.test"}
	if _, err := parseProvisionArgs(args, env(map[string]string{"LIDMO_API_KEY": "k"})); err == nil {
		t.Fatal("expected error for non-https public-base")
	}
}

func TestParseProvisionArgs_ReadsSecretsFromEnvOnly(t *testing.T) {
	// API key comes from env, not a flag.
	in, err := parseProvisionArgs(validArgs(), env(map[string]string{"LIDMO_API_KEY": "secret-key"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if in.LidmoAPIKey != "secret-key" {
		t.Errorf("api key = %q, want from env", in.LidmoAPIKey)
	}

	// Missing env key → error.
	if _, err := parseProvisionArgs(validArgs(), env(nil)); err == nil {
		t.Fatal("expected error when LIDMO_API_KEY unset")
	}

	// Passing the key (or a Typebot token) as a flag is rejected (no such flag).
	for _, bad := range [][]string{
		append(validArgs(), "-api-key", "x"),
		append(validArgs(), "-typebot-token", "y"),
	} {
		if _, err := parseProvisionArgs(bad, env(map[string]string{"LIDMO_API_KEY": "k"})); err == nil {
			t.Errorf("expected error for secret passed as flag: %v", bad)
		}
	}
}

func TestParseProvisionArgs_HappyPath(t *testing.T) {
	in, err := parseProvisionArgs(validArgs(), env(map[string]string{"LIDMO_API_KEY": "k"}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if in.LidmoBaseURL != "https://api.test" || in.LidmoAssetFrom != "111" || in.PublicBaseURL != "https://bridge.test" || in.LidmoAPIKey != "k" {
		t.Errorf("input = %+v", in)
	}
}
