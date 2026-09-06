"use client";

import { useFormStatus } from "react-dom";

/** Disables itself while the enclosing form action is in flight. */
export function SubmitButton({
  children,
  className = "btn btn-primary",
  pendingLabel,
}: {
  children: React.ReactNode;
  className?: string;
  pendingLabel?: string;
}) {
  const { pending } = useFormStatus();
  return (
    <button type="submit" className={className} disabled={pending}>
      {pending ? (pendingLabel ?? "Working…") : children}
    </button>
  );
}

/**
 * A labelled input that renders the API's own field message when present.
 *
 * Validation wording lives on the server so the same rule cannot drift between
 * the form and the endpoint that enforces it.
 */
export function Field({
  label,
  name,
  error,
  hint,
  children,
  ...inputProps
}: {
  label: string;
  name: string;
  error?: string;
  hint?: string;
  children?: React.ReactNode;
} & React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <div className="field">
      <label htmlFor={name}>{label}</label>
      {children ?? (
        <input id={name} name={name} aria-invalid={error ? true : undefined} {...inputProps} />
      )}
      {hint && !error && <span className="hint">{hint}</span>}
      {error && <span className="error">{error}</span>}
    </div>
  );
}

export function FormError({ message }: { message?: string }) {
  if (!message) return null;
  return (
    <div className="notice notice-error" role="alert">
      {message}
    </div>
  );
}
