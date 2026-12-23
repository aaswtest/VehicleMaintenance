import assert from "node:assert/strict";
import test from "node:test";
import { clientAddressHeaders } from "./proxy.ts";

test("only forward a single client address with explicit opt-in", (t) => {
  const original = process.env.GARAGE_FORWARD_CLIENT_IP;
  t.after(() => {
    if (original === undefined) delete process.env.GARAGE_FORWARD_CLIENT_IP;
    else process.env.GARAGE_FORWARD_CLIENT_IP = original;
  });
  const address = (ip: string) => clientAddressHeaders(new Headers({ "X-Forwarded-For": ip }));
  delete process.env.GARAGE_FORWARD_CLIENT_IP;
  assert.deepEqual(address("192.0.2.1"), {});
  process.env.GARAGE_FORWARD_CLIENT_IP = "true";
  assert.deepEqual(address("192.0.2.1, 192.0.2.2"), {});
  assert.deepEqual(address("2001:db8::1"), { "X-Forwarded-For": "2001:db8::1" });
});
