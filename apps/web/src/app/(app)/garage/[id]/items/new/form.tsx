"use client";

import { useActionState, useMemo, useState } from "react";
import type { DistanceUnit, DutyCycle, ServiceDef } from "@garage/core";
import { fromMetersRounded } from "@garage/core";

import { Field, FormError, SubmitButton } from "@/components/form";
import { createMaintenanceItem } from "@/lib/actions/records";
import type { FormState } from "@/lib/client";

export function NewMaintItemForm({
  vehicleId,
  serviceDefs,
  unit,
  dutyCycle,
}: {
  vehicleId: string;
  serviceDefs: ServiceDef[];
  unit: DistanceUnit;
  dutyCycle: DutyCycle;
}) {
  const [state, action] = useActionState<FormState, FormData>(createMaintenanceItem, {});
  const [selectedId, setSelectedId] = useState(serviceDefs[0]?.id ?? "");

  const selected = useMemo(
    () => serviceDefs.find((def) => def.id === selectedId),
    [serviceDefs, selectedId],
  );

  // Catalogue hints prefill the intervals. They are only a starting point — the
  // authoritative interval is whatever the owner saves here (§06).
  const hintMonths = selected?.hint_interval_months ?? "";
  const hintDistance = selected?.hint_interval_meters
    ? fromMetersRounded(selected.hint_interval_meters, unit)
    : "";

  const grouped = useMemo(() => {
    const byCategory = new Map<string, ServiceDef[]>();
    for (const def of serviceDefs) {
      const list = byCategory.get(def.category) ?? [];
      list.push(def);
      byCategory.set(def.category, list);
    }
    return [...byCategory.entries()];
  }, [serviceDefs]);

  return (
    <form action={action} className="card" style={{ maxWidth: 640 }}>
      <FormError message={state.error} />
      <input type="hidden" name="vehicle_id" value={vehicleId} />
      <input type="hidden" name="unit" value={unit} />

      <Field label="Service" name="service_def_id" error={state.fields?.service_def_id}>
        <select
          id="service_def_id"
          name="service_def_id"
          value={selectedId}
          onChange={(event) => setSelectedId(event.target.value)}
          required
        >
          {grouped.map(([category, defs]) => (
            <optgroup key={category} label={category}>
              {defs.map((def) => (
                <option key={def.id} value={def.id}>
                  {def.name}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>

      <Field
        label="Custom name (optional)"
        name="name"
        placeholder="Front differential fluid"
        hint="Only needed if you track the same service twice — front and rear, say."
        error={state.fields?.name}
      />

      <fieldset>
        <legend>Interval</legend>
        <div className="field-row">
          <Field
            label="Every (months)"
            name="interval_months"
            type="number"
            min={1}
            defaultValue={hintMonths}
            key={`months-${selectedId}`}
            error={state.fields?.interval_months}
          />
          <Field label={`Every (${unit})`} name="interval_distance" error={state.fields?.interval_meters}>
            <input
              id="interval_distance"
              name="interval_distance"
              inputMode="decimal"
              defaultValue={hintDistance}
              key={`distance-${selectedId}`}
            />
          </Field>
        </div>
        {state.fields?.interval && <span className="error">{state.fields.interval}</span>}
        <p className="hint">
          Set at least one. The intervals are prefilled from a general guide — check them against
          your own manual and adjust.
        </p>
      </fieldset>

      {selected?.severe_duty_sensitive && (
        <div className={dutyCycle === "severe" ? "notice notice-warn" : "notice"}>
          This service is sensitive to duty cycle, and this vehicle is set to{" "}
          <strong>{dutyCycle}</strong>. Severe use — short trips, towing, track days — typically
          shortens the interval considerably.
        </div>
      )}

      <div className="check">
        <input type="checkbox" id="severe_only" name="severe_only" />
        <label htmlFor="severe_only">Only applies under severe duty</label>
      </div>

      <Field label="Notes" name="notes">
        <textarea
          id="notes"
          name="notes"
          rows={2}
          placeholder="Torque 25 Nm · 6.5 L 5W-30 · filter HU 719/7 x"
        />
      </Field>

      <div className="actions">
        <SubmitButton pendingLabel="Adding…">Track this service</SubmitButton>
      </div>
    </form>
  );
}
