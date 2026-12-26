import {
  SearqonAPIError,
  SearqonConnectionError,
  SearqonTimeoutError,
  classifyAPIError,
} from "./errors.js";
import type {
  FetchLike,
  HealthResponse,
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

  protected async executeFetch(
    path: string,
    init: RequestInit,
    externalSignal?: AbortSignal,
  ): Promise<Response> {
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

    try {
      const response = await this.fetchImpl(url, {
        ...init,
        signal: controller.signal,
      });

      if (!response.ok) {
        const rawBody = await response.text().catch(() => "");
        throw classifyAPIError(response.status, rawBody);
      }

      return response;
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
    const response = await this.executeFetch(
      path,
      {
        method,
        headers: this.buildHeaders(opts?.headers, hasBody),
        body: hasBody ? JSON.stringify(body) : undefined,
      },
      opts?.signal,
    );

    const rawText = await response.text();
    let parsed: unknown;
    try {
      parsed = rawText ? JSON.parse(rawText) : {};
    } catch (err) {
      throw new SearqonAPIError(
        `Invalid JSON response from ${path}: ${err instanceof Error ? err.message : String(err)}`,
        { statusCode: response.status },
      );
    }

    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      const record = parsed as Record<string, unknown>;
      if (record.success === false) {
        throw classifyAPIError(response.status || 500, rawText);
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
    const response = await this.executeFetch(
      path,
      {
        method,
        headers: this.buildHeaders(opts?.headers, hasBody),
        body: hasBody ? JSON.stringify(body) : undefined,
      },
      opts?.signal,
    );

    const buffer = await response.arrayBuffer();
    return new Uint8Array(buffer);
  }

  async health(options?: { signal?: AbortSignal }): Promise<HealthResponse> {
    return this.requestJson<HealthResponse>("GET", "/health", undefined, {
      signal: options?.signal,
    });
  }

  async pdf(url: string, options?: { signal?: AbortSignal }): Promise<Uint8Array> {
    return this.requestBytes(
      "POST",
      "/pdf",
      { url, format: "pdf" },
      { signal: options?.signal },
    );
  }

  async screenshot(url: string, options?: { signal?: AbortSignal }): Promise<Uint8Array> {
    return this.pdf(url, options);
  }
}
