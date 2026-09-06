import type { Metadata } from "next";
import Link from "next/link";

import { requireAccount } from "@/lib/client";
import { NewVehicleForm } from "./form";

export const metadata: Metadata = { title: "Add a vehicle" };

export default async function NewVehiclePage() {
  const { account } = await requireAccount();

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">
            <Link href="/garage">Garage</Link> / New
          </p>
          <h1>Add a vehicle</h1>
          <p className="subtitle">
            A VIN speeds this up, but nothing here needs one — a project car with a swapped engine
            is as much a first-class vehicle as a daily driver.
          </p>
        </div>
      </div>

      <NewVehicleForm unit={account.distance_unit} currency={account.currency} />
    </>
  );
}
