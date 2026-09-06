import type { Metadata } from "next";
import Link from "next/link";

import { SignUpForm } from "./form";

export const metadata: Metadata = { title: "Create an account" };

export default function RegisterPage() {
  return (
    <main className="auth-shell">
      <div className="card">
        <p className="eyebrow">Garage Logbook</p>
        <h1>Create an account</h1>
        <p className="subtitle small">
          Two vehicles free, with everything you enter yours to export.
        </p>
        <hr className="soft" />
        <SignUpForm />
      </div>
      <p className="auth-foot">
        Already have an account? <Link href="/login">Sign in</Link>
      </p>
    </main>
  );
}
