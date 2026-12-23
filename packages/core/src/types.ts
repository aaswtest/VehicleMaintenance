/** Domain types mirroring the API's JSON shapes. */

export type DutyCycle = "normal" | "severe";
export type VehicleStatus = "active" | "sold" | "archived";
export type RecordState = "draft" | "confirmed";
export type Tier = "free" | "lifetime";
export type MaintItemSource = "custom" | "pack" | "pack_override";

export interface Account {
  id: string;
  email: string;
  display_name: string;
  distance_unit: "km" | "mi";
  currency: string;
  locale: string;
  tier: Tier;
  has_password: boolean;
  has_apple: boolean;
  created_at: string;
}

export interface Session {
  account: Account;
  access_token: string;
  access_token_expires_at: string;
  refresh_token: string;
  refresh_token_expires_at: string;
}

export interface Vehicle {
  id: string;
  nickname: string;
  vin: string | null;
  platform_key: string;
  make: string;
  model: string;
  model_year: number | null;
  trim: string;
  engine: string;
  body_style: string;
  plate: string;
  tire_size: string;
  purchase_date: string | null;
  purchase_price_cents: number | null;
  currency: string;
  /** Derived by the server from odometer readings. */
  odometer_meters: number;
  duty_cycle: DutyCycle;
  status: VehicleStatus;
  notes: string;
  photo_attachment_id: string | null;
  created_at: string;
  updated_at: string;
}

export interface OdometerReading {
  id: string;
  vehicle_id: string;
  recorded_on: string;
  odometer_meters: number;
  source: "manual" | "service_record" | "import";
  service_record_id: string | null;
  note: string;
  created_at: string;
  updated_at: string;
}

export interface ServiceDef {
  id: string;
  key: string;
  name: string;
  category: string;
  hint_interval_months: number | null;
  hint_interval_meters: number | null;
  severe_duty_sensitive: boolean;
}

export interface MaintItem {
  id: string;
  vehicle_id: string;
  service_def_id: string;
  name: string;
  interval_months: number | null;
  interval_meters: number | null;
  severe_only: boolean;
  source: MaintItemSource;
  /** Derived from the newest confirmed service record. */
  last_done_on: string | null;
  last_done_meters: number | null;
  notes: string;
  created_at: string;
  updated_at: string;
}

export interface PartLine {
  id: string;
  description: string;
  part_number: string;
  quantity_milli: number;
  unit_cost_cents: number;
  total_cost_cents: number;
  currency: string;
  position: number;
}

export interface ServiceRecord {
  id: string;
  vehicle_id: string;
  performed_on: string;
  odometer_meters: number | null;
  performed_by: string;
  vendor: string;
  labor_cost_cents: number;
  /** Derived: labour plus every part line. */
  total_cost_cents: number;
  currency: string;
  notes: string;
  state: RecordState;
  confirmed_at: string | null;
  maint_item_ids: string[];
  part_lines: PartLine[];
  created_at: string;
  updated_at: string;
}

export interface Entitlement {
  tier: Tier;
  source: string;
  unlocked_at: string | null;
  vehicle_limit: number | null;
  vehicles_used: number;
  stripe_configured: boolean;
  development_stub: boolean;
}

export interface VinDecodeResult {
  vin: string;
  make: string;
  model: string;
  model_year: number | null;
  trim: string;
  engine: string;
  body_style: string;
  platform_key: string;
}

/** The single error envelope every endpoint returns. */
export interface ApiErrorBody {
  code: string;
  message: string;
  fields?: Record<string, string>;
}
