import type { Metadata } from "next";
import Link from "next/link";
import { formatDistance, vehicleLabel } from "@garage/core";

import { requireAccount } from "@/lib/client";

export const metadata: Metadata = { title: "Garage" };

export default async function GaragePage() {
  const { client, account } = await requireAccount();
  const [vehicles, entitlement] = await Promise.all([client.vehicles(), client.entitlement()]);

  const atLimit =
    entitlement.vehicle_limit !== null && entitlement.vehicles_used >= entitlement.vehicle_limit;

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">Your garage</p>
          <h1>
            {vehicles.length} {vehicles.length === 1 ? "vehicle" : "vehicles"}
          </h1>
          <p className="subtitle">
            Everything you have done, and everything the manual says to do next.
          </p>
        </div>
        {!atLimit && (
          <Link href="/garage/new" className="btn btn-primary">
            Add a vehicle
          </Link>
        )}
      </div>

      {atLimit && (
        <div className="notice notice-warn">
          <strong>Free tier reached.</strong> You are using {entitlement.vehicles_used} of{" "}
          {entitlement.vehicle_limit} vehicles.{" "}
          <Link href="/settings">Unlock the full garage</Link> to add more. Everything already
          entered stays yours either way.
        </div>
      )}

      {vehicles.length === 0 ? (
        <div className="empty">
          <h3>No vehicles yet</h3>
          <p>Add the first one and start recording what has been done to it.</p>
          <Link href="/garage/new" className="btn btn-primary">
            Add a vehicle
          </Link>
        </div>
      ) : (
        <div className="grid">
          {vehicles.map((vehicle) => (
            <Link key={vehicle.id} href={`/garage/${vehicle.id}`} className="vehicle-card">
              <div className="row">
                <h3 className="grow">{vehicleLabel(vehicle)}</h3>
                {vehicle.duty_cycle === "severe" && <span className="pill pill-warn">Severe</span>}
                {vehicle.status !== "active" && <span className="pill">{vehicle.status}</span>}
              </div>
              <p className="vehicle-meta">
                {[vehicle.model_year, vehicle.make, vehicle.model, vehicle.trim]
                  .filter(Boolean)
                  .join(" ") || "No details yet"}
              </p>
              <p className="odometer">
                {formatDistance(vehicle.odometer_meters, account.distance_unit, account.locale)}
              </p>
            </Link>
          ))}
        </div>
      )}
    </>
  );
}
