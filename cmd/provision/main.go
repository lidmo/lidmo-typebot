// Command provision registers this connector's relay WebhookEndpoint on
// lidmo-bsp and writes the generated signing secret to a 0600 file for the
// operator to move into LIDMO_WEBHOOK_SECRET. It never prints the secret.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/lidmo/lidmo-typebot/internal/lidmo"
)

const secretFile = "lidmo-typebot.secret"

func main() {
	in, err := parseProvisionArgs(os.Args[1:], os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "provision:", err)
		fmt.Fprintln(os.Stderr, "usage: provision -lidmo-base https://... -asset <phone_number_id> -public-base https://...  (LIDMO_API_KEY from env)")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	client := lidmo.NewClient(in.LidmoBaseURL, in.LidmoAPIKey, &http.Client{Timeout: 10 * time.Second})
	webhookURL := in.PublicBaseURL + "/webhooks/lidmo"

	secret, err := client.RegisterWebhookEndpoint(ctx, webhookURL, []string{in.LidmoAssetFrom}, []string{"message.received"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "provision: register webhook endpoint failed:", err)
		os.Exit(1)
	}

	// Deliver the secret via a 0600 file — never print it.
	if err := os.WriteFile(secretFile, []byte(secret), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "provision: could not write secret file:", err)
		os.Exit(1)
	}

	fmt.Println("WebhookEndpoint registered.")
	fmt.Println("  webhook URL:", webhookURL)
	fmt.Println("  asset:      ", in.LidmoAssetFrom)
	fmt.Printf("  signing secret written to %q (chmod 600)\n", secretFile)
	fmt.Println("Next: set LIDMO_WEBHOOK_SECRET to that file's contents, then delete the file.")
}
