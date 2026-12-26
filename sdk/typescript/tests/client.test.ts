import assert from "node:assert/strict";
import { describe, it } from "node:test";
import {
  Searqon,
  SearqonAPIError,
  SearqonBlockedError,
  SearqonConnectionError,
  SearqonRateLimitError,
  SearqonTimeoutError,
} from "../dist/esm/index.js";

describe("Searqon client transport", () => {
  it("normalizes baseUrl/searxngUrl and sends auth headers with health()", async () => {
    let capturedUrl = "";
    let capturedHeaders: Record<string, string> = {};

    const client = new Searqon({
      baseUrl: "http://localhost:7493///",
      apiKey: "secret-key",
      searxngUrl: "http://searx:8080/",
      fetch: async (input, init) => {
        capturedUrl = String(input);
        capturedHeaders = (init?.headers ?? {}) as Record<string, string>;
        return new Response(
          JSON.stringify({ success: true, data: { status: "ok", engine: "searqon" } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      },
    });

    const res = await client.health();
    assert.equal(capturedUrl, "http://localhost:7493/health");
    assert.equal(capturedHeaders["Authorization"], "Bearer secret-key");
    assert.equal(capturedHeaders["X-Searxng-URL"], "http://searx:8080");
    assert.equal(res.status, "ok");
    assert.equal(res.engine, "searqon");
  });

  it("supports string baseUrl constructor and binary pdf()/screenshot()", async () => {
    const seenBodies: string[] = [];
    const bytes = new Uint8Array([0x25, 0x50, 0x44, 0x46]);

    const client = new Searqon("http://localhost:7493", {
      fetch: async (_input, init) => {
        seenBodies.push(String(init?.body ?? ""));
        return new Response(bytes, {
          status: 200,
          headers: { "Content-Type": "application/pdf" },
        });
      },
    });

    const pdfOut = await client.pdf("https://example.com");
    const shotOut = await client.screenshot("https://example.org");
    assert.deepEqual(Array.from(pdfOut), [0x25, 0x50, 0x44, 0x46]);
    assert.deepEqual(Array.from(shotOut), [0x25, 0x50, 0x44, 0x46]);
    assert.equal(seenBodies[0], JSON.stringify({ url: "https://example.com", format: "pdf" }));
    assert.equal(seenBodies[1], JSON.stringify({ url: "https://example.org", format: "pdf" }));
  });

  it("maps HTTP errors and success:false envelopes to typed SearqonAPIError subclasses", async () => {
    const rateClient = new Searqon({
      fetch: async () =>
        new Response(JSON.stringify({ error: "slow down" }), { status: 429 }),
    });
    await assert.rejects(() => rateClient.health(), SearqonRateLimitError);

    const blockedClient = new Searqon({
      fetch: async () =>
        new Response(
          JSON.stringify({ error: { message: "Blocked by anti-bot", error_type: "BLOCKED" } }),
          { status: 403 },
        ),
    });
    await assert.rejects(() => blockedClient.health(), SearqonBlockedError);

    const envelopeErrClient = new Searqon({
      fetch: async () =>
        new Response(
          JSON.stringify({ success: false, error: { message: "bad", type: "INVALID" } }),
          { status: 200 },
        ),
    });
    await assert.rejects(() => envelopeErrClient.health(), SearqonAPIError);
  });

  it("throws SearqonTimeoutError when timeoutMs elapses", async () => {
    const client = new Searqon({
      timeoutMs: 25,
      fetch: async (_input, init) =>
        new Promise((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            reject(new DOMException("Aborted", "AbortError"));
          });
        }),
    });

    await assert.rejects(() => client.health(), SearqonTimeoutError);
  });

  it("throws SearqonConnectionError on network failure or caller abort", async () => {
    const netClient = new Searqon({
      fetch: async () => {
        throw new TypeError("fetch failed");
      },
    });
    await assert.rejects(() => netClient.health(), SearqonConnectionError);

    const ac = new AbortController();
    ac.abort();
    await assert.rejects(() => netClient.health({ signal: ac.signal }), SearqonConnectionError);
  });

  it("rejects JSON or empty HTTP 200 responses from pdf()", async () => {
    const jsonPdfClient = new Searqon({
      fetch: async () =>
        new Response(JSON.stringify({ success: false, error: "boom" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    });
    await assert.rejects(() => jsonPdfClient.pdf("https://example.com"), SearqonAPIError);

    const emptyPdfClient = new Searqon({
      fetch: async () =>
        new Response(new Uint8Array(0), {
          status: 200,
          headers: { "Content-Type": "application/pdf" },
        }),
    });
    await assert.rejects(() => emptyPdfClient.pdf("https://example.com"), SearqonAPIError);
  });

  it("throws SearqonTimeoutError when response body stalls after headers arrive", async () => {
    const stalledClient = new Searqon({
      timeoutMs: 30,
      fetch: async () =>
        new Response(
          new ReadableStream({
            pull() {
              return new Promise(() => {});
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
    });

    await assert.rejects(() => stalledClient.health(), SearqonTimeoutError);
  });

  it("classifies plain HTTP 403 as SearqonBlockedError and HTTP 200 success:false as statusCode 500", async () => {
    const client403 = new Searqon({
      fetch: async () => new Response(JSON.stringify({ error: "forbidden" }), { status: 403 }),
    });
    await assert.rejects(
      () => client403.health(),
      (err: unknown) => err instanceof SearqonBlockedError && err.statusCode === 403,
    );

    const client200False = new Searqon({
      fetch: async () =>
        new Response(JSON.stringify({ success: false, error: "boom" }), { status: 200 }),
    });
    await assert.rejects(
      () => client200False.health(),
      (err: unknown) => err instanceof SearqonAPIError && err.statusCode === 500,
    );
  });
});
