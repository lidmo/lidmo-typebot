# lidmo-typebot

A single-tenant bridge that puts a WhatsApp number's conversation (a lidmo-bsp
asset) inside a [Typebot](https://typebot.io) flow and sends the bot's replies
back over WhatsApp — using **only** the lidmo-bsp public HTTP API and the
Typebot chat HTTP API. No changes to the lidmo-bsp core.

Lídmo stays the **official WhatsApp channel** (Tech Provider); Typebot runs the
conversational flow. One deploy per client: one asset ↔ one Typebot `publicId`.

## How it works

```
WhatsApp ─▶ lidmo-bsp Relay ─▶ POST /webhooks/lidmo ─▶ [verify HMAC, dedup, ack 2xx]
                                                        └▶ worker (serial per phone)
                                                             ├▶ Typebot startChat/continueChat
                                                             └▶ translate reply ─▶ lidmo-bsp POST /v1/messages ─▶ WhatsApp
```

- **Inbound** `message.received` from the Relay → resolve/open the phone's
  Typebot session → feed the customer's message (`startChat` first,
  `continueChat` after) → receive `messages[]` + `input`.
- **Outbound** each bot bubble → the matching WhatsApp primitive via
  `POST /v1/messages` (`from` = asset, `client_reference` for idempotency).
- **Interactive** a Typebot choice input becomes WhatsApp buttons (≤3) or a list
  (4–10); the chosen reply's title feeds the next `continueChat`.
- **Ack-then-async** the webhook verifies the HMAC, dedups, and acks 2xx within
  the Relay's 15 s window; processing runs in a worker serialized per phone.

## Configuration

All `*_BASE_URL` must be absolute **https** (dev needs a tunnel). See
[`.env.example`](.env.example).

| Variable | Required | Description |
|---|---|---|
| `LIDMO_BASE_URL` | yes | lidmo-bsp base URL (https) |
| `LIDMO_API_KEY` | yes | developer-role API key (lidmo-bsp console) |
| `LIDMO_ASSET_FROM` | yes | asset `phone_number_id`; used as `from` and webhook filter |
| `LIDMO_WEBHOOK_SECRET` | yes | relay signing secret (from `provision`) |
| `TYPEBOT_BASE_URL` | yes | Typebot self-host base URL (https) |
| `TYPEBOT_PUBLIC_ID` | yes | the published flow's public id |
| `TYPEBOT_API_TOKEN` | yes | Typebot API token |
| `PUBLIC_BASE_URL` | yes | where this service is reachable (https) |
| `PORT` | no | listen port (default `8080`) |
| `STORE_PATH` | no | bbolt state file (default `state.db`; Docker `/data/lidmo-typebot.db`) |
| `TYPEBOT_PREFILL_<ATTR>` | no | maps a contact attribute (`PHONE`, `NAME`) to a Typebot flow variable name; unset ⇒ no prefill |

## Onboarding

1. **Operator (once):** mint a `developer` API key in the lidmo-bsp console; in
   Typebot, publish the flow and mint an API token. Put both in the env.
2. **Register the webhook (once):**
   ```sh
   LIDMO_API_KEY=<key> ./provision \
     -lidmo-base https://api.lidmo.example \
     -asset <phone_number_id> \
     -public-base https://typebot-bridge.lidmo.example
   ```
   This registers the relay `WebhookEndpoint` (`asset_external_ids=[asset]`,
   `event_types=["message.received"]`) and writes the generated signing secret
   to `lidmo-typebot.secret` (chmod 600). Move its contents into
   `LIDMO_WEBHOOK_SECRET`, then delete the file. The secret is never printed.
3. **Run:** set the env and start the service (`./lidmo-typebot` or the Docker
   image). Health probe: `GET /healthz`.

## Docker

```sh
docker build -t lidmo-typebot .
docker run --env-file .env -p 8080:8080 -v lidmo-typebot-data:/data lidmo-typebot
```

A published multi-arch image is at `ghcr.io/lidmo/lidmo-typebot`.

## Self-hosting

For a turnkey single-tenant deployment — `docker compose` with a bundled Caddy
(auto-HTTPS) or your own reverse proxy, plus the one-shot provisioning step —
see [docs/self-hosting.md](docs/self-hosting.md).

## Delivery semantics

- **Ack-then-async, advance-once.** The webhook verifies the HMAC, dedups, and
  acks 2xx within the Relay's 15 s window, then processes in a per-phone serial
  worker. The Typebot flow is advanced, and the event marked processed, **before**
  the WhatsApp send — so a duplicate relay delivery never advances the flow twice.
- **Outbound is best-effort.** Because the flow is marked advanced before sending
  and the Relay already got its 2xx, a failed WhatsApp send (transient BSP error,
  or a suspended tenant) **drops that bubble** rather than re-advancing the flow;
  there is no persistent outbound retry queue in v1. Low-volume single-tenant.
- **Long choice labels are matched correctly.** WhatsApp truncates button/row
  titles (20/24 chars) for display, but the reply is resolved back to the exact
  Typebot label via the stored option-id map — long labels still match the flow.

## v1 limits (known)

- **Single-tenant, one flow** per deploy (one asset ↔ one `publicId`).
- **Inbound media → text**: `continueChat` takes only a string, so a customer's
  media becomes its caption (or a short type marker); flows that must *receive*
  a file are not served in v1 (B-IN-MEDIA).
- **Choice > 10 options unsupported**: the WhatsApp list caps at 10 and a
  numbered-text fallback would break reply-title matching; split the flow.
- **Multi-bubble order is best-effort** (B-ORDER): `POST /v1/messages` is async
  and unordered per recipient; text bubbles are coalesced, but a turn mixing
  text + media + interactive may arrive out of order. No bot-side fix without
  changing lidmo-bsp.
- **Session-expiry shape** (B-SESSION) and **message/input JSON shape**
  (B-INPUT-SHAPE) are pinned to the documented Typebot API; verify against the
  client's self-host version at first onboarding.
- **No billing/Pix/PSP**: transport only. Charging, if any, lives inside the
  Typebot flow (e.g. an HTTP Request block) — the bridge never sees it.

## License

Apache License 2.0 — see [LICENSE](LICENSE) and [NOTICE](NOTICE). Copyright 2026 Lídmo.
