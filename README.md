<p align="center">
  <img src=".github/assets/logo.svg" width="88" height="88" alt="Raven logo">
</p>

<h1 align="center">Raven</h1>

<p align="center">
  A self-hosted alerting hub. Deploy it once, connect your channels,<br>
  and send alerts to WhatsApp, Discord and email from any app with one HTTP call.
</p>

<p align="center">
  <a href="#run-it-locally">Run it locally</a> ·
  <a href="#deploy">Deploy</a> ·
  <a href="#send-an-alert">API</a> ·
  <a href="#clients">Clients</a> ·
  <a href="#security">Security</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-c4f04d?style=flat-square&labelColor=171717" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/Go-1.26+-c4f04d?style=flat-square&labelColor=171717" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/Postgres-17-c4f04d?style=flat-square&labelColor=171717" alt="Postgres 17">
</p>

<p align="center">
  <img src="showcase/01-overview.png" alt="Raven overview: alert volume, delivery rate, held alerts and connection health" width="100%">
</p>

## Why Raven

- **Channels:** WhatsApp (linked device), Discord webhooks, email over SMTP (Gmail preset) or Microsoft 365 (Graph)
- **Reliable:** every alert is stored and queued before Raven answers. Retries with backoff, alerts held while a connection is down and released (or folded into a digest) when it's back
- **Watches itself:** health checks on every connection, instant WhatsApp logout detection, and system alerts about Raven sent over a different channel
- **One binary** (API + workers + dashboard) plus Postgres, with Caddy in front for TLS
- **Secure by default:** passkeys, encrypted secrets, hashed API keys, audit log

## Screens

<table>
  <tr>
    <td width="50%"><img src="showcase/09-alerts.png" alt="Alert list with delivery status per alert"><br><sub><b>Alerts.</b> Everything Raven received and where each one went.</sub></td>
    <td width="50%"><img src="showcase/10-alert-detail.png" alt="Alert detail drawer with deliveries and metadata"><br><sub><b>Alert detail.</b> Per-destination deliveries, dedupe count, metadata.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="showcase/04-checkout-routing.png" alt="Routing rules for a project"><br><sub><b>Routing.</b> Rules by level and tag, top to bottom, with defaults.</sub></td>
    <td width="50%"><img src="showcase/08-connections.png" alt="Connections list with health status"><br><sub><b>Connections.</b> Health-checked, with held alerts when one is down.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="showcase/15-whatsapp-qr.png" alt="Linking WhatsApp with a QR code"><br><sub><b>WhatsApp linking.</b> Scan a QR code or use a phone-number code.</sub></td>
    <td width="50%"><img src="showcase/17-whatsapp-groups.png" alt="Picking a WhatsApp group as a destination"><br><sub><b>Destinations.</b> Pick a WhatsApp group, Discord channel or mailbox.</sub></td>
  </tr>
</table>

<details>
<summary>More screens</summary>
<br>

| | |
|---|---|
| ![Projects](showcase/02-projects.png) | ![API keys](showcase/11-api-keys.png) |
| ![Destinations](showcase/03-checkout-destinations.png) | ![Project settings](showcase/12-checkout-settings.png) |
| ![Add a connection](showcase/13-add-connection.png) | ![WhatsApp linked](showcase/16-whatsapp-linked.png) |

</details>

## Send an alert

```bash
curl -X POST https://api.example.com/v1/alerts \
  -H "Authorization: Bearer $RAVEN_KEY" \
  -H "Content-Type: application/json" \
  -d '{"level":"critical","subject":"Payment sync failed","message":"Stripe webhook returned **500**","format":"markdown"}'
```

| Field | |
|---|---|
| `message` | Required. Up to 64 KB |
| `level` | `info` (default), `warning`, `critical` |
| `subject` | Email subject / bold title |
| `format` | `text`, `markdown` or `html`. Markdown (bold, italics, strikethrough, code, code blocks, quotes, lists, links) renders natively in every channel |
| `tags` | Used by routing rules |
| `destinations` | Send only to these destination slugs |
| `channels` | Keep only `email`, `discord` and/or `whatsapp` destinations |
| `metadata` | Key/value pairs, shown as fields |
| `attachments` | `[{filename, contentType, contentBase64}]` or `[{url, filename}]` (Raven downloads it; private addresses are refused) |
| `dedupeKey` | Repeats inside the project's dedupe window are counted, not sent |
| `expiresIn` | Drop the alert if it can't be sent within e.g. `30m`, `2h`, `1d` |

Send `Idempotency-Key: <uuid>` to make retries safe. `multipart/form-data` works too: a `payload` field with the JSON plus one or more `file` parts.

**Responses:** `202` queued (with per-destination status), `200` deduplicated, `400` bad input, `401` bad key, `403` project disabled, `413` too large, `422` nothing to send to, `429` rate limited (`Retry-After`).

Other endpoints for an API key:

- `GET /v1/destinations` lists the channels and destination slugs this key can use, and whether each is up
- `GET /v1/alerts/{id}` shows where an alert went
- `GET /v1/ping` checks the key

Full API docs, with examples in curl, JavaScript, Python and Go and a live key checker, are served at `/docs` on the API address (e.g. `https://api.example.com/docs`). Share that link with an API key and people can integrate on their own.

## Clients

Each one has no dependencies, doesn't throw or raise by default (failures are returned and logged), times out after 3 s, and retries once on network errors with the same idempotency key.

**Go** (`go get github.com/FunkyScientist/raven/clients/go`)

```go
rv := raven.New(os.Getenv("RAVEN_URL"), os.Getenv("RAVEN_KEY"))
rv.Critical(ctx, "Payment sync failed", "Stripe webhook 500 x3",
    raven.Tags("payments"), raven.Meta("orderId", id), raven.Dedupe("stripe-sync"))
rv.Go(raven.Warning, "Disk 85%", "db-1 /var at 85%") // fire and forget
```

**TypeScript** (`clients/ts`, a single file you can copy or build; works in Node 18+, Bun, Deno, edge runtimes)

```ts
import { Raven } from "@funkyscientist/raven-client";
const raven = new Raven({ url: process.env.RAVEN_URL!, key: process.env.RAVEN_KEY! });
await raven.critical("Payment sync failed", "Stripe webhook 500 x3", { tags: ["payments"] });
```

**Python** (3.9+, `pip install "git+https://github.com/FunkyScientist/raven#subdirectory=clients/python"`)

```python
from raven_alerts import Raven, attach_file
raven = Raven(os.environ["RAVEN_URL"], os.environ["RAVEN_KEY"])
raven.critical("Payment sync failed", "Stripe webhook 500 x3",
               tags=["payments"], attachments=[attach_file("report.csv")])
raven.send_async("warning", "Disk 85%", "db-1 /var at 85%")  # fire and forget
```

## Concepts

- **Connection:** an account Raven sends through (a WhatsApp number, a Discord webhook, a mailbox). Shared by all projects, so relinking WhatsApp once fixes every project.
- **Project:** one per app, with its own API keys, destinations, routing rules and behavior (hold while disconnected, expiry, digest, dedupe window, rate limit, retention).
- **Destination:** a connection plus a target (a WhatsApp group, a list of email addresses). Defaults get every alert unless routing rules say otherwise.
- **Routing rules:** "critical or tagged `payments` → WhatsApp + email". Rules run top to bottom, and **Stop here** skips the rest once a rule matches. Nothing matches → defaults.
- **System destinations** (Settings → System) get alerts about Raven itself: a connection going down (immediately for "needs action", after a minute for a plain disconnect), coming back, credentials about to expire. A connection never reports its own outage.

## Run it locally

Needs Go 1.26+, Node 22+ and Docker.

```bash
docker compose -f docker-compose.dev.yml up -d      # Postgres on :5433, Mailpit on :8025
cp .env.example .env                                # then set RAVEN_MASTER_KEY=$(openssl rand -base64 32)
cd web && npm ci && npm run build && cd ..          # builds the dashboard into internal/web/dist
go run ./cmd/raven serve
```

Open http://localhost:8081 and paste the setup token from the log. For dashboard development, run `npm run dev` in `web/` (port 5173, proxies the API to :8081).

```bash
make gen     # sqlc + OpenAPI spec + TypeScript types
make test    # Go tests + dashboard typecheck
```

## Deploy

```bash
cd deploy
cp .env.example .env        # hostnames, POSTGRES_PASSWORD, RAVEN_MASTER_KEY, URLs
docker compose up -d --build
docker compose logs raven | grep setup_token
```

Caddy gets certificates for both hostnames automatically. Postgres and Raven aren't exposed, only Caddy on 80/443. A 1 vCPU / 1–2 GB VPS is plenty. Allow only 22, 80 and 443 in the firewall.

**Keep `RAVEN_MASTER_KEY` in your password manager.** It encrypts connection secrets and isn't stored in the database, so restoring a backup without it means re-entering every secret.

Upgrades: `docker compose pull && docker compose up -d --build`. Migrations run at startup. Only one Raven instance can run against a database at a time; a second one refuses to start.

### Backups

`deploy/backup.sh` writes a gzipped `pg_dump` encrypted with [age](https://age-encryption.org) and keeps 14 days:

```bash
AGE_RECIPIENT=age1... ./backup.sh   # e.g. nightly from cron; copy ./backups off the server
```

### Monitoring

- `GET /healthz` on both ports, for uptime checks
- **Heartbeat URL** (Settings → System) is pinged every minute: point a dead-man switch at it to hear about the whole server being down
- `GET /metrics` on the dashboard port (signed-in, allowlisted IP or localhost): alerts, deliveries, send latency, held counts, connection status, queue depth

## WhatsApp

Linking uses WhatsApp's linked-devices feature through [whatsmeow](https://github.com/tulir/whatsmeow), which is unofficial. Use a **dedicated number**, keep that phone online (WhatsApp unlinks devices after ~14 days offline), and keep volumes operational: digests and pacing help. If the phone logs Raven out, the connection turns "needs action", alerts are held, a system alert goes out, and re-linking from the dashboard sends them on, with no changes to destinations.

## Security

- Sign in with a password or passkeys. Settings → Security offers *password or passkey*, *password then passkey*, or *passkey only* (needs 2+ passkeys)
- Argon2id passwords, rate-limited logins, server-side sessions (24 h idle, 7 days max), SameSite + origin checks against CSRF
- Connection secrets are AES-256-GCM encrypted and write-only in the API. API keys are stored as hashes
- Every admin route requires a session (enforced and tested route by route)
- Optional `RAVEN_DASHBOARD_ALLOWED_IPS`, or bind the dashboard to `127.0.0.1:8081` and use an SSH tunnel

Recovery from the server:

```bash
raven admin reset-password --email you@example.com
raven admin reset-passkeys --email you@example.com
raven admin create --email you@example.com      # instead of the setup page
raven admin rotate-key                          # after setting a new RAVEN_MASTER_KEY and the old one in RAVEN_MASTER_KEY_OLD
```

## Configuration

| Variable | Default | |
|---|---|---|
| `RAVEN_DATABASE_URL` | required | Postgres connection string |
| `RAVEN_MASTER_KEY` | required | base64, 32 bytes (`openssl rand -base64 32`) |
| `RAVEN_MASTER_KEY_OLD` | | Previous key, during rotation |
| `RAVEN_DASHBOARD_URL` | required | e.g. `https://raven.example.com` (passkeys and CSRF use it) |
| `RAVEN_API_URL` | required | e.g. `https://api.example.com` (shown in snippets) |
| `RAVEN_API_ADDR` | `:8080` | Alert API listener |
| `RAVEN_DASHBOARD_ADDR` | `:8081` | Dashboard listener |
| `RAVEN_DATA_DIR` | `/data` | Attachment storage |
| `RAVEN_TRUSTED_PROXIES` | | CIDRs whose `X-Forwarded-For` is trusted |
| `RAVEN_DASHBOARD_ALLOWED_IPS` | | CIDR allowlist for the dashboard |
| `RAVEN_LOG_LEVEL` / `RAVEN_LOG_FORMAT` | `info` / `json` | |
| `RAVEN_MAX_ATTACHMENT_MB` / `RAVEN_MAX_ALERT_MB` | `10` / `25` | |
| `RAVEN_WORKERS` | `10` | Concurrent deliveries |
| `RAVEN_METRICS` | `true` | Serve `/metrics` |

## Stack

Go (chi, Huma, pgx, sqlc, goose, River, whatsmeow, go-mail, go-webauthn) · Postgres 17 · React 19, TanStack Router and Query, Tailwind v4, Geist · Caddy

## Contributing

Issues and pull requests are welcome. For anything bigger than a fix, open an issue first so we can agree on the approach. Run `make test` (or `go test ./...` and `npm run typecheck` in `web/`) before sending a PR.

Found a security problem? Please don't open a public issue: report it privately through GitHub's **Security → Report a vulnerability** on this repository.

## License

[MIT](LICENSE)
