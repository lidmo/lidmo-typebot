# Self-hosting lidmo-typebot

One deployment bridges **one** Typebot flow to **one** Lidmo WhatsApp asset.
Run a separate deployment per flow/asset.

## Prerequisites

- A host with Docker + the Compose plugin.
- A domain name with a DNS **A record** pointing at the host (needed for the
  bundled Caddy to get a TLS certificate). Skip if you front the service with
  your own reverse proxy.
- From Lidmo: the BSP base URL, a developer-role **API key**, and the WhatsApp
  `phone_number_id` (the asset `from`).
- From Typebot: the base URL of your self-hosted Typebot, the **public id** of
  the published flow, and an **API token**.
- An **NTP-synchronized host clock**. The relay signs each webhook in the
  `X-Lidmo-Signature` header with a timestamp (`t=<unix_seconds>,v1=<hex>`), and this service only accepts signatures within a **300-second
  (5-minute) freshness window**. If the clock drifts more than 300 s, valid relay
  webhooks are rejected (401) and deliveries fail. Enable NTP with
  `systemd-timesyncd`, `chrony`, `ntpd`, or your platform's time sync, and verify
  with `timedatectl status` (expect `System clock synchronized: yes`).

Only the **Lidmo relay** delivers webhooks to this service (Typebot replies
synchronously, so it is called out, not in). The service must therefore be
reachable at a public **https** URL that the relay can POST to.

## 1. Configure

```bash
cp .env.example .env
```

Fill in everything **except** `LIDMO_WEBHOOK_SECRET` — that value is produced by
provisioning (step 2); leave it at its placeholder for now. Set `PUBLIC_BASE_URL`
to the external https URL this service is reachable at, and `PUBLIC_DOMAIN` to
the bare host of that URL (used only by the bundled Caddy). `STORE_PATH` can stay
unset: the Docker image defaults it to `/data/lidmo-typebot.db` on the persistent
volume.

## 2. Provision the relay webhook (one-shot)

This registers the Lidmo relay **WebhookEndpoint** for your asset and writes the
generated signing secret to a `0600` file named `lidmo-typebot.secret`. It reads
`LIDMO_API_KEY` from `.env` and never prints the secret. Mount a directory and
set it as the working directory so the file lands on your host:

```bash
set -a; . ./.env; set +a      # export .env into this shell
mkdir -p out
docker compose run --rm -v "$PWD/out:/out" -w /out --entrypoint /provision connector \
  -lidmo-base "$LIDMO_BASE_URL" \
  -asset "$LIDMO_ASSET_FROM" \
  -public-base "$PUBLIC_BASE_URL"
```

It prints the registered webhook URL and the asset, and writes the signing
secret to `out/lidmo-typebot.secret`. Copy that value into `.env`, then delete
the file:

```bash
cat out/lidmo-typebot.secret   # the signing secret (shown only here)
# ...set LIDMO_WEBHOOK_SECRET in .env to that value...
rm out/lidmo-typebot.secret
```

Running provision again registers **another** relay endpoint and overwrites the
secret file; use the most recent secret, and remove stale endpoints in the Lidmo
console if you re-run it.

## 3. Start

**Turnkey TLS** (bundled Caddy gets a Let's Encrypt cert for `PUBLIC_DOMAIN`):

```bash
docker compose --profile tls up -d
```

**Bring your own reverse proxy** (no Caddy; service published on loopback):

```bash
docker compose -f docker-compose.yml -f docker-compose.byo.yml up -d
```

Then point your proxy at `http://127.0.0.1:8080` and make sure `PUBLIC_BASE_URL`
matches the external https URL it serves.

## 4. Verify

```bash
curl -fsS https://YOUR_DOMAIN/healthz && echo ok
docker compose logs -f connector
```

## 5. Pre-production smoke test (do this once, on the first real flow)

Three facts about the live Typebot/Meta APIs could not be verified without a
live instance. Confirm them end to end before trusting the deployment:

1. **Session expiry / 404 shape (B-SESSION).** Let a conversation's Typebot
   session expire (or clear it), then send another inbound WhatsApp message. The
   flow should **restart** (a fresh `startChat`), not stall. If the connector
   logs show `continueChat` failing on an expired session without restarting,
   your Typebot's session-gone response differs from what the connector treats
   as "start over" (HTTP 404).
2. **Image URL fetchability (B-MEDIA).** If the flow sends an image bubble,
   confirm it arrives on WhatsApp. The connector passes the Typebot image URL
   through as a link, so Meta must be able to fetch that URL publicly. If the
   image never arrives, the Typebot host is not serving a publicly fetchable
   URL (v1 is link-passthrough only — it does not re-upload media).
3. **Response field shapes (B-INPUT-SHAPE).** Send a plain text message and then
   a button/list reply through a real flow. Both should advance the flow. If
   replies don't take, your self-hosted Typebot's `startChat`/`continueChat`
   response shape (`messages[]`, `input`, `richText`/`markdown`) differs from
   what the translator expects.

## Updating

```bash
docker compose pull && docker compose --profile tls up -d
```

## v1 limits

See the "v1 limits (known)" section of the [README](../README.md).
