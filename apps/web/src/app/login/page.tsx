import type { Metadata } from "next";
import Link from "next/link";

import { SignInForm } from "./form";

export const metadata: Metadata = { title: "Sign in" };

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ next?: string }>;
}) {
  const { next } = await searchParams;

  return (
    <main className="auth-shell">
      <div className="card">
        <p className="eyebrow">Garage Logbook</p>
        <h1>Sign in</h1>
        <p className="subtitle small">Your maintenance record, wherever you are.</p>
        <hr className="soft" />
        <SignInForm next={next} />
      </div>
      <p className="auth-foot">
        No account yet? <Link href="/register">Create one</Link>
      </p>
    </main>
  );
}
