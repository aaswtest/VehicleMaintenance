import assert from "node:assert/strict";
import test from "node:test";
import { safeNext } from "./redirect.ts";

test("sign-in preserves garage and settings destinations", () => {
  for (const path of ["/garage", "/garage/new", "/garage/abc-123/records/new?name=oil%20filter#parts", "/settings?tab=billing"]) {
    assert.equal(safeNext(path), path);
  }
});

test("ambiguous and external sign-in destinations fall back to the garage", () => {
  for (const path of [
    null, "", "https://example.org", "//example.org", "/\\example.org",
    "/\t/example.org", "/%5cexample.org", "/%2fexample.org",
    "/garage/../login", "/garage/%252fexample.org", "/settings?x=%0d%0a",
    "/login", "/garage-other", "/api", "/garage//new",
  ]) {
    assert.equal(safeNext(path), "/garage");
  }
});
