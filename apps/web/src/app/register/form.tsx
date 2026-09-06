"use client";

import { useActionState } from "react";

import { Field, FormError, SubmitButton } from "@/components/form";
import { signUp } from "@/lib/actions/auth";
import type { FormState } from "@/lib/client";

export function SignUpForm() {
  const [state, action] = useActionState<FormState, FormData>(signUp, {});

  return (
    <form action={action}>
      <FormError message={state.error} />

      <Field label="Name" name="display_name" autoComplete="name" error={state.fields?.display_name} />
      <Field
        label="Email"
        name="email"
        type="email"
        autoComplete="email"
        required
        error={state.fields?.email}
      />
      <Field
        label="Password"
        name="password"
        type="password"
        autoComplete="new-password"
        required
        minLength={10}
        hint="At least 10 characters."
        error={state.fields?.password}
      />

      <div className="actions">
        <SubmitButton pendingLabel="Creating…">Create account</SubmitButton>
      </div>
    </form>
  );
}
