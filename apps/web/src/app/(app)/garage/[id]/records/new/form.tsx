"use client";

import { useActionState, useState } from "react";
import type { DistanceUnit } from "@garage/core";
import { fromMetersRounded, lineTotalCents, formatMoney, todayISO } from "@garage/core";

import { Field, FormError, SubmitButton } from "@/components/form";
import { createServiceRecord } from "@/lib/actions/records";
import type { FormState } from "@/lib/client";

interface PartRow {
  key: number;
  description: string;
  partNumber: string;
  quantity: string;
  cost: string;
}

function emptyRow(key: number): PartRow {
  return { key, description: "", partNumber: "", quantity: "1", cost: "" };
}

export function NewServiceRecordForm({
  vehicleId,
  items,
  unit,
  currency,
  currentOdometer,
}: {
  vehicleId: string;
  items: Array<{ id: string; label: string }>;
  unit: DistanceUnit;
  currency: string;
  currentOdometer: number;
}) {
  const [state, action] = useActionState<FormState, FormData>(createServiceRecord, {});
  const [rows, setRows] = useState<PartRow[]>([emptyRow(0)]);
  const [labor, setLabor] = useState("");

  // Computed with the same rounding rule as the server so the figure shown while
  // typing matches the one that gets stored (§05).
  const partsTotal = rows.reduce((total, row) => {
    const quantity = Number(row.quantity || "1");
    const cents = Math.round(Number(row.cost || "0") * 100);
    if (!Number.isFinite(quantity) || !Number.isFinite(cents) || quantity <= 0) return total;
    return total + lineTotalCents(cents, Math.round(quantity * 1000));
  }, 0);
  const laborCents = Math.round(Number(labor || "0") * 100) || 0;
  const runningTotal = partsTotal + laborCents;

  const updateRow = (key: number, patch: Partial<PartRow>) => {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...patch } : row)));
  };

  return (
    <form action={action} className="card" style={{ maxWidth: 780 }}>
      <FormError message={state.error} />
      <input type="hidden" name="vehicle_id" value={vehicleId} />
      <input type="hidden" name="unit" value={unit} />

      <div className="field-row">
        <Field
          label="Date performed"
          name="performed_on"
          type="date"
          required
          defaultValue={todayISO()}
          error={state.fields?.performed_on}
        />
        <Field label={`Odometer (${unit})`} name="odometer" error={state.fields?.odometer_meters}>
          <input
            id="odometer"
            name="odometer"
            inputMode="decimal"
            defaultValue={currentOdometer > 0 ? fromMetersRounded(currentOdometer, unit) : ""}
          />
        </Field>
      </div>

      <div className="field-row">
        <Field
          label="Performed by"
          name="performed_by"
          placeholder="Self, or the shop's name"
          error={state.fields?.performed_by}
        />
        <Field label={`Labour (${currency})`} name="labor_cost">
          <input
            id="labor_cost"
            name="labor_cost"
            inputMode="decimal"
            value={labor}
            onChange={(event) => setLabor(event.target.value)}
            placeholder="0.00"
          />
        </Field>
      </div>

      <fieldset>
        <legend>What did this cover?</legend>
        {items.length === 0 ? (
          <p className="small muted" style={{ margin: 0 }}>
            No maintenance items tracked yet. You can still log the work — tick nothing, and add
            items later.
          </p>
        ) : (
          items.map((item) => (
            <div className="check" key={item.id}>
              <input type="checkbox" id={`item-${item.id}`} name="maint_item_ids" value={item.id} />
              <label htmlFor={`item-${item.id}`}>{item.label}</label>
            </div>
          ))
        )}
        {state.fields?.maint_item_ids && <span className="error">{state.fields.maint_item_ids}</span>}
      </fieldset>

      <fieldset>
        <legend>Parts</legend>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th style={{ minWidth: 180 }}>Description</th>
                <th>Part number</th>
                <th style={{ width: 90 }}>Qty</th>
                <th style={{ width: 110 }}>Unit cost</th>
                <th style={{ width: 100 }}>Line</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const quantity = Number(row.quantity || "1");
                const cents = Math.round(Number(row.cost || "0") * 100);
                const lineTotal =
                  Number.isFinite(quantity) && Number.isFinite(cents) && quantity > 0
                    ? lineTotalCents(cents, Math.round(quantity * 1000))
                    : 0;
                return (
                  <tr key={row.key}>
                    <td>
                      <input
                        name={`part_description_${row.key}`}
                        value={row.description}
                        onChange={(event) => updateRow(row.key, { description: event.target.value })}
                        placeholder="Castrol Edge 5W-30"
                      />
                    </td>
                    <td>
                      <input
                        name={`part_number_${row.key}`}
                        value={row.partNumber}
                        onChange={(event) => updateRow(row.key, { partNumber: event.target.value })}
                      />
                    </td>
                    <td>
                      <input
                        name={`part_quantity_${row.key}`}
                        inputMode="decimal"
                        value={row.quantity}
                        onChange={(event) => updateRow(row.key, { quantity: event.target.value })}
                      />
                    </td>
                    <td>
                      <input
                        name={`part_cost_${row.key}`}
                        inputMode="decimal"
                        value={row.cost}
                        onChange={(event) => updateRow(row.key, { cost: event.target.value })}
                        placeholder="0.00"
                      />
                    </td>
                    <td className="num small">{formatMoney(lineTotal, currency)}</td>
                    <td>
                      {rows.length > 1 && (
                        <button
                          type="button"
                          className="btn btn-quiet btn-sm"
                          onClick={() => setRows((current) => current.filter((r) => r.key !== row.key))}
                        >
                          Remove
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        <div className="actions" style={{ marginTop: 12 }}>
          <button
            type="button"
            className="btn btn-sm"
            onClick={() => setRows((current) => [...current, emptyRow(Date.now())])}
          >
            Add a part
          </button>
          <span className="muted small">Rows left blank are ignored.</span>
        </div>
      </fieldset>

      <Field label="Notes" name="notes">
        <textarea id="notes" name="notes" rows={3} />
      </Field>

      <div className="check">
        <input type="checkbox" id="save_as_draft" name="save_as_draft" />
        <label htmlFor="save_as_draft">
          Save as a draft — do not reset the maintenance items or record the mileage yet
        </label>
      </div>

      <hr className="soft" />
      <div className="row">
        <strong className="grow">Total</strong>
        <span className="num" style={{ fontSize: "1.1rem" }}>
          {formatMoney(runningTotal, currency)}
        </span>
      </div>

      <div className="actions">
        <SubmitButton pendingLabel="Saving…">Save record</SubmitButton>
      </div>
    </form>
  );
}
