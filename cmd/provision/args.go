package main

import (
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// ProvisionInput is the validated configuration for registering the relay
// WebhookEndpoint. The API key comes from the environment, never a flag.
type ProvisionInput struct {
	LidmoBaseURL   string
	LidmoAPIKey    string
	LidmoAssetFrom string
	PublicBaseURL  string
}

// parseProvisionArgs parses flags and reads the API key from env. Unknown flags
// (e.g. an attempt to pass a secret as a flag) are rejected by the flag set.
func parseProvisionArgs(args []string, env func(string) string) (ProvisionInput, error) {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	base := fs.String("lidmo-base", "", "lidmo-bsp base URL (https)")
	asset := fs.String("asset", "", "asset phone_number_id used as `from` and webhook asset filter")
	pub := fs.String("public-base", "", "public base URL of this connector (https)")
	if err := fs.Parse(args); err != nil {
		return ProvisionInput{}, err
	}

	in := ProvisionInput{
		LidmoBaseURL:   strings.TrimRight(*base, "/"),
		LidmoAssetFrom: *asset,
		PublicBaseURL:  strings.TrimRight(*pub, "/"),
		LidmoAPIKey:    env("LIDMO_API_KEY"),
	}
	if err := requireHTTPS("lidmo-base", in.LidmoBaseURL); err != nil {
		return ProvisionInput{}, err
	}
	if err := requireHTTPS("public-base", in.PublicBaseURL); err != nil {
		return ProvisionInput{}, err
	}
	if in.LidmoAssetFrom == "" {
		return ProvisionInput{}, fmt.Errorf("-asset is required")
	}
	if in.LidmoAPIKey == "" {
		return ProvisionInput{}, fmt.Errorf("LIDMO_API_KEY must be set in the environment")
	}
	return in, nil
}

func requireHTTPS(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("-%s is required", name)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("-%s must be an absolute https URL, got %q", name, raw)
	}
	return nil
}
