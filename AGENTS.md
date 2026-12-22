# lidmo-typebot — Contexto do Repositório

> Conector standalone **single-tenant** entre um ativo WhatsApp do `lidmo-bsp` e
> um fluxo **Typebot** (Go, `bbolt`). **Zero mudança no `lidmo-bsp`.**
> Escopo: **apenas transporte** de mensagens (sem billing, Pix ou PSP).

## Estado real (2026-12-22)

- Repo público `github.com/lidmo/lidmo-typebot`, **`main`, tag `v0.1.0`** +
  PR #2 (pacote self-host) mergeado.
- Imagem multi-arch **pública** no GHCR: `ghcr.io/lidmo/lidmo-typebot`
  (`.github/workflows/{ci,release}.yml`). Guia em `docs/self-hosting.md`.

## Arquitetura e contrato com o `lidmo-bsp`

- Binários: `cmd/lidmo-typebot` e `cmd/provision` (registra `WebhookEndpoint`
  com `event_types=["message.received"]` e grava secret `0600`).
- Endpoints: `POST /webhooks/lidmo`, `GET /healthz`.
- Superfície BSP consumida: Relay `message.received` + `POST /v1/messages`
  (`from` + `client_reference`).
- **Semântica:** ack-then-async (2xx imediato, worker serial por telefone),
  **advance-once** (marca processado antes do envio) e saída **best-effort**
  (sem fila de retry persistente no v1). `ReplyID` mapeia rótulos truncados.

## Blockers / limites v1 (validar no 1º onboarding real)

- Verificar no Typebot real: forma de expiração/404 (`B-SESSION`), URLs de mídia
  acessíveis pela Meta (`B-MEDIA`) e campos HTTP self-host (`B-INPUT-SHAPE`).
- Mídia inbound vira texto (`B-IN-MEDIA`); choice >10 opções não suportado;
  ordem de múltiplas bolhas best-effort (`B-ORDER`).

## Manutenção

- Após validar os blockers no 1º onboarding ou lançar nova tag, atualize
  `../lidmo-bsp/docs/delivery-plan.md` (§17) e
  `../lidmo-bsp/docs/integration-channels-map.md`.
- `CLAUDE.md` contém apenas `@AGENTS.md`; edite sempre este arquivo.
