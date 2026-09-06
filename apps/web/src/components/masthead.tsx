import Link from "next/link";
import type { Account } from "@garage/core";

import { signOut } from "@/lib/actions/auth";

export function Masthead({ account }: { account: Account }) {
  return (
    <header className="masthead">
      <div className="masthead-inner">
        <Link href="/garage" className="wordmark">
          Garage Logbook
        </Link>
        {account.tier === "free" ? <span className="pill">Free</span> : <span className="pill pill-accent">Unlocked</span>}
        <nav>
          <Link href="/garage">Garage</Link>
          <Link href="/settings">Settings</Link>
          <form action={signOut} className="inline-form">
            <button type="submit" className="btn btn-quiet btn-sm">
              Sign out
            </button>
          </form>
        </nav>
      </div>
    </header>
  );
}
