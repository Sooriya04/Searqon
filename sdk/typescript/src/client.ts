import {
  SearqonAPIError,
  SearqonConnectionError,
  SearqonTimeoutError,
  classifyAPIError,
} from "./errors.js";
import { parseSseStream } from "./sse.js";
import type {
  CrawlOptions,
  CrawlResult,
  CrawlStreamEvent,
  ExtractOptions,
  FetchLike,
  HealthResponse,
  MapOptions,
  MapResult,
  PipelineOptions,
  PipelineResponse,
  ScrapeOptions,
  ScrapeResult,
  SearchOptions,
  SearchResponse,
  SearchStreamEvent,
  SearqonClientOptions,
} from "./models.js";

export const DEFAULT_BASE_URL = "http://localhost:7493";
export const DEFAULT_TIMEOUT_MS = 30_000;
export const DEFAULT_USER_AGENT = "Searqon-TS-SDK/0.1.0";

export interface RequestOptions {
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

export class Searqon {
  readonly baseUrl: string;
  readonly searxngUrl?: string;
  readonly timeoutMs: number;

  protected readonly apiKey?: string;
  protected readonly userAgent: string;
  protected readonly fetchImpl: FetchLike;

  constructor(
    optionsOrBaseUrl?: string | SearqonClientOptions,
    extraOptions?: Omit<SearqonClientOptions, "baseUrl">,
  ) {
    const opts: SearqonClientOptions =
      typeof optionsOrBaseUrl === "string"
        ? { ...extraOptions, baseUrl: optionsOrBaseUrl }
        : optionsOrBaseUrl ?? {};

    this.baseUrl = (opts.baseUrl ?? DEFAULT_BASE_URL).replace(/\/+$/, "");
    this.searxngUrl = opts.searxngUrl ? opts.searxngUrl.replace(/\/+$/, "") : undefined;
    this.timeoutMs = opts.timeoutMs ?? DEFAULT_TIMEOUT_MS;
    this.apiKey = opts.apiKey;
    this.userAgent = opts.userAgent ?? DEFAULT_USER_AGENT;
    this.fetchImpl = opts.fetch ?? globalThis.fetch;

    if (typeof this.fetchImpl !== "function") {
      throw new SearqonConnectionError(
        "No fetch implementation available. Pass options.fetch or run on Node 18+/Bun.",
      );
    }
  }

  protected buildHeaders(
    extra?: Record<string, string>,
    jsonBody = false,
  ): Record<string, string> {
    const headers: Record<string, string> = {
      "User-Agent": this.userAgent,
    };
    if (jsonBody) {
      headers["Content-Type"] = "application/json";
    }
    if (this.apiKey) {
      headers["Authorization"] = `Bearer ${this.apiKey}`;
    }
    if (this.searxngUrl) {
      headers["X-Searxng-URL"] = this.searxngUrl;
    }
    if (extra) {
      for (const [key, value] of Object.entries(extra)) {
        if (value !== undefined) {
          headers[key] = value;
        }
      }
    }
    return headers;
  }

  protected async executeFetch<R = Response>(
    path: string,
    init: RequestInit,
    externalSignal?: AbortSignal,
    readBody?: (response: Response) => Promise<R>,
  ): Promise<R> {
    const url = `${this.baseUrl}${path.startsWith("/") ? path : `/${path}`}`;
    const controller = new AbortController();
    let timedOut = false;

    const onExternalAbort = () => {
      controller.abort(externalSignal?.reason);
    };

    if (externalSignal) {
      if (externalSignal.aborted) {
        throw new SearqonConnectionError(`Request to ${path} was aborted`);
      }
      externalSignal.addEventListener("abort", onExternalAbort, { once: true });
    }

    let timer: ReturnType<typeof setTimeout> | undefined;
    if (this.timeoutMs > 0) {
      timer = setTimeout(() => {
        timedOut = true;
        controller.abort();
      }, this.timeoutMs);
    }

    const raceWithAbort = <T>(promise: Promise<T>): Promise<T> => {
      if (controller.signal.aborted) {
        return Promise.reject(new DOMException("Aborted", "AbortError"));
      }
      let onControllerAbort: (() => void) | undefined;
      return Promise.race([
        promise,
        new Promise<never>((_resolve, reject) => {
          onControllerAbort = () => {
            reject(new DOMException("Aborted", "AbortError"));
          };
          controller.signal.addEventListener("abort", onControllerAbort, { once: true });
        }),
      ]).finally(() => {
        if (onControllerAbort) {
          controller.signal.removeEventListener("abort", onControllerAbort);
        }
      });
    };

    try {
      const response = await this.fetchImpl(url, {
        ...init,
        signal: controller.signal,
      });

      if (!response.ok) {
        const rawBody = await raceWithAbort(response.text()).catch(() => "");
        throw classifyAPIError(response.status, rawBody);
      }

      if (readBody) {
        return await raceWithAbort(readBody(response));
      }

      return response as unknown as R;
    } catch (err) {
      if (err instanceof SearqonAPIError || err instanceof SearqonConnectionError) {
        throw err;
      }
      if (timedOut) {
        throw new SearqonTimeoutError(
          `Request to ${path} timed out after ${this.timeoutMs}ms`,
        );
      }
      if (externalSignal?.aborted) {
        throw new SearqonConnectionError(`Request to ${path} was aborted`);
      }
      const message = err instanceof Error ? err.message : String(err);
      throw new SearqonConnectionError(
        `Failed to connect to Searqon at ${this.baseUrl}: ${message}`,
      );
    } finally {
      if (timer !== undefined) {
        clearTimeout(timer);
      }
      if (externalSignal) {
        externalSignal.removeEventListener("abort", onExternalAbort);
      }
    }
  }

  protected async requestJson<T>(
    method: "GET" | "POST",
    path: string,
    body?: unknown,
    opts?: RequestOptions,
  ): Promise<T> {
    const hasBody = body !== undefined;
    const { status, rawText } = await this.executeFetch(
      path,
      {
        method,
        headers: this.buildHeaders(opts?.headers, hasBody),
        body: hasBody ? JSON.stringify(body) : undefined,
      },
      opts?.signal,
      async (response) => ({
        status: response.status,
        rawText: await response.text(),
      }),
    );

    let parsed: unknown;
    try {
      parsed = rawText ? JSON.parse(rawText) : {};
    } catch (err) {
      throw new SearqonAPIError(
        `Invalid JSON response from ${path}: ${err instanceof Error ? err.message : String(err)}`,
        { statusCode: status },
      );
    }

    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      const record = parsed as Record<string, unknown>;
      if (record.success === false) {
        throw classifyAPIError(status >= 400 ? status : 500, rawText);
      }
      if ("data" in record && record.data !== undefined) {
        return record.data as T;
      }
    }

    return parsed as T;
  }

  protected async requestBytes(
    method: "GET" | "POST",
    path: string,
    body?: unknown,
    opts?: RequestOptions,
  ): Promise<Uint8Array> {
    const hasBody = body !== undefined;
    return this.executeFetch(
      path,
      {
        method,
        headers: this.buildHeaders(opts?.headers, hasBody),
        body: hasBody ? JSON.stringify(body) : undefined,
      },
      opts?.signal,
      async (response) => new Uint8Array(await response.arrayBuffer()),
    );
  }

  async health(options?: { signal?: AbortSignal }): Promise<HealthResponse> {
    return this.requestJson<HealthResponse>("GET", "/health", undefined, {
      signal: options?.signal,
    });
  }

  async pdf(url: string, options?: { signal?: AbortSignal }): Promise<Uint8Array> {
    const { status, contentType, bytes } = await this.executeFetch(
      "/pdf",
      {
        method: "POST",
        headers: this.buildHeaders(undefined, true),
        body: JSON.stringify({ url, format: "pdf" }),
      },
      options?.signal,
      async (response) => ({
        status: response.status,
        contentType: (response.headers.get("content-type") ?? "").toLowerCase(),
        bytes: new Uint8Array(await response.arrayBuffer()),
      }),
    );

    const hasPdfMagic =
      bytes.length >= 5 &&
      bytes[0] === 0x25 &&
      bytes[1] === 0x50 &&
      bytes[2] === 0x44 &&
      bytes[3] === 0x46 &&
      bytes[4] === 0x2d;

    if (bytes.length === 0 || (!contentType.includes("application/pdf") && !hasPdfMagic)) {
      const preview = new TextDecoder("utf-8").decode(bytes.slice(0, 1000));
      throw classifyAPIError(status >= 400 ? status : 500, preview || "Expected PDF response");
    }

    return bytes;
  }

  async screenshot(url: string, options?: { signal?: AbortSignal }): Promise<Uint8Array> {
    return this.pdf(url, options);
  }

  private resolveSearxngUrl(searxngUrl?: string): {
    target?: string;
    headers?: Record<string, string>;
  } {
    const target = searxngUrl ? searxngUrl.replace(/\/+$/, "") : this.searxngUrl;
    if (!target) {
      return {};
    }
    return { target, headers: { "X-Searxng-URL": target } };
  }

  async search(query: string, options?: SearchOptions): Promise<SearchResponse> {
    const payload: Record<string, unknown> = {
      query,
      limit: options?.limit ?? 5,
      scrape: options?.scrape ?? true,
      bypass_cache: options?.bypassCache ?? false,
      max_words: options?.maxWords ?? 0,
      max_tokens: options?.maxTokens ?? 0,
      summarize: options?.summarize ?? false,
    };
    if (options?.extractSchema) {
      payload.extract_schema = options.extractSchema;
    }

    const { target, headers } = this.resolveSearxngUrl(options?.searxngUrl);
    if (target) {
      payload.searxng_url = target;
    }

    return this.requestJson<SearchResponse>("POST", "/search", payload, {
      headers,
      signal: options?.signal,
    });
  }

  async scrape(url: string, options?: ScrapeOptions): Promise<ScrapeResult> {
    const payload: Record<string, unknown> = {
      url,
      format: options?.format ?? "markdown",
      bypass_cache: options?.bypassCache ?? false,
      max_words: options?.maxWords ?? 0,
      max_tokens: options?.maxTokens ?? 0,
      chunk: options?.chunk ?? false,
      stealth_level: options?.stealthLevel ?? "auto",
    };
    if (options?.extractSchema) {
      payload.extract_schema = options.extractSchema;
    }

    return this.requestJson<ScrapeResult>("POST", "/scrape", payload, {
      signal: options?.signal,
    });
  }

  async scrapeChunked(url: string, options?: ScrapeOptions): Promise<ScrapeResult> {
    const payload: Record<string, unknown> = {
      url,
      format: options?.format ?? "markdown",
      bypass_cache: options?.bypassCache ?? false,
      max_words: options?.maxWords ?? 0,
      max_tokens: options?.maxTokens ?? 0,
      chunk: true,
      stealth_level: options?.stealthLevel ?? "auto",
    };
    if (options?.extractSchema) {
      payload.extract_schema = options.extractSchema;
    }

    return this.requestJson<ScrapeResult>("POST", "/scrape/chunked", payload, {
      signal: options?.signal,
    });
  }

  async scrapeBatch(urls: string[], options?: ScrapeOptions): Promise<ScrapeResult[]> {
    const payload: Record<string, unknown> = {
      urls,
      format: options?.format ?? "markdown",
      bypass_cache: options?.bypassCache ?? false,
      max_words: options?.maxWords ?? 0,
      stealth_level: options?.stealthLevel ?? "auto",
    };

    const data = await this.requestJson<ScrapeResult[] | { results?: ScrapeResult[] }>(
      "POST",
      "/scrape/batch",
      payload,
      { signal: options?.signal },
    );

    if (Array.isArray(data)) {
      return data;
    }
    return data?.results ?? [];
  }

  async pipeline(query: string, options?: PipelineOptions): Promise<PipelineResponse> {
    const payload: Record<string, unknown> = {
      query,
      max_sources: options?.maxSources ?? 5,
      bypass_cache: options?.bypassCache ?? false,
    };
    if (options?.maxChunks !== undefined) {
      payload.max_chunks = options.maxChunks;
    }

    const { target, headers } = this.resolveSearxngUrl(options?.searxngUrl);
    if (target) {
      payload.searxng_url = target;
    }

    return this.requestJson<PipelineResponse>("POST", "/pipeline", payload, {
      headers,
      signal: options?.signal,
    });
  }

  async map(url: string, options?: MapOptions): Promise<MapResult> {
    return this.requestJson<MapResult>(
      "POST",
      "/map",
      { url, limit: options?.limit ?? 50 },
      { signal: options?.signal },
    );
  }

  async crawl(url: string, options?: CrawlOptions): Promise<CrawlResult> {
    const payload: Record<string, unknown> = {
      url,
      limit: options?.limit ?? 10,
      depth: options?.depth ?? 1,
    };
    if (options?.format) {
      payload.format = options.format;
    }

    return this.requestJson<CrawlResult>("POST", "/crawl", payload, {
      signal: options?.signal,
    });
  }

  async extract(
    url: string,
    options?: ExtractOptions,
  ): Promise<Record<string, unknown>> {
    const payload: Record<string, unknown> = {
      url,
      bypass_cache: options?.bypassCache ?? false,
      selectors: options?.selectors ?? {},
    };
    if (options?.schema) {
      payload.schema = options.schema;
    }

    return this.requestJson<Record<string, unknown>>("POST", "/extract", payload, {
      signal: options?.signal,
    });
  }

  async *searchStream(
    query: string,
    options?: { searxngUrl?: string; signal?: AbortSignal },
  ): AsyncGenerator<SearchStreamEvent> {
    const params = new URLSearchParams({ query });
    const { target, headers } = this.resolveSearxngUrl(options?.searxngUrl);
    if (target) {
      params.set("searxng_url", target);
    }

    const response = await this.executeFetch(
      `/search/stream?${params.toString()}`,
      {
        method: "GET",
        headers: this.buildHeaders({ Accept: "text/event-stream", ...headers }),
      },
      options?.signal,
    );

    for await (const evt of parseSseStream(response.body, {
      timeoutMs: this.timeoutMs,
      signal: options?.signal,
    })) {
      yield {
        event: evt.event,
        data: (evt.data && typeof evt.data === "object"
          ? evt.data
          : { value: evt.data }) as Record<string, unknown>,
      };
    }
  }

  async *crawlStream(
    url: string,
    options?: CrawlOptions,
  ): AsyncGenerator<CrawlStreamEvent> {
    const payload: Record<string, unknown> = {
      url,
      limit: options?.limit ?? 10,
      depth: options?.depth ?? 1,
      stream: true,
    };
    if (options?.format) {
      payload.format = options.format;
    }

    const response = await this.executeFetch(
      "/crawl",
      {
        method: "POST",
        headers: this.buildHeaders({ Accept: "text/event-stream" }, true),
        body: JSON.stringify(payload),
      },
      options?.signal,
    );

    for await (const evt of parseSseStream(response.body, {
      timeoutMs: this.timeoutMs,
      signal: options?.signal,
    })) {
      yield {
        event: evt.event,
        data: (evt.data && typeof evt.data === "object"
          ? evt.data
          : { value: evt.data }) as ScrapeResult | Record<string, unknown>,
      };
    }
  }
}
