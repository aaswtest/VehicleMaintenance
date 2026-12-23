import type {
  Account,
  ApiErrorBody,
  Entitlement,
  MaintItem,
  OdometerReading,
  ServiceDef,
  ServiceRecord,
  Session,
  Vehicle,
  VinDecodeResult,
} from "@garage/core";

/**
 * Typed client for the Garage Logbook API.
 *
 * Phase 1 calls this only from the Next.js server, never the browser: the web
 * app holds the session in its own first-party cookie and forwards a bearer
 * token, which keeps the browser same-origin and takes CORS and cross-site
 * cookie rules out of the picture (§11).
 */

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: Record<string, string>;

  constructor(status: number, body: ApiErrorBody) {
    super(body.message);
    this.name = "ApiError";
    this.status = status;
    this.code = body.code;
    this.fields = body.fields ?? {};
  }

  /** True when the caller should send the user back to sign in. */
  get isUnauthenticated(): boolean {
    return this.status === 401;
  }

  /** True when the free tier blocked the action and an unlock would fix it. */
  get isPaymentRequired(): boolean {
    return this.status === 402;
  }
}

export interface ClientOptions {
  baseUrl: string;
  accessToken?: string;
  /** Overridable so callers can inject a fetch with caching or tracing. */
  fetch?: typeof globalThis.fetch;
}

export class GarageClient {
  private readonly baseUrl: string;
  private readonly accessToken?: string;
  private readonly fetchImpl: typeof globalThis.fetch;

  constructor(options: ClientOptions) {
    this.baseUrl = options.baseUrl.replace(/\/$/, "");
    this.accessToken = options.accessToken;
    this.fetchImpl = options.fetch ?? globalThis.fetch;
  }

  /** Returns a client for the same server carrying a different token. */
  withToken(accessToken: string): GarageClient {
    return new GarageClient({ baseUrl: this.baseUrl, accessToken, fetch: this.fetchImpl });
  }

  private async request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (this.accessToken) headers.Authorization = `Bearer ${this.accessToken}`;
    if (body !== undefined) headers["Content-Type"] = "application/json";

    const response = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      // Garage data is per-account and changes on every write; a cached read
      // here would show a stale vehicle list right after adding a car.
      cache: "no-store",
    });

    if (response.status === 204) return undefined as T;

    const text = await response.text();
    const parsed: unknown = text ? JSON.parse(text) : {};

    if (!response.ok) {
      const envelope = parsed as { error?: ApiErrorBody };
      throw new ApiError(
        response.status,
        envelope.error ?? { code: "unknown", message: "Something went wrong." },
      );
    }
    return parsed as T;
  }

  // --- auth ---

  register(
    email: string,
    password: string,
    displayName = "",
    signupCode = "",
  ): Promise<Session> {
    return this.request("POST", "/v1/auth/register", {
      email,
      password,
      display_name: displayName,
      signup_code: signupCode,
    });
  }

  signInWithApple(identityToken: string, signupCode = ""): Promise<Session> {
    return this.request("POST", "/v1/auth/apple", {
      identity_token: identityToken,
      signup_code: signupCode,
    });
  }

  linkApple(identityToken: string, password: string): Promise<void> {
    return this.request("POST", "/v1/me/apple", { identity_token: identityToken, password });
  }

  login(email: string, password: string): Promise<Session> {
    return this.request("POST", "/v1/auth/login", { email, password });
  }

  refresh(refreshToken: string): Promise<Session> {
    return this.request("POST", "/v1/auth/refresh", { refresh_token: refreshToken });
  }

  logout(refreshToken: string): Promise<void> {
    return this.request("POST", "/v1/auth/logout", { refresh_token: refreshToken });
  }

  me(): Promise<Account> {
    return this.request("GET", "/v1/me");
  }

  updateProfile(patch: Partial<Pick<Account, "display_name" | "distance_unit" | "currency" | "locale">>): Promise<Account> {
    return this.request("PATCH", "/v1/me", patch);
  }

  // --- catalogue ---

  async serviceDefs(): Promise<ServiceDef[]> {
    const body = await this.request<{ service_defs: ServiceDef[] }>("GET", "/v1/service-defs");
    return body.service_defs;
  }

  // --- vehicles ---

  async vehicles(): Promise<Vehicle[]> {
    const body = await this.request<{ vehicles: Vehicle[] }>("GET", "/v1/vehicles");
    return body.vehicles;
  }

  vehicle(id: string): Promise<Vehicle> {
    return this.request("GET", `/v1/vehicles/${id}`);
  }

  createVehicle(input: Record<string, unknown>): Promise<Vehicle> {
    return this.request("POST", "/v1/vehicles", input);
  }

  updateVehicle(id: string, patch: Record<string, unknown>): Promise<Vehicle> {
    return this.request("PATCH", `/v1/vehicles/${id}`, patch);
  }

  deleteVehicle(id: string): Promise<void> {
    return this.request("DELETE", `/v1/vehicles/${id}`);
  }

  decodeVin(vin: string): Promise<VinDecodeResult> {
    return this.request("GET", `/v1/vin/${encodeURIComponent(vin)}`);
  }

  // --- odometer ---

  async odometerReadings(vehicleId: string): Promise<OdometerReading[]> {
    const body = await this.request<{ readings: OdometerReading[] }>(
      "GET",
      `/v1/vehicles/${vehicleId}/odometer`,
    );
    return body.readings;
  }

  addOdometerReading(
    vehicleId: string,
    input: { odometer_meters: number; recorded_on?: string; note?: string },
  ): Promise<OdometerReading> {
    return this.request("POST", `/v1/vehicles/${vehicleId}/odometer`, input);
  }

  deleteOdometerReading(readingId: string): Promise<void> {
    return this.request("DELETE", `/v1/odometer-readings/${readingId}`);
  }

  // --- maintenance items ---

  async maintenanceItems(vehicleId: string): Promise<MaintItem[]> {
    const body = await this.request<{ maintenance_items: MaintItem[] }>(
      "GET",
      `/v1/vehicles/${vehicleId}/maintenance-items`,
    );
    return body.maintenance_items;
  }

  createMaintenanceItem(vehicleId: string, input: Record<string, unknown>): Promise<MaintItem> {
    return this.request("POST", `/v1/vehicles/${vehicleId}/maintenance-items`, input);
  }

  updateMaintenanceItem(itemId: string, patch: Record<string, unknown>): Promise<MaintItem> {
    return this.request("PATCH", `/v1/maintenance-items/${itemId}`, patch);
  }

  deleteMaintenanceItem(itemId: string): Promise<void> {
    return this.request("DELETE", `/v1/maintenance-items/${itemId}`);
  }

  // --- service records ---

  async serviceRecords(vehicleId: string): Promise<ServiceRecord[]> {
    const body = await this.request<{ service_records: ServiceRecord[] }>(
      "GET",
      `/v1/vehicles/${vehicleId}/service-records`,
    );
    return body.service_records;
  }

  serviceRecord(recordId: string): Promise<ServiceRecord> {
    return this.request("GET", `/v1/service-records/${recordId}`);
  }

  createServiceRecord(vehicleId: string, input: Record<string, unknown>): Promise<ServiceRecord> {
    return this.request("POST", `/v1/vehicles/${vehicleId}/service-records`, input);
  }

  updateServiceRecord(recordId: string, patch: Record<string, unknown>): Promise<ServiceRecord> {
    return this.request("PATCH", `/v1/service-records/${recordId}`, patch);
  }

  deleteServiceRecord(recordId: string): Promise<void> {
    return this.request("DELETE", `/v1/service-records/${recordId}`);
  }

  confirmServiceRecord(recordId: string): Promise<ServiceRecord> {
    return this.request("POST", `/v1/service-records/${recordId}/confirm`);
  }

  unconfirmServiceRecord(recordId: string): Promise<ServiceRecord> {
    return this.request("POST", `/v1/service-records/${recordId}/unconfirm`);
  }

  // --- billing ---

  entitlement(): Promise<Entitlement> {
    return this.request("GET", "/v1/billing/entitlement");
  }

  startCheckout(): Promise<{ url: string; stub: boolean }> {
    return this.request("POST", "/v1/billing/checkout");
  }
}
