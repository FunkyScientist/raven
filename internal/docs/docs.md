# Raven API

Send alerts to WhatsApp, Discord and email with one HTTP call.

- Base URL: `{{.BaseURL}}`
- Auth: `Authorization: Bearer <key>` (or `X-Raven-Key: <key>`). Keys start with `rvn_live_` and belong to one project.
- Requests and responses are JSON. Errors are `application/problem+json`.
- OpenAPI 3.1 spec: {{.BaseURL}}/openapi.json
- This page as HTML: {{.BaseURL}}/docs

## Endpoints at a glance

| Method | Path | What it does |
| --- | --- | --- |
| `POST` | `/v1/alerts` | Send an alert. Returns `202` once it's queued. |
| `GET` | `/v1/destinations` | What this key can send to: project, channels, destinations. |
| `GET` | `/v1/alerts/{id}` | Where an alert went: one entry per delivery. |
| `GET` | `/v1/ping` | Check a key. Returns `{"ok": true, "project": "<slug>"}`. |

## Quick start

The smallest useful alert. It goes to the project's default destinations.

```sh
curl -X POST {{.BaseURL}}/v1/alerts \
  -H "Authorization: Bearer $RAVEN_KEY" \
  -H "Content-Type: application/json" \
  -d '{"level":"warning","subject":"Disk 85%","message":"db-1 /var is at 85%"}'
```

```js
const res = await fetch("{{.BaseURL}}/v1/alerts", {
  method: "POST",
  headers: {
    Authorization: `Bearer ${process.env.RAVEN_KEY}`,
    "Content-Type": "application/json",
  },
  body: JSON.stringify({ level: "warning", subject: "Disk 85%", message: "db-1 /var is at 85%" }),
});
console.log(res.status, await res.json()); // 202 { alertId, deliveries: [...] }
```

```python
import os, requests

r = requests.post(
    "{{.BaseURL}}/v1/alerts",
    headers={"Authorization": f"Bearer {os.environ['RAVEN_KEY']}"},
    json={"level": "warning", "subject": "Disk 85%", "message": "db-1 /var is at 85%"},
    timeout=3,
)
print(r.status_code, r.json())  # 202 {"alertId": ..., "deliveries": [...]}
```

Raven stores and queues the alert before answering, then delivers it in the background, retrying if a platform is slow or down. A `202` means it's safely queued.

## POST /v1/alerts

Send an alert. Only `message` is required. Body is `application/json`, or `multipart/form-data` for file uploads (see Attachments).

| Field | Type | Description |
| --- | --- | --- |
| `message` | string, **required** | The alert body, up to 64 KB. |
| `level` | string | `info` (default), `warning` or `critical`. Shown as a color and an emoji, and used by routing. |
| `subject` | string | Short title: the email subject, the bold first line in chat apps. Up to 300 characters. |
| `format` | string | `text`, `markdown` or `html`. Defaults to the project's setting. |
| `tags` | string[] | Labels like `payments`. Routing rules can send tagged alerts to different places. Up to 20. |
| `metadata` | object | Key/value pairs shown as fields under the message, e.g. `{"env":"prod","orderId":"A-1029"}`. |
| `destinations` | string[] | Send only to these destination slugs, skipping routing. Get slugs from `GET /v1/destinations`. |
| `channels` | string[] | Keep only destinations on these channels: `email`, `discord`, `whatsapp`. |
| `attachments` | object[] | Files to include. Each is `{filename, contentType, contentBase64}` or `{url, filename?}`. |
| `dedupeKey` | string | Repeats with the same key inside the project's dedupe window are counted instead of sent. |
| `expiresIn` | string | Drop the alert if it can't be delivered within this time, e.g. `30m`, `2h`, `1d`. |

Optional header: `Idempotency-Key: <uuid>`. Retrying with the same key returns the original alert instead of creating a second one.

Full example:

```sh
curl -X POST {{.BaseURL}}/v1/alerts \
  -H "Authorization: Bearer $RAVEN_KEY" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: 6f1c2b9e-3d1a-4c55-9f0e-2a7b8c9d0e11" \
  -d '{
    "level": "critical",
    "subject": "Payment sync failed",
    "message": "Stripe webhook returned **500** for 3 attempts.",
    "format": "markdown",
    "tags": ["payments", "stripe"],
    "metadata": { "env": "prod", "orderId": "A-1029" },
    "dedupeKey": "stripe-sync",
    "expiresIn": "2h"
  }'
```

Response `202 Accepted`, one entry per destination. Delivery `status` is `pending` (queued) or `held` (that platform is down; it'll be sent when it reconnects).

```json
{
  "alertId": "0193b1e2-6e1d-7c45-9a0b-3c4d5e6f7a8b",
  "deduplicated": false,
  "deliveries": [
    { "id": "…", "destination": "ops-group", "channel": "whatsapp", "status": "pending" },
    { "id": "…", "destination": "oncall-email", "channel": "email", "status": "held",
      "note": "connection disconnected; will send on reconnect" }
  ]
}
```

If the alert repeats a `dedupeKey` inside the dedupe window you get `200 OK` and nothing is sent:

```json
{ "alertId": "<the original alert>", "deduplicated": true, "count": 14 }
```

A retry with an `Idempotency-Key` that was already used also returns `200 OK`, with the original alert's body.

## GET /v1/destinations

What this key can send to: the project, each channel, and every destination with its slug and live status.

```sh
curl {{.BaseURL}}/v1/destinations -H "Authorization: Bearer $RAVEN_KEY"
```

```json
{
  "project": { "slug": "shop-portal", "name": "Shop Portal", "enabled": true, "defaultFormat": "markdown" },
  "channels": [
    { "channel": "whatsapp", "available": true, "destinations": ["ops-group"] },
    { "channel": "email", "available": true, "destinations": ["oncall-email"] }
  ],
  "destinations": [
    { "slug": "ops-group", "name": "Ops group", "channel": "whatsapp", "provider": "whatsapp",
      "isDefault": true, "minLevel": "info", "status": "healthy", "available": true }
  ]
}
```

- `isDefault`: gets alerts that don't name destinations (unless routing rules apply).
- `minLevel`: default deliveries below this level are skipped for this destination.
- `available` is `false` while the platform is down. You can still send: those alerts are held and delivered when it reconnects.

## GET /v1/alerts/{id}

Where an alert went. Only alerts from this key's project are visible; others return `404`.

```sh
curl {{.BaseURL}}/v1/alerts/0193b1e2-6e1d-7c45-9a0b-3c4d5e6f7a8b -H "Authorization: Bearer $RAVEN_KEY"
```

```json
{
  "id": "0193b1e2-…", "level": "critical", "subject": "Payment sync failed", "message": "…", "tags": ["payments"],
  "createdAt": "2026-11-25T14:02:11Z",
  "deliveries": [
    { "id": "…", "destination": "ops-group", "channel": "whatsapp", "status": "sent", "attempts": 1, "sentAt": "2026-11-25T14:02:13Z" },
    { "id": "…", "destination": "oncall-email", "channel": "email", "status": "failed", "attempts": 8, "error": "…" }
  ]
}
```

Delivery `status`: `pending`, `sending`, `held`, `sent`, `failed`, `expired`, `suppressed` (folded into a digest) or `cancelled`.

## GET /v1/ping

Checks a key. Handy in a health check or CI.

```sh
curl {{.BaseURL}}/v1/ping -H "Authorization: Bearer $RAVEN_KEY"
# {"ok": true, "project": "shop-portal"}
```

## Formatting

With `"format": "markdown"`, the same message looks right in every channel: `**bold**`, `*italic*`, `~~strike~~`, `` `code` ``, fenced code blocks, `> quotes`, `- lists` / `1. lists` and `[links](https://…)` (shown as `text (url)` in WhatsApp).

Line breaks are kept as written. Discord shows Markdown natively, WhatsApp gets its own formatting, and email gets a styled HTML version plus a plain-text copy. `html` is sanitized for email and converted to Markdown for chat apps; `text` is sent as is.

Levels: `info` 🔵, `warning` 🟠, `critical` 🔴. Every message ends with a small footer: project, time (UTC) and a short alert ID.

## Attachments

Up to 10 files, 10 MB each and 25 MB per alert by default. Images show inline on WhatsApp and Discord; other files arrive as documents. If a file is too big for a platform, the message still goes out with a note saying the file was left off.

Inline (base64):

```json
"attachments": [
  { "filename": "failed-orders.csv", "contentType": "text/csv", "contentBase64": "b3JkZXJfaWQsYW1vdW50Ci4uLg==" }
]
```

By URL. Raven downloads the file when the alert arrives. The URL must be public: private network addresses are refused, and a broken URL fails the request with `422 attachment_fetch_failed`.

```json
"attachments": [ { "url": "https://files.example.com/report.pdf", "filename": "report.pdf" } ]
```

Multipart upload. Send the JSON (without `attachments`) in a `payload` field and each file as a `file` part:

```sh
curl -X POST {{.BaseURL}}/v1/alerts \
  -H "Authorization: Bearer $RAVEN_KEY" \
  -F 'payload={"level":"critical","subject":"Nightly export failed","message":"Log attached."}' \
  -F "file=@export.log" \
  -F "file=@screenshot.png;type=image/png"
```

## Where alerts go

Destinations are set up in the Raven dashboard. Your request can narrow them down.

1. If you pass `destinations`, exactly those are used. An unknown or disabled slug returns `422 unknown_destination`.
2. Otherwise the project's routing rules run, matching on `level` and `tags`.
3. If no rule matches, the project's default destinations are used.
4. `channels`, if given, then keeps only those channels, and each destination's minimum level applies.

If nothing is left you get `422 no_destinations`.

## Retries and duplicates

- **Idempotency.** Send an `Idempotency-Key` header (a UUID) and retry with the same key if a request times out.
- **Dedupe.** Alerts with the same `dedupeKey` inside the project's window (10 minutes by default) are counted, not sent.
- **Delivery retries.** Raven retries failed sends with backoff, up to 8 attempts. If a platform is down, alerts are held and sent when it's back; many held alerts become one summary message.
- **Expiry.** Held or retrying alerts older than `expiresIn` (or the project default) are dropped instead of arriving late.
- **Rate limit.** Each project has a per-minute limit (60 by default). Over it you get `429` with a `Retry-After` header.

Don't let alerting break your app: use a short timeout (2–3 s), don't wait for delivery, and log instead of crashing when Raven can't be reached.

## Errors

Errors return `application/problem+json` with a machine-readable `code` and a human-readable `detail`:

```json
{ "status": 422, "code": "unknown_destination", "title": "unknown or disabled destination: ops", "detail": "unknown or disabled destination: ops", "destinations": ["ops"] }
```

| Status | Codes | Retry? |
| --- | --- | --- |
| `400` | `invalid_json`, `invalid_message`, `invalid_subject`, `invalid_level`, `invalid_format`, `invalid_channel`, `invalid_tags`, `invalid_attachment`, `invalid_expires_in` | No, fix the request |
| `401` | `unauthorized`: missing, invalid or revoked key | No |
| `403` | `project_disabled`: the project is paused | No |
| `404` | `not_found`: no such alert in this project | No |
| `413` | `too_large`, `too_many_files`, `attachment_too_large` | No |
| `415` | `unsupported_media_type`: not JSON or multipart | No |
| `422` | `no_destinations`, `unknown_destination`, `attachment_fetch_failed` | No |
| `429` | `rate_limited` | After `Retry-After` seconds |
| `5xx` | `internal` | Yes, with the same `Idempotency-Key` |

## Client libraries

Small, dependency-free clients that never throw by default, time out after 3 s, and retry safely. They live in the Raven repository under `clients/`; plain HTTP works just as well.

```ts
import { Raven } from "@funkyscientist/raven-client"; // clients/ts

const raven = new Raven({ url: "{{.BaseURL}}", key: process.env.RAVEN_KEY! });
await raven.critical("Payment sync failed", "Stripe webhook 500 x3", {
  tags: ["payments"],
  metadata: { orderId: "A-1029" },
  dedupeKey: "stripe-sync",
});
// resolves { ok: false, error } instead of throwing; pass { throwOnError: true } to throw
```

```python
from raven_alerts import Raven, attach_file  # clients/python

raven = Raven("{{.BaseURL}}", os.environ["RAVEN_KEY"])
raven.critical("Payment sync failed", "Stripe webhook 500 x3",
               tags=["payments"], metadata={"orderId": "A-1029"},
               attachments=[attach_file("failed-orders.csv")])
raven.send_async("warning", "Disk 85%", "db-1 /var at 85%")  # fire and forget
```

```go
import raven "github.com/FunkyScientist/raven/clients/go"

rv := raven.New("{{.BaseURL}}", os.Getenv("RAVEN_KEY"))
rv.Critical(ctx, "Payment sync failed", "Stripe webhook 500 x3",
	raven.Tags("payments"), raven.Meta("orderId", "A-1029"), raven.Dedupe("stripe-sync"))
rv.Go(raven.Warning, "Disk 85%", "db-1 /var at 85%") // fire and forget
```
