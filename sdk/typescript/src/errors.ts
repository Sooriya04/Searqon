export class SearqonError extends Error {
  constructor(message: string) {
    super(message);
    this.name = new.target.name;
  }
}

export class SearqonConnectionError extends SearqonError {}

export class SearqonTimeoutError extends SearqonConnectionError {}

export interface SearqonAPIErrorOptions {
  statusCode: number;
  errorType?: string;
  retryable?: boolean;
  details?: unknown;
}

export class SearqonAPIError extends SearqonError {
  readonly statusCode: number;
  readonly errorType?: string;
  readonly retryable: boolean;
  readonly details?: unknown;

  constructor(message: string, opts: SearqonAPIErrorOptions) {
    const prefix = opts.errorType ? `[${opts.statusCode} ${opts.errorType}]` : `[${opts.statusCode}]`;
    super(`${prefix} ${message}`);
    this.statusCode = opts.statusCode;
    this.errorType = opts.errorType;
    this.retryable = Boolean(opts.retryable);
    this.details = opts.details;
  }
}

export class SearqonRateLimitError extends SearqonAPIError {}

export class SearqonBlockedError extends SearqonAPIError {}

function truncateText(text: string, maxLen = 1000): string {
  if (text.length <= maxLen) return text;
  return `${text.slice(0, maxLen)}... [truncated]`;
}

export function classifyAPIError(statusCode: number, rawBody: string): SearqonAPIError {
  let message = truncateText(rawBody || `HTTP ${statusCode}`);
  let errorType: string | undefined;
  let retryable = false;
  let details: unknown = rawBody;

  try {
    const parsed = JSON.parse(rawBody) as Record<string, unknown>;
    details = parsed;

    const errField = parsed.error;
    if (errField && typeof errField === "object" && !Array.isArray(errField)) {
      const errObj = errField as Record<string, unknown>;
      if (typeof errObj.message === "string" && errObj.message) {
        message = errObj.message;
      }
      if (typeof errObj.error_type === "string") errorType = errObj.error_type;
      else if (typeof errObj.code === "string") errorType = errObj.code;
      if (typeof errObj.retryable === "boolean") retryable = errObj.retryable;
    } else if (typeof errField === "string" && errField) {
      message = errField;
    } else if (typeof parsed.message === "string" && parsed.message) {
      message = parsed.message;
    }

    if (typeof parsed.error_type === "string") errorType = parsed.error_type;
    if (typeof parsed.retryable === "boolean") retryable = parsed.retryable;
  } catch {
    // Keep truncated rawBody message
  }

  const opts: SearqonAPIErrorOptions = { statusCode, errorType, retryable, details };
  const lowerMsg = message.toLowerCase();
  const lowerType = (errorType ?? "").toLowerCase();

  if (statusCode === 429 || lowerType === "rate_limited") {
    return new SearqonRateLimitError(message, { ...opts, retryable: true });
  }
  if (
    statusCode === 401 ||
    statusCode === 403 ||
    lowerType.includes("blocked") ||
    lowerType.includes("bot_detected") ||
    lowerType.includes("captcha") ||
    lowerMsg.includes("anti-bot") ||
    lowerMsg.includes("cloudflare") ||
    lowerMsg.includes("captcha")
  ) {
    return new SearqonBlockedError(message, opts);
  }
  return new SearqonAPIError(message, opts);
}
