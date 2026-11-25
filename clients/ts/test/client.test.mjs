import { test } from "node:test";
import assert from "node:assert/strict";
import { Raven, RavenRequestError } from "../dist/index.js";

const fakeFetch = (status, body, headers = {}) => async (url, init) => {
  fakeFetch.last = { url, init };
  return new Response(JSON.stringify(body), { status, headers });
};

test("sends an alert with auth and an idempotency key", async () => {
  const f = fakeFetch(202, { alertId: "a1", deduplicated: false, deliveries: [{ id: "d", destination: "ops", channel: "discord", status: "pending" }] });
  const r = await new Raven({ url: "http://x/", key: "k", fetch: f }).critical("Down", "db-1", { tags: ["db"] });
  assert.equal(r.ok, true);
  assert.equal(r.alertId, "a1");
  const { url, init } = fakeFetch.last;
  assert.equal(url, "http://x/v1/alerts");
  assert.equal(init.headers.Authorization, "Bearer k");
  assert.match(init.headers["Idempotency-Key"], /^[0-9a-f-]{36}$/);
  assert.deepEqual(JSON.parse(init.body), { tags: ["db"], level: "critical", subject: "Down", message: "db-1" });
});

test("never throws by default", async () => {
  const errs = [];
  const r = await new Raven({ url: "http://x", key: "k", fetch: fakeFetch(429, { code: "rate_limited", detail: "slow" }, { "Retry-After": "3" }), onError: (e) => errs.push(e) }).info("a", "b");
  assert.equal(r.ok, false);
  assert.equal(r.error.code, "rate_limited");
  assert.equal(r.error.retryAfter, 3);
  assert.equal(errs.length, 1);
});

test("retries once on network errors, then reports", async () => {
  let calls = 0;
  const f = async () => {
    calls++;
    throw new TypeError("fetch failed");
  };
  const r = await new Raven({ url: "http://x", key: "k", fetch: f, onError: () => {} }).info("a", "b");
  assert.equal(r.ok, false);
  assert.equal(calls, 2);
});

test("throwOnError throws a typed error", async () => {
  await assert.rejects(new Raven({ url: "http://x", key: "k", throwOnError: true, fetch: fakeFetch(401, { code: "unauthorized", detail: "bad key" }) }).info("a", "b"), RavenRequestError);
});
