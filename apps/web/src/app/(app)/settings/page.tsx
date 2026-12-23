import type { Metadata } from "next";
import { formatDate } from "@garage/core";

import { requireAccount } from "@/lib/client";
import { startCheckout } from "@/lib/actions/settings";
import { ProfileForm } from "./form";

export const metadata: Metadata = { title: "Settings" };

export default async function SettingsPage({
  searchParams,
}: {
  searchParams: Promise<{ unlocked?: string; checkout?: string }>;
}) {
  const { unlocked, checkout } = await searchParams;
  const { client, account } = await requireAccount();
  const entitlement = await client.entitlement();

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">Account</p>
          <h1>Settings</h1>
          <p className="subtitle">{account.email}</p>
        </div>
      </div>

      {unlocked && entitlement.tier === "lifetime" && (
        <div className="notice notice-good">
          <strong>Unlocked.</strong> Your garage is no longer capped.
        </div>
      )}
      {checkout === "cancelled" && (
        <div className="notice">Checkout was cancelled — nothing has been charged.</div>
      )}

      <div className="split">
        <div className="card">
          <div className="card-head">
            <h2 className="grow">Preferences</h2>
          </div>
          <p className="small muted">
            Distances are stored in metres and money in minor units, so changing these only changes
            how figures are displayed — nothing already recorded is converted or lost.
          </p>
          <ProfileForm account={account} />
        </div>

        <aside>
          <div className="card">
            <div className="card-head">
              <h3 className="grow">Plan</h3>
              {account.tier === "lifetime" ? (
                <span className="pill pill-accent">Unlocked</span>
              ) : (
                <span className="pill">Free</span>
              )}
            </div>

            {entitlement.tier === "lifetime" ? (
              <p className="small">
                Unlocked
                {entitlement.unlocked_at
                  ? ` on ${formatDate(entitlement.unlocked_at.slice(0, 10), account.locale)}`
                  : ""}
                {entitlement.source === "manual" ? " (development unlock)" : ""}. Unlimited
                vehicles, one payment, no subscription.
              </p>
            ) : (
              <>
                <p className="small">
                  You are using <strong>{entitlement.vehicles_used}</strong> of{" "}
                  <strong>{entitlement.vehicle_limit}</strong> free vehicles. Unlocking is a single
                  payment — there is no subscription.
                </p>
                {entitlement.development_stub && (
                  <div className="notice notice-warn small">
                    Stripe is not configured on this server, so unlocking here grants the
                    entitlement directly without taking payment. That is the development path.
                  </div>
                )}
                {entitlement.stripe_configured || entitlement.development_stub ? (
                  <form action={startCheckout}>
                    <button type="submit" className="btn btn-primary">
                      Unlock the full garage
                    </button>
                  </form>
                ) : (
                  <p className="small muted">Checkout is currently unavailable.</p>
                )}
              </>
            )}
          </div>

          <div className="card">
            <div className="card-head">
              <h3 className="grow">Your data</h3>
            </div>
            <p className="small muted">
              Everything you enter is yours. Full export and transfer of a vehicle&rsquo;s history
              to another owner arrive with the sharing release.
            </p>
          </div>
        </aside>
      </div>
    </>
  );
}
