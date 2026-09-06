import type { Metadata } from "next";
import Link from "next/link";
import { vehicleLabel } from "@garage/core";

import { requireAccount } from "@/lib/client";
import { NewServiceRecordForm } from "./form";

export const metadata: Metadata = { title: "Log work done" };

export default async function NewRecordPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { client, account } = await requireAccount();
  const [vehicle, items, serviceDefs] = await Promise.all([
    client.vehicle(id),
    client.maintenanceItems(id),
    client.serviceDefs(),
  ]);

  const defsById = new Map(serviceDefs.map((def) => [def.id, def]));
  const options = items.map((item) => ({
    id: item.id,
    label: item.name || defsById.get(item.service_def_id)?.name || "Service",
  }));

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">
            <Link href="/garage">Garage</Link> /{" "}
            <Link href={`/garage/${id}`}>{vehicleLabel(vehicle)}</Link> / Log work
          </p>
          <h1>Log work done</h1>
          <p className="subtitle">
            Tick everything this visit covered. Confirming resets those items and records the
            mileage.
          </p>
        </div>
      </div>

      <NewServiceRecordForm
        vehicleId={id}
        items={options}
        unit={account.distance_unit}
        currency={vehicle.currency}
        currentOdometer={vehicle.odometer_meters}
      />
    </>
  );
}
