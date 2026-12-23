// Enable only behind an ingress that overwrites X-Forwarded-For with one
// verified client IP. The API separately checks its own immediate peer.
export function clientAddressHeaders(incoming: Pick<Headers, "get">): Record<string, string> {
  if (process.env.GARAGE_FORWARD_CLIENT_IP !== "true") return {};
  const address = incoming.get("x-forwarded-for")?.trim();
  if (!address || !/^[a-fA-F0-9.:]{2,45}$/.test(address)) return {};
  return { "X-Forwarded-For": address };
}
