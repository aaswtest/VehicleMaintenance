import type { Metadata } from "next";
import Link from "next/link";
import { vehicleLabel } from "@garage/core";

import { requireAccount } from "@/lib/client";
import { NewMaintItemForm } from "./form";

export const metadata: Metadata = { title: "Track a service" };

export default async function NewItemPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { client, account } = await requireAccount();
  const [vehicle, serviceDefs] = await Promise.all([client.vehicle(id), client.serviceDefs()]);

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">
            <Link href="/garage">Garage</Link> /{" "}
            <Link href={`/garage/${id}`}>{vehicleLabel(vehicle)}</Link> / Track a service
          </p>
          <h1>Track a service</h1>
          <p className="subtitle">
            Every item carries both a time and a distance interval; whichever elapses first is what
            makes it due.
          </p>
        </div>
      </div>

      <NewMaintItemForm
        vehicleId={id}
        serviceDefs={serviceDefs}
        unit={account.distance_unit}
        dutyCycle={vehicle.duty_cycle}
      />
    </>
  );
}
