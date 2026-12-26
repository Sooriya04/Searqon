import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { describe, it } from "node:test";
import {
  Searqon,
  SearqonAPIError,
  SearqonConnectionError,
  SearqonTimeoutError,
} from "../dist/esm/index.js";

describe("Cross-runtime & edge-case coverage", () => {
  it("preserves Authorization, X-Searxng-URL, and User-Agent with custom fetch", async () => {
    const captured: Record<string, string>[] = [];
    const customFetch = async (_input: string | URL | Request, init?: RequestInit) => {
      captured.push((init?.headers ?? {}) as Record<string, string>);
      return new Response(JSON.stringify({ status: "ok" }), { status: 200 });
    };

    const client = new Searqon({
      baseUrl: "http://localhost:7493",
      apiKey: "tok_123",
      searxngUrl: "http://searx.internal:8080/",
      userAgent: "CustomAgent/2.0",
      fetch: customFetch,
    });

    await client.health();
    assert.equal(captured[0]["Authorization"], "Bearer tok_123");
    assert.equal(captured[0]["X-Searxng-URL"], "http://searx.internal:8080");
    assert.equal(captured[0]["User-Agent"], "CustomAgent/2.0");
  });

  it("loads cleanly via CommonJS require()", () => {
    const require = createRequire(import.meta.url);
    const cjs = require("../dist/cjs/index.js") as Record<string, unknown>;
    assert.equal(cjs.SDK_NAME, "searqon");
    assert.equal(typeof cjs.Searqon, "function");
    assert.equal(typeof cjs.SearqonError, "function");
    assert.equal(typeof cjs.SearqonAPIError, "function");
    assert.equal(typeof cjs.SearqonRateLimitError, "function");
    assert.equal(typeof cjs.SearqonBlockedError, "function");
    assert.equal(typeof cjs.SearqonTimeoutError, "function");
    assert.equal(typeof cjs.SearqonConnectionError, "function");
  });

  it("aborts in-flight requests cleanly via AbortSignal without throwing SearqonTimeoutError", async () => {
    const ac = new AbortController();
    const client = new Searqon({
      timeoutMs: 5_000,
      fetch: async (_input, init) =>
        new Promise((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            reject(new DOMException("Aborted", "AbortError"));
          });
          setTimeout(() => ac.abort(), 15);
        }),
    });

    await assert.rejects(
      () => client.search("test", { signal: ac.signal }),
      (err: unknown) =>
        err instanceof SearqonConnectionError && !(err instanceof SearqonTimeoutError),
    );
  });

  it("handles HTTP 500 plain-text errors and invalid JSON 200 responses", async () => {
    const textErrClient = new Searqon({
      fetch: async () => new Response("Internal Server Error", { status: 500 }),
    });
    await assert.rejects(
      () => textErrClient.map("https://example.com"),
      (err: unknown) => err instanceof SearqonAPIError && err.statusCode === 500,
    );

    const badJsonClient = new Searqon({
      fetch: async () => new Response("<html>not json</html>", { status: 200 }),
    });
    await assert.rejects(() => badJsonClient.health(), SearqonAPIError);
  });
});
