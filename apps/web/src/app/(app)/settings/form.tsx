"use client";

import { useActionState } from "react";
import type { Account } from "@garage/core";

import { Field, FormError, SubmitButton } from "@/components/form";
import { updateProfile } from "@/lib/actions/settings";
import type { FormState } from "@/lib/client";

export function ProfileForm({ account }: { account: Account }) {
  const [state, action] = useActionState<FormState, FormData>(updateProfile, {});

  return (
    <form action={action}>
      <FormError message={state.error} />

      <Field
        label="Name"
        name="display_name"
        defaultValue={account.display_name}
        error={state.fields?.display_name}
      />

      <div className="field-row">
        <Field label="Distance unit" name="distance_unit" error={state.fields?.distance_unit}>
          <select id="distance_unit" name="distance_unit" defaultValue={account.distance_unit}>
            <option value="mi">Miles</option>
            <option value="km">Kilometres</option>
          </select>
        </Field>
        <Field
          label="Currency"
          name="currency"
          defaultValue={account.currency}
          maxLength={3}
          hint="Three-letter code, e.g. USD."
          error={state.fields?.currency}
        />
      </div>

      <div className="actions">
        <SubmitButton pendingLabel="Saving…">Save preferences</SubmitButton>
      </div>
    </form>
  );
}
