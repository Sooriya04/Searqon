import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { Searqon, SearqonTimeoutError } from "../dist/esm/index.js";

function makeChunkedStream(chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  return new ReadableStream({
    start(controller) {
      for (const chunk of chunks) {
        controller.enqueue(encoder.encode(chunk));
      }
      controller.close();
    },
  });
}

describe("Searqon SSE streaming", () => {
  it("searchStream() parses chunk-split SSE events and forwards X-Searxng-URL", async () => {
    let seenUrl = "";
    let seenHeaders: Record<string, string> = {};

    const sseChunks = [
      'event: discovery\ndata: {"query":"ai","provider":"searxng","to',
      'tal":2}\n\n: keepalive\nevent: result\ndata: {"title":"A","url":"https://a.com"}\n\n',
      'event: done\ndata: {"total":2}\n\n',
    ];

    const client = new Searqon({
      baseUrl: "http://localhost:7493",
      apiKey: "stream-key",
      fetch: async (input, init) => {
        seenUrl = String(input);
        seenHeaders = (init?.headers ?? {}) as Record<string, string>;
        return new Response(makeChunkedStream(sseChunks), {
          status: 200,
          headers: { "Content-Type": "text/event-stream" },
        });
      },
    });

    const events = [];
    for await (const evt of client.searchStream("ai", { searxngUrl: "http://searx:8080/" })) {
      events.push(evt);
    }

    assert.equal(
      seenUrl,
      "http://localhost:7493/search/stream?query=ai&searxng_url=http%3A%2F%2Fsearx%3A8080",
    );
    assert.equal(seenHeaders["Authorization"], "Bearer stream-key");
    assert.equal(seenHeaders["X-Searxng-URL"], "http://searx:8080");
    assert.equal(events.length, 3);
    assert.equal(events[0].event, "discovery");
    assert.equal(events[0].data.total, 2);
    assert.equal(events[1].event, "result");
    assert.equal(events[1].data.title, "A");
    assert.equal(events[2].event, "done");
  });

  it("crawlStream() posts stream:true and handles default message + done events", async () => {
    let seenBody: Record<string, unknown> = {};

    const sseChunks = [
      'data: {"title":"Home","content":"hi","url":"https://ex.com","duration":1,"domain":"ex.com"}\r\n\r\n',
      'event: done\r\ndata: {}\r\n\r\n',
    ];

    const client = new Searqon({
      fetch: async (_input, init) => {
        seenBody = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
        return new Response(makeChunkedStream(sseChunks), {
          status: 200,
          headers: { "Content-Type": "text/event-stream" },
        });
      },
    });

    const events = [];
    for await (const evt of client.crawlStream("https://ex.com", { limit: 4, depth: 2 })) {
      events.push(evt);
    }

    assert.deepEqual(seenBody, {
      url: "https://ex.com",
      limit: 4,
      depth: 2,
      stream: true,
    });
    assert.equal(events.length, 2);
    assert.equal(events[0].event, "message");
    assert.equal((events[0].data as { title: string }).title, "Home");
    assert.equal(events[1].event, "done");
  });

  it("throws SearqonTimeoutError when SSE stream stalls between chunks", async () => {
    const encoder = new TextEncoder();
    let pulls = 0;
    const client = new Searqon({
      timeoutMs: 30,
      fetch: async () =>
        new Response(
          new ReadableStream({
            pull(controller) {
              pulls += 1;
              if (pulls === 1) {
                controller.enqueue(encoder.encode('event: discovery\ndata: {"total":1}\n\n'));
                return;
              }
              return new Promise(() => {});
            },
          }),
          { status: 200, headers: { "Content-Type": "text/event-stream" } },
        ),
    });

    await assert.rejects(async () => {
      for await (const _evt of client.searchStream("stalled")) {
        // consume until stall timeout
      }
    }, SearqonTimeoutError);
  });

  it("cancels underlying ReadableStream on early break", async () => {
    const encoder = new TextEncoder();
    let cancelled = false;

    const client = new Searqon({
      fetch: async () =>
        new Response(
          new ReadableStream({
            start(controller) {
              controller.enqueue(encoder.encode('event: discovery\ndata: {"total":2}\n\n'));
              controller.enqueue(encoder.encode('event: result\ndata: {"title":"B"}\n\n'));
            },
            cancel() {
              cancelled = true;
            },
          }),
          { status: 200, headers: { "Content-Type": "text/event-stream" } },
        ),
    });

    for await (const evt of client.searchStream("early-break")) {
      assert.equal(evt.event, "discovery");
      break;
    }

    assert.equal(cancelled, true);
  });
});
