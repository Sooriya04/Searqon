import { SearqonConnectionError, SearqonTimeoutError } from "./errors.js";

export interface ParsedSseEvent {
  event: string;
  data: unknown;
}

export interface ParseSseOptions {
  timeoutMs?: number;
  signal?: AbortSignal;
}

async function readChunkWithTimeout(
  reader: ReadableStreamDefaultReader<Uint8Array>,
  timeoutMs?: number,
  signal?: AbortSignal,
): Promise<ReadableStreamReadResult<Uint8Array>> {
  if (signal?.aborted) {
    throw new SearqonConnectionError("SSE stream aborted");
  }
  if ((!timeoutMs || timeoutMs <= 0) && !signal) {
    return reader.read();
  }

  let timer: ReturnType<typeof setTimeout> | undefined;
  let onAbort: (() => void) | undefined;

  try {
    const abortOrTimeout = new Promise<never>((_resolve, reject) => {
      if (timeoutMs && timeoutMs > 0) {
        timer = setTimeout(() => {
          reject(new SearqonTimeoutError(`SSE stream read timed out after ${timeoutMs}ms`));
        }, timeoutMs);
      }
      if (signal) {
        onAbort = () => {
          reject(new SearqonConnectionError("SSE stream aborted"));
        };
        signal.addEventListener("abort", onAbort, { once: true });
      }
    });

    return await Promise.race([reader.read(), abortOrTimeout]);
  } finally {
    if (timer !== undefined) {
      clearTimeout(timer);
    }
    if (signal && onAbort) {
      signal.removeEventListener("abort", onAbort);
    }
  }
}

export async function* parseSseStream(
  body: ReadableStream<Uint8Array> | null,
  options?: ParseSseOptions,
): AsyncGenerator<ParsedSseEvent> {
  if (!body) {
    return;
  }

  const reader = body.getReader();
  const decoder = new TextDecoder("utf-8");
  let buffer = "";
  let eventName = "message";
  let dataLines: string[] = [];

  const flushEvent = (): ParsedSseEvent | null => {
    if (dataLines.length === 0) {
      eventName = "message";
      return null;
    }
    const rawData = dataLines.join("\n");
    const currentEvent = eventName;
    eventName = "message";
    dataLines = [];

    let parsed: unknown = rawData;
    try {
      parsed = JSON.parse(rawData);
    } catch {
      parsed = { raw: rawData };
    }
    return { event: currentEvent, data: parsed };
  };

  let completed = false;

  try {
    while (true) {
      const { value, done } = await readChunkWithTimeout(
        reader,
        options?.timeoutMs,
        options?.signal,
      );
      if (done) {
        break;
      }

      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split(/\r?\n/);
      buffer = lines.pop() ?? "";

      for (const line of lines) {
        if (line === "") {
          const evt = flushEvent();
          if (evt) {
            yield evt;
          }
          continue;
        }
        if (line.startsWith(":")) {
          continue;
        }
        if (line.startsWith("event:")) {
          eventName = line.slice(6).trim() || "message";
        } else if (line.startsWith("data:")) {
          const val = line.slice(5);
          dataLines.push(val.startsWith(" ") ? val.slice(1) : val);
        }
      }
    }

    buffer += decoder.decode();
    if (buffer.length > 0) {
      for (const line of buffer.split(/\r?\n/)) {
        if (line === "") {
          const evt = flushEvent();
          if (evt) {
            yield evt;
          }
        } else if (line.startsWith("event:")) {
          eventName = line.slice(6).trim() || "message";
        } else if (line.startsWith("data:")) {
          const val = line.slice(5);
          dataLines.push(val.startsWith(" ") ? val.slice(1) : val);
        }
      }
    }

    const trailing = flushEvent();
    if (trailing) {
      yield trailing;
    }
    completed = true;
  } finally {
    if (!completed) {
      await reader.cancel().catch(() => {});
    }
    reader.releaseLock();
  }
}
