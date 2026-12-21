// Package config loads and validates the single-tenant connector configuration
// from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config is the fully-validated connector configuration.
type Config struct {
	LidmoBaseURL       string // absolute https
	LidmoAPIKey        string
	LidmoAssetFrom     string // phone_number_id used as `from` and asset filter
	LidmoWebhookSecret string // WebhookEndpoint signing secret (relay HMAC)
	TypebotBaseURL     string // absolute https (self-host base)
	TypebotPublicID    string // the flow
	TypebotAPIToken    string
	PrefillMap         map[string]string // contact attribute -> Typebot flow variable name; may be empty
	PublicBaseURL      string            // absolute https, no trailing slash
	Port               int               // default 8080
}

const prefillPrefix = "TYPEBOT_PREFILL_"

// Load reads the configuration from the environment and validates it.
func Load() (Config, error) {
	c := Config{
		LidmoBaseURL:       strings.TrimRight(os.Getenv("LIDMO_BASE_URL"), "/"),
		LidmoAPIKey:        os.Getenv("LIDMO_API_KEY"),
		LidmoAssetFrom:     os.Getenv("LIDMO_ASSET_FROM"),
		LidmoWebhookSecret: os.Getenv("LIDMO_WEBHOOK_SECRET"),
		TypebotBaseURL:     strings.TrimRight(os.Getenv("TYPEBOT_BASE_URL"), "/"),
		TypebotPublicID:    os.Getenv("TYPEBOT_PUBLIC_ID"),
		TypebotAPIToken:    os.Getenv("TYPEBOT_API_TOKEN"),
		PublicBaseURL:      strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"),
		PrefillMap:         map[string]string{},
	}

	for _, f := range []struct {
		name, val string
	}{
		{"LIDMO_BASE_URL", c.LidmoBaseURL},
		{"TYPEBOT_BASE_URL", c.TypebotBaseURL},
		{"PUBLIC_BASE_URL", c.PublicBaseURL},
	} {
		if err := requireHTTPS(f.name, f.val); err != nil {
			return Config{}, err
		}
	}

	for _, f := range []struct {
		name, val string
	}{
		{"LIDMO_API_KEY", c.LidmoAPIKey},
		{"LIDMO_ASSET_FROM", c.LidmoAssetFrom},
		{"LIDMO_WEBHOOK_SECRET", c.LidmoWebhookSecret},
		{"TYPEBOT_PUBLIC_ID", c.TypebotPublicID},
		{"TYPEBOT_API_TOKEN", c.TypebotAPIToken},
	} {
		if f.val == "" {
			return Config{}, fmt.Errorf("%s is required", f.name)
		}
	}

	c.Port = 8080
	if p := os.Getenv("PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("PORT must be a positive integer, got %q", p)
		}
		c.Port = n
	}

	// TYPEBOT_PREFILL_<ATTR>=<flowVarName>: the suffix names a contact attribute
	// (lowercased), the value is the Typebot flow variable to fill with it.
	for _, kv := range os.Environ() {
		eq := strings.IndexByte(kv, '=')
		if eq < 0 {
			continue
		}
		name, val := kv[:eq], kv[eq+1:]
		if !strings.HasPrefix(name, prefillPrefix) {
			continue
		}
		attr := strings.ToLower(strings.TrimPrefix(name, prefillPrefix))
		val = strings.TrimSpace(val)
		if attr == "" || val == "" {
			continue
		}
		c.PrefillMap[attr] = val
	}

	return c, nil
}

func requireHTTPS(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is required", name)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%s must be an absolute https URL, got %q", name, raw)
	}
	return nil
}
