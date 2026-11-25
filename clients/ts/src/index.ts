/**
 * Tiny client for the Raven alert API.
 *
 * - No dependencies; uses the global fetch (Node 18+, Bun, Deno, browsers, edge runtimes).
 * - Never throws by default: failures resolve to `{ ok: false, error }` and are logged.
 * - 3 s timeout, one retry on network errors with the same Idempotency-Key.
 *
 * ```ts
 * const raven = new Raven({ url: process.env.RAVEN_URL!, key: process.env.RAVEN_KEY! });
 * await raven.alert({ level: "critical", subject: "Payment sync failed", message: "Stripe 500 x3", tags: ["payments"] });
 * ```
 */

export type Level = "info" | "warning" | "critical";
export type Format = "text" | "markdown" | "html";
export type Channel = "email" | "discord" | "whatsapp";

export interface Attachment {
  filename?: string;
  contentType?: string;
  /** base64 file contents */
  contentBase64?: string;
  /** or a URL Raven downloads itself */
  url?: string;
}

export interface AlertInput {
  level?: Level;
  subject?: string;
  message: string;
  format?: Format;
  tags?: string[];
  channels?: Channel[];
  /** destination slugs */
  destinations?: string[];
  attachments?: Attachment[];
  metadata?: Record<string, unknown>;
  dedupeKey?: string;
  /** e.g. "30m", "2h", "1d" */
  expiresIn?: string;
}

export interface Delivery {
  id: string;
  destination: string;
  channel: string;
  status: string;
  note?: string;
}

export interface RavenError {
  status?: number;
  code: string;
  message: string;
  retryAfter?: number;
}

export type AlertResult =
  | { ok: true; alertId: string; deduplicated: boolean; count?: number; deliveries: Delivery[] }
  | { ok: false; error: RavenError };

export interface DestinationInfo {
  slug: string;
  name: string;
  channel: Channel;
  provider: string;
  isDefault: boolean;
  minLevel: Level;
  status: string;
  available: boolean;
}

export interface RavenOptions {
  url: string;
  key: string;
  /** per-request timeout in ms (default 3000) */
  timeout?: number;
  /** throw RavenRequestError instead of resolving { ok: false } */
  throwOnError?: boolean;
  /** where failures are reported when not throwing (default console.error) */
  onError?: (error: RavenError, input?: AlertInput) => void;
  fetch?: typeof fetch;
}

export class RavenRequestError extends Error {
  constructor(public readonly detail: RavenError) {
    super(`raven: ${detail.status ?? "network"} ${detail.code}: ${detail.message}`);
    this.name = "RavenRequestError";
  }
}

function uuid(): string {
  const c = globalThis.crypto;
  if (c?.randomUUID) return c.randomUUID();
  const b = new Uint8Array(16);
  c.getRandomValues(b);
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const h = [...b].map((x) => x.toString(16).padStart(2, "0")).join("");
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

export class Raven {
  private url: string;
  private key: string;
  private timeout: number;
  private throwOnError: boolean;
  private onError: (e: RavenError, input?: AlertInput) => void;
  private fetchImpl: typeof fetch;

  constructor(opts: RavenOptions) {
    this.url = opts.url.replace(/\/+$/, "");
    this.key = opts.key;
    this.timeout = opts.timeout ?? 3000;
    this.throwOnError = opts.throwOnError ?? false;
    this.onError = opts.onError ?? ((e) => console.error(`[raven] alert failed: ${e.code}: ${e.message}`));
    this.fetchImpl = opts.fetch ?? globalThis.fetch.bind(globalThis);
  }

  /** Send an alert. Resolves { ok: false } on failure unless throwOnError is set. */
  async alert(input: AlertInput): Promise<AlertResult> {
    const idem = uuid();
    let last: RavenError = { code: "unknown", message: "not sent" };
    for (let attempt = 0; attempt < 2; attempt++) {
      const r = await this.request<{ alertId: string; deduplicated: boolean; count?: number; deliveries?: Delivery[] }>("POST", "/v1/alerts", input, idem);
      if (r.ok) return { ok: true, alertId: r.data.alertId, deduplicated: r.data.deduplicated, count: r.data.count, deliveries: r.data.deliveries ?? [] };
      last = r.error;
      if (r.error.status !== undefined) break; // HTTP errors aren't retried; network errors are, once
    }
    return this.fail(last, input);
  }

  info(subject: string, message: string, extra: Partial<AlertInput> = {}) {
    return this.alert({ ...extra, level: "info", subject, message });
  }
  warning(subject: string, message: string, extra: Partial<AlertInput> = {}) {
    return this.alert({ ...extra, level: "warning", subject, message });
  }
  critical(subject: string, message: string, extra: Partial<AlertInput> = {}) {
    return this.alert({ ...extra, level: "critical", subject, message });
  }

  /** Lists the destinations and channels this key can use. */
  async destinations(): Promise<DestinationInfo[]> {
    const r = await this.request<{ destinations: DestinationInfo[] }>("GET", "/v1/destinations");
    if (r.ok) return r.data.destinations;
    this.fail(r.error);
    return [];
  }

  /** True when the key works. */
  async ping(): Promise<boolean> {
    return (await this.request("GET", "/v1/ping")).ok;
  }

  private fail(error: RavenError, input?: AlertInput): AlertResult {
    if (this.throwOnError) throw new RavenRequestError(error);
    try {
      this.onError(error, input);
    } catch {
      /* never let logging crash the host app */
    }
    return { ok: false, error };
  }

  private async request<T>(method: string, path: string, body?: unknown, idem?: string): Promise<{ ok: true; data: T } | { ok: false; error: RavenError }> {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), this.timeout);
    try {
      const headers: Record<string, string> = { Authorization: `Bearer ${this.key}` };
      if (body !== undefined) headers["Content-Type"] = "application/json";
      if (idem) headers["Idempotency-Key"] = idem;
      const res = await this.fetchImpl(this.url + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), signal: ctrl.signal });
      const text = await res.text();
      let json: Record<string, unknown> = {};
      try {
        json = text ? JSON.parse(text) : {};
      } catch {
        /* non-JSON body */
      }
      if (!res.ok) {
        const ra = Number(res.headers.get("Retry-After"));
        return {
          ok: false,
          error: { status: res.status, code: String(json.code ?? "http_error"), message: String(json.detail ?? res.statusText), retryAfter: Number.isFinite(ra) && ra > 0 ? ra : undefined },
        };
      }
      return { ok: true, data: json as T };
    } catch (e) {
      const aborted = (e as Error)?.name === "AbortError";
      return { ok: false, error: { code: aborted ? "timeout" : "network_error", message: aborted ? `no response within ${this.timeout}ms` : String((e as Error)?.message ?? e) } };
    } finally {
      clearTimeout(timer);
    }
  }
}

export default Raven;
