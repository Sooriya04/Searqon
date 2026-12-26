import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { SDK_NAME, SDK_VERSION } from "../src/index.ts";

describe("searqon sdk scaffold", () => {
  it("exports package metadata", () => {
    assert.equal(SDK_NAME, "searqon");
    assert.equal(SDK_VERSION, "0.1.0");
  });
});
