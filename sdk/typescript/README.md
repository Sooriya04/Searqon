# Searqon TypeScript / Node.js / Bun SDK

Official zero-dependency TypeScript SDK for the **Searqon** web intelligence engine. Built on standard Web APIs (`fetch`, `AbortSignal`, `ReadableStream`, `TextDecoder`, `Uint8Array`) with dual **ESM** and **CommonJS** builds, running natively on **Node.js 20+** and **Bun 1.1+**.

## Installation

```bash
npm install searqon
# or
bun add searqon
```

## Quick Start

```ts
import { Searqon } from "searqon";

const client = new Searqon({
  baseUrl: "http://localhost:7493",
  apiKey: process.env.SEARQON_API_KEY,
  timeoutMs: 30_000,
});

const health = await client.health();
console.log(health.status);

const results = await client.search("autonomous web agents", {
  limit: 5,
  scrape: true,
});
for (const item of results.results) {
  console.log(item.title, item.url);
}
```

## Core Methods

- `health(options?)` — `GET /health`
- `search(query, options?)` — `POST /search`
- `scrape(url, options?)` — `POST /scrape`
- `scrapeBatch(urls, options?)` — `POST /scrape/batch`
- `pipeline(query, options?)` — `POST /pipeline`
- `map(url, options?)` — `POST /map`
- `crawl(url, options?)` — `POST /crawl`
- `extract(url, options?)` — `POST /extract`
- `pdf(url, options?)` / `screenshot(url, options?)` — `POST /pdf` (returns `Uint8Array`)

## Native SSE Streaming

```ts
for await (const evt of client.searchStream("model context protocol")) {
  console.log(evt.event, evt.data);
}

for await (const page of client.crawlStream("https://example.com", { limit: 5, depth: 1 })) {
  console.log(page.event, page.data);
}
```

## Error Handling

All HTTP, envelope, timeout, and network errors map to typed subclasses:

- `SearqonError` (base)
- `SearqonConnectionError`
- `SearqonTimeoutError`
- `SearqonAPIError` (`statusCode`, `errorType`, `retryable`, `details`)
- `SearqonRateLimitError`
- `SearqonBlockedError`

## Development

```bash
cd sdk/typescript
npm ci
npm run typecheck
npm run build
npm test
bun test tests/
```
