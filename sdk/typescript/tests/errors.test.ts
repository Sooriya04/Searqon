import { describe, it } from "node:test";
import assert from "node:assert/strict";
import {
  classifyAPIError,
  SearqonAPIError,
  SearqonBlockedError,
  SearqonRateLimitError,
} from "../dist/esm/index.js";

describe("Searqon error classification", () => {
  it("maps HTTP 429 to SearqonRateLimitError with retryable=true", () => {
    const err = classifyAPIError(429, JSON.stringify({ error: "Too many requests" }));
    assert.ok(err instanceof SearqonRateLimitError);
    assert.ok(err instanceof SearqonAPIError);
    assert.equal(err.statusCode, 429);
    assert.equal(err.retryable, true);
  });

  it("maps anti-bot errors to SearqonBlockedError", () => {
    const err = classifyAPIError(
      403,
      JSON.stringify({ error: { error_type: "anti_bot_blocked", message: "Cloudflare challenge" } })
    );
    assert.ok(err instanceof SearqonBlockedError);
    assert.equal(err.errorType, "anti_bot_blocked");
    assert.match(err.message, /Cloudflare challenge/);
  });

  it("truncates huge HTML error bodies cleanly", () => {
    const huge = "<html>" + "x".repeat(2000) + "</html>";
    const err = classifyAPIError(502, huge);
    assert.ok(err instanceof SearqonAPIError);
    assert.equal(err.statusCode, 502);
    assert.ok(err.message.length < 1100);
    assert.ok(err.message.endsWith("[truncated]"));
  });
});
