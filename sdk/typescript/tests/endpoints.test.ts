import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { Searqon } from "../dist/esm/index.js";

function createMockClient(
  handler: (path: string, body: Record<string, unknown>, headers: Record<string, string>) => unknown,
) {
  return new Searqon({
    baseUrl: "http://localhost:7493",
    apiKey: "k-test",
    fetch: async (input, init) => {
      const url = new URL(String(input));
      const body = init?.body ? (JSON.parse(String(init.body)) as Record<string, unknown>) : {};
      const headers = (init?.headers ?? {}) as Record<string, string>;
      const data = handler(url.pathname, body, headers);
      return new Response(JSON.stringify({ success: true, data }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    },
  });
}

describe("Searqon core endpoints", () => {
  it("search() posts expected snake_case payload and per-request X-Searxng-URL", async () => {
    let seenPath = "";
    let seenBody: Record<string, unknown> = {};
    let seenHeaders: Record<string, string> = {};

    const client = createMockClient((path, body, headers) => {
      seenPath = path;
      seenBody = body;
      seenHeaders = headers;
      return { query: "agents", results: [], total: 0, duration: 12, provider: "searxng" };
    });

    const resp = await client.search("agents", {
      limit: 3,
      scrape: false,
      bypassCache: true,
      maxWords: 500,
      maxTokens: 1000,
      summarize: true,
      extractSchema: "title, url",
      searxngUrl: "http://custom-searx:8080/",
    });

    assert.equal(seenPath, "/search");
    assert.equal(seenHeaders["X-Searxng-URL"], "http://custom-searx:8080");
    assert.deepEqual(seenBody, {
      query: "agents",
      limit: 3,
      scrape: false,
      bypass_cache: true,
      max_words: 500,
      max_tokens: 1000,
      summarize: true,
      extract_schema: "title, url",
      searxng_url: "http://custom-searx:8080",
    });
    assert.equal(resp.query, "agents");
  });

  it("scrape() and scrapeBatch() hit /scrape and /scrape/batch", async () => {
    const calls: Array<{ path: string; body: Record<string, unknown> }> = [];
    const client = createMockClient((path, body) => {
      calls.push({ path, body });
      if (path === "/scrape/batch") {
        return {
          results: [
            { title: "A", content: "a", url: "https://a.com", duration: 1, domain: "a.com" },
          ],
        };
      }
      return { title: "B", content: "b", url: "https://b.com", duration: 1, domain: "b.com" };
    });

    const single = await client.scrape("https://b.com", {
      format: "text",
      stealthLevel: "headless",
      chunk: true,
    });
    assert.equal(single.title, "B");
    assert.equal(calls[0].path, "/scrape");
    assert.equal(calls[0].body.stealth_level, "headless");
    assert.equal(calls[0].body.chunk, true);

    const batch = await client.scrapeBatch(["https://a.com"]);
    assert.equal(batch.length, 1);
    assert.equal(batch[0].url, "https://a.com");
    assert.equal(calls[1].path, "/scrape/batch");

    const chunked = await client.scrapeChunked("https://b.com");
    assert.equal(chunked.title, "B");
    assert.equal(calls[2].path, "/scrape/chunked");
    assert.equal(calls[2].body.chunk, true);
  });

  it("pipeline(), map(), crawl(), and extract() post expected payloads", async () => {
    const seen: Record<string, Record<string, unknown>> = {};
    const client = createMockClient((path, body) => {
      seen[path] = body;
      if (path === "/pipeline") {
        return { query: "q", fetched_at: "now", sources: [], total_chunks: 0, duration_ms: 5 };
      }
      if (path === "/map") {
        return { base_url: "https://ex.com", links: [], total_found: 0, duration: 1 };
      }
      if (path === "/crawl") {
        return { base_url: "https://ex.com", pages: [], total_crawled: 0, duration: 1 };
      }
      return { price: "$10" };
    });

    await client.pipeline("q", { maxSources: 4, maxChunks: 20, bypassCache: true });
    assert.deepEqual(seen["/pipeline"], {
      query: "q",
      max_sources: 4,
      max_chunks: 20,
      bypass_cache: true,
    });

    await client.map("https://ex.com", { limit: 25 });
    assert.deepEqual(seen["/map"], { url: "https://ex.com", limit: 25 });

    await client.crawl("https://ex.com", { limit: 5, depth: 2, format: "markdown" });
    assert.deepEqual(seen["/crawl"], {
      url: "https://ex.com",
      limit: 5,
      depth: 2,
      format: "markdown",
    });

    const extracted = await client.extract("https://ex.com", {
      selectors: { price: ".price" },
      schema: "price",
    });
    assert.equal(extracted.price, "$10");
    assert.deepEqual(seen["/extract"], {
      url: "https://ex.com",
      bypass_cache: false,
      selectors: { price: ".price" },
      schema: "price",
    });
  });
});
