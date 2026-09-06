"use client";

import { useActionState, useState } from "react";
import type { DistanceUnit, VinDecodeResult } from "@garage/core";

import { Field, FormError, SubmitButton } from "@/components/form";
import { createVehicle, decodeVin } from "@/lib/actions/vehicles";
import type { FormState } from "@/lib/client";

type DecodeState = FormState & { result?: unknown };

export function NewVehicleForm({ unit, currency }: { unit: DistanceUnit; currency: string }) {
  const [state, action] = useActionState<FormState, FormData>(createVehicle, {});
  const [decodeState, decodeAction] = useActionState<DecodeState, FormData>(decodeVin, {});

  // The decode result seeds the fields but never locks them: vPIC cannot know a
  // chassis code or an engine swap, so everything stays editable.
  const decoded = decodeState.result as VinDecodeResult | undefined;
  const [vin, setVin] = useState("");

  return (
    <div className="split">
      <form action={action} className="card">
        <FormError message={state.error} />
        <input type="hidden" name="unit" value={unit} />

        <Field
          label="Name this vehicle"
          name="nickname"
          required
          autoFocus
          placeholder="E90 330i"
          hint="What you actually call it."
          error={state.fields?.nickname}
        />

        <div className="field-row">
          <Field
            label="VIN (optional)"
            name="vin"
            value={vin}
            onChange={(event) => setVin(event.target.value)}
            placeholder="WBAVB33587PS12345"
            error={state.fields?.vin}
          />
          <Field label="Plate" name="plate" error={state.fields?.plate} />
        </div>

        <fieldset>
          <legend>Identity</legend>
          <div className="field-row">
            <Field
              label="Year"
              name="model_year"
              type="number"
              min={1885}
              max={2100}
              defaultValue={decoded?.model_year ?? ""}
              key={`year-${decoded?.model_year ?? ""}`}
              error={state.fields?.model_year}
            />
            <Field
              label="Make"
              name="make"
              defaultValue={decoded?.make ?? ""}
              key={`make-${decoded?.make ?? ""}`}
            />
            <Field
              label="Model"
              name="model"
              defaultValue={decoded?.model ?? ""}
              key={`model-${decoded?.model ?? ""}`}
            />
          </div>
          <div className="field-row">
            <Field label="Trim" name="trim" defaultValue={decoded?.trim ?? ""} key={`trim-${decoded?.trim ?? ""}`} />
            <Field
              label="Engine"
              name="engine"
              defaultValue={decoded?.engine ?? ""}
              key={`engine-${decoded?.engine ?? ""}`}
            />
            <Field label="Tyre size" name="tire_size" placeholder="225/45R17" />
          </div>
          <Field
            label="Platform key"
            name="platform_key"
            defaultValue={decoded?.platform_key ?? ""}
            key={`platform-${decoded?.platform_key ?? ""}`}
            hint="What a community schedule will attach to later — a chassis code like bmw-e90 is ideal. Left blank, one is derived from the make and model."
          />
        </fieldset>

        <fieldset>
          <legend>Use</legend>
          <div className="field-row">
            <Field label={`Current odometer (${unit})`} name="odometer">
              <input id="odometer" name="odometer" inputMode="decimal" placeholder="100000" />
            </Field>
            <Field label="Duty cycle" name="duty_cycle">
              <select id="duty_cycle" name="duty_cycle" defaultValue="normal">
                <option value="normal">Normal</option>
                <option value="severe">Severe</option>
              </select>
            </Field>
          </div>
          <p className="hint" style={{ marginTop: -8 }}>
            Severe duty — short trips, towing, track days, dusty roads — meaningfully shortens oil,
            transmission and brake-fluid intervals.
          </p>
        </fieldset>

        <fieldset>
          <legend>Purchase</legend>
          <div className="field-row">
            <Field label="Purchase date" name="purchase_date" type="date" />
            <Field label={`Purchase price (${currency})`} name="purchase_price" inputMode="decimal" />
          </div>
        </fieldset>

        <Field label="Notes" name="notes">
          <textarea id="notes" name="notes" rows={3} />
        </Field>

        <div className="actions">
          <SubmitButton pendingLabel="Adding…">Add vehicle</SubmitButton>
        </div>
      </form>

      <div className="card">
        <div className="card-head">
          <h3 className="grow">Decode a VIN</h3>
        </div>
        <p className="small muted">
          Looks the VIN up with NHTSA&rsquo;s free vPIC service and fills in what it knows. Every
          field stays editable afterwards.
        </p>
        <form action={decodeAction}>
          <input type="hidden" name="vin" value={vin} />
          <div className="actions">
            <SubmitButton className="btn" pendingLabel="Looking up…">
              Decode
            </SubmitButton>
          </div>
        </form>

        {decodeState.error && (
          <div className="notice notice-warn small" style={{ marginTop: 14 }}>
            {decodeState.error}
          </div>
        )}
        {decodeState.fields?.vin && (
          <div className="notice notice-error small" style={{ marginTop: 14 }}>
            {decodeState.fields.vin}
          </div>
        )}
        {decoded && (
          <div className="notice notice-good small" style={{ marginTop: 14 }}>
            Found <strong>{[decoded.model_year, decoded.make, decoded.model].filter(Boolean).join(" ")}</strong>
            {decoded.engine ? ` · ${decoded.engine}` : ""}. Fields on the left have been filled in.
          </div>
        )}
      </div>
    </div>
  );
}
