"use client";

import { useActionState } from "react";
import type { DistanceUnit } from "@garage/core";
import { todayISO } from "@garage/core";

import { Field, FormError, SubmitButton } from "@/components/form";
import { addOdometerReading } from "@/lib/actions/vehicles";
import type { FormState } from "@/lib/client";

export function OdometerForm({ vehicleId, unit }: { vehicleId: string; unit: DistanceUnit }) {
  const [state, action] = useActionState<FormState, FormData>(addOdometerReading, {});

  return (
    <form action={action}>
      <FormError message={state.error} />
      <input type="hidden" name="vehicle_id" value={vehicleId} />
      <input type="hidden" name="unit" value={unit} />

      <Field label={`Reading (${unit})`} name="odometer" error={state.fields?.odometer}>
        <input id="odometer" name="odometer" inputMode="decimal" required placeholder="104250" />
      </Field>
      <Field
        label="Date"
        name="recorded_on"
        type="date"
        defaultValue={todayISO()}
        error={state.fields?.recorded_on}
      />

      <div className="actions" style={{ marginTop: 12 }}>
        <SubmitButton className="btn" pendingLabel="Saving…">
          Record mileage
        </SubmitButton>
      </div>
    </form>
  );
}
