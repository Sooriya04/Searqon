export interface ParsedSseEvent {
  event: string;
  data: unknown;
}

export async function* parseSseStream(
  body: ReadableStream<Uint8Array> | null,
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

  const processLine = (line: string): ParsedSseEvent | null => {
    if (line === "") {
      return flushEvent();
    }
    if (line.startsWith(":")) {
      return null;
    }
    if (line.startsWith("event:")) {
      eventName = line.slice(6).trim() || "message";
    } else if (line.startsWith("data:")) {
      const val = line.slice(5);
      dataLines.push(val.startsWith(" ") ? val.slice(1) : val);
    }
    return null;
  };

  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) {
        break;
      }

      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split(/\r?\n/);
      buffer = lines.pop() ?? "";

      for (const line of lines) {
        const evt = processLine(line);
        if (evt) {
          yield evt;
        }
      }
    }

    buffer += decoder.decode();
    if (buffer.length > 0) {
      for (const line of buffer.split(/\r?\n/)) {
        const evt = processLine(line);
        if (evt) {
          yield evt;
        }
      }
    }

    const trailing = flushEvent();
    if (trailing) {
      yield trailing;
    }
  } finally {
    reader.releaseLock();
  }
}
