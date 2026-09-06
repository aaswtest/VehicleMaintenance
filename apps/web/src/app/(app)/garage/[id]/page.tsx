import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ApiError } from "@garage/api";
import {
  dueLevelClass,
  dueStatus,
  formatDate,
  formatDistance,
  formatMoney,
  formatRelative,
  fromMetersRounded,
  vehicleLabel,
} from "@garage/core";

import { requireAccount } from "@/lib/client";
import {
  deleteMaintenanceItem,
  confirmServiceRecord,
  deleteServiceRecord,
  unconfirmServiceRecord,
} from "@/lib/actions/records";
import { deleteVehicle } from "@/lib/actions/vehicles";
import { OdometerForm } from "./odometer-form";

export const metadata: Metadata = { title: "Vehicle" };

export default async function VehiclePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const { client, account } = await requireAccount();

  let vehicle;
  try {
    vehicle = await client.vehicle(id);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) notFound();
    throw error;
  }

  const [items, records, serviceDefs, readings] = await Promise.all([
    client.maintenanceItems(id),
    client.serviceRecords(id),
    client.serviceDefs(),
    client.odometerReadings(id),
  ]);

  const defsById = new Map(serviceDefs.map((def) => [def.id, def]));
  const itemsById = new Map(items.map((item) => [item.id, item]));
  const itemName = (itemId: string) => {
    const item = itemsById.get(itemId);
    if (!item) return "Unknown item";
    return item.name || defsById.get(item.service_def_id)?.name || "Service";
  };

  const lifetimeCost = records
    .filter((record) => record.state === "confirmed")
    .reduce((total, record) => total + record.total_cost_cents, 0);
  const totalOfOwnership = lifetimeCost + (vehicle.purchase_price_cents ?? 0);

  return (
    <>
      <div className="page-head">
        <div className="grow">
          <p className="eyebrow">
            <Link href="/garage">Garage</Link> / {vehicleLabel(vehicle)}
          </p>
          <h1>{vehicleLabel(vehicle)}</h1>
          <p className="subtitle">
            {[vehicle.model_year, vehicle.make, vehicle.model, vehicle.trim]
              .filter(Boolean)
              .join(" ") || "No details recorded"}
            {vehicle.engine ? ` · ${vehicle.engine}` : ""}
          </p>
        </div>
        <div className="row">
          <Link href={`/garage/${id}/items/new`} className="btn">
            Track a service
          </Link>
          <Link href={`/garage/${id}/records/new`} className="btn btn-primary">
            Log work done
          </Link>
        </div>
      </div>

      <dl className="stats">
        <div>
          <dt>Odometer</dt>
          <dd>{formatDistance(vehicle.odometer_meters, account.distance_unit, account.locale)}</dd>
        </div>
        <div>
          <dt>Duty cycle</dt>
          <dd>{vehicle.duty_cycle}</dd>
        </div>
        <div>
          <dt>Services logged</dt>
          <dd>{records.filter((record) => record.state === "confirmed").length}</dd>
        </div>
        <div>
          <dt>Spent on service</dt>
          <dd>{formatMoney(lifetimeCost, vehicle.currency, account.locale)}</dd>
        </div>
        <div>
          <dt>Total of ownership</dt>
          <dd>{formatMoney(totalOfOwnership, vehicle.currency, account.locale)}</dd>
        </div>
        {vehicle.vin && (
          <div>
            <dt>VIN</dt>
            <dd className="small">{vehicle.vin}</dd>
          </div>
        )}
      </dl>

      <div className="split" style={{ marginTop: 24 }}>
        <div>
          <div className="card">
            <div className="card-head">
              <h2 className="grow">Maintenance schedule</h2>
              <Link href={`/garage/${id}/items/new`} className="btn btn-sm">
                Add item
              </Link>
            </div>

            {items.length === 0 ? (
              <div className="empty">
                <h3>Nothing tracked yet</h3>
                <p className="small">
                  Add the services you care about with their intervals. Community-written schedules
                  arrive in a later release.
                </p>
                <Link href={`/garage/${id}/items/new`} className="btn">
                  Track a service
                </Link>
              </div>
            ) : (
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>Service</th>
                      <th>Interval</th>
                      <th>Last done</th>
                      <th>Status</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {items.map((item) => {
                      const status = dueStatus(item, vehicle.odometer_meters);
                      const def = defsById.get(item.service_def_id);
                      return (
                        <tr key={item.id}>
                          <td>
                            <strong>{item.name || def?.name || "Service"}</strong>
                            {item.severe_only && (
                              <>
                                {" "}
                                <span className="pill pill-warn">Severe only</span>
                              </>
                            )}
                            {item.notes && <div className="small muted">{item.notes}</div>}
                          </td>
                          <td className="num small">
                            {[
                              item.interval_months ? `${item.interval_months} mo` : null,
                              item.interval_meters
                                ? `${fromMetersRounded(
                                    item.interval_meters,
                                    account.distance_unit,
                                  ).toLocaleString(account.locale)} ${account.distance_unit}`
                                : null,
                            ]
                              .filter(Boolean)
                              .join(" | ")}
                          </td>
                          <td className="small">
                            {item.last_done_on ? (
                              <>
                                {formatDate(item.last_done_on, account.locale)}
                                <div className="muted">{formatRelative(item.last_done_on, account.locale)}</div>
                              </>
                            ) : (
                              <span className="muted">Never</span>
                            )}
                          </td>
                          <td>
                            <span className={dueLevelClass(status.level)}>{status.label}</span>
                            {status.dueOn && (
                              <div className="small muted">
                                due {formatDate(status.dueOn, account.locale)}
                              </div>
                            )}
                          </td>
                          <td>
                            <form action={deleteMaintenanceItem}>
                              <input type="hidden" name="item_id" value={item.id} />
                              <input type="hidden" name="vehicle_id" value={id} />
                              <button type="submit" className="btn btn-quiet btn-sm">
                                Remove
                              </button>
                            </form>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="card">
            <div className="card-head">
              <h2 className="grow">Service history</h2>
              <Link href={`/garage/${id}/records/new`} className="btn btn-sm">
                Log work
              </Link>
            </div>

            {records.length === 0 ? (
              <div className="empty">
                <h3>No history yet</h3>
                <p className="small">
                  Log what you have already done — old records seed the intervals, so the schedule
                  becomes useful straight away.
                </p>
              </div>
            ) : (
              <div className="stack">
                {records.map((record) => (
                  <article key={record.id} className="card" style={{ boxShadow: "none" }}>
                    <div className="row">
                      <div className="grow">
                        <strong>{formatDate(record.performed_on, account.locale)}</strong>
                        {record.odometer_meters !== null && (
                          <span className="muted small">
                            {" "}
                            · {formatDistance(record.odometer_meters, account.distance_unit, account.locale)}
                          </span>
                        )}
                        {record.performed_by && (
                          <span className="muted small"> · {record.performed_by}</span>
                        )}
                      </div>
                      {record.state === "draft" ? (
                        <span className="pill pill-warn">Draft</span>
                      ) : (
                        <span className="pill pill-good">Confirmed</span>
                      )}
                      <span className="num">
                        {formatMoney(record.total_cost_cents, record.currency, account.locale)}
                      </span>
                    </div>

                    {record.maint_item_ids.length > 0 && (
                      <p className="small" style={{ margin: "8px 0 0" }}>
                        {record.maint_item_ids.map((itemId) => (
                          <span key={itemId} className="pill" style={{ marginRight: 6 }}>
                            {itemName(itemId)}
                          </span>
                        ))}
                      </p>
                    )}

                    {record.part_lines.length > 0 && (
                      <ul className="small muted" style={{ margin: "10px 0 0", paddingLeft: 18 }}>
                        {record.part_lines.map((line) => (
                          <li key={line.id}>
                            {line.description}
                            {line.part_number ? ` (${line.part_number})` : ""} ×{" "}
                            {line.quantity_milli / 1000} —{" "}
                            {formatMoney(line.total_cost_cents, line.currency, account.locale)}
                          </li>
                        ))}
                      </ul>
                    )}

                    {record.notes && <p className="small" style={{ marginBottom: 0 }}>{record.notes}</p>}

                    <div className="row" style={{ marginTop: 12 }}>
                      {record.state === "draft" ? (
                        <form action={confirmServiceRecord}>
                          <input type="hidden" name="record_id" value={record.id} />
                          <input type="hidden" name="vehicle_id" value={id} />
                          <button type="submit" className="btn btn-sm btn-primary">
                            Confirm
                          </button>
                        </form>
                      ) : (
                        <form action={unconfirmServiceRecord}>
                          <input type="hidden" name="record_id" value={record.id} />
                          <input type="hidden" name="vehicle_id" value={id} />
                          <button type="submit" className="btn btn-sm btn-quiet">
                            Back to draft
                          </button>
                        </form>
                      )}
                      <form action={deleteServiceRecord}>
                        <input type="hidden" name="record_id" value={record.id} />
                        <input type="hidden" name="vehicle_id" value={id} />
                        <button type="submit" className="btn btn-sm btn-quiet">
                          Delete
                        </button>
                      </form>
                    </div>
                  </article>
                ))}
              </div>
            )}
          </div>
        </div>

        <aside>
          <div className="card">
            <div className="card-head">
              <h3 className="grow">Update mileage</h3>
            </div>
            <OdometerForm vehicleId={id} unit={account.distance_unit} />

            {readings.length > 0 && (
              <>
                <hr className="soft" />
                <table>
                  <tbody>
                    {readings.slice(0, 6).map((reading) => (
                      <tr key={reading.id}>
                        <td className="small">{formatDate(reading.recorded_on, account.locale)}</td>
                        <td className="num small">
                          {formatDistance(reading.odometer_meters, account.distance_unit, account.locale)}
                        </td>
                        <td className="small muted">
                          {reading.source === "service_record" ? "from service" : ""}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </>
            )}
          </div>

          <div className="card">
            <div className="card-head">
              <h3 className="grow">Details</h3>
            </div>
            <dl className="small stack" style={{ margin: 0 }}>
              <div>
                <dt className="muted">Platform key</dt>
                <dd className="mono" style={{ margin: 0 }}>{vehicle.platform_key || "—"}</dd>
              </div>
              <div>
                <dt className="muted">Plate</dt>
                <dd style={{ margin: 0 }}>{vehicle.plate || "—"}</dd>
              </div>
              <div>
                <dt className="muted">Tyres</dt>
                <dd style={{ margin: 0 }}>{vehicle.tire_size || "—"}</dd>
              </div>
              <div>
                <dt className="muted">Purchased</dt>
                <dd style={{ margin: 0 }}>
                  {vehicle.purchase_date ? formatDate(vehicle.purchase_date, account.locale) : "—"}
                  {vehicle.purchase_price_cents !== null &&
                    ` · ${formatMoney(vehicle.purchase_price_cents, vehicle.currency, account.locale)}`}
                </dd>
              </div>
            </dl>
            {vehicle.notes && (
              <>
                <hr className="soft" />
                <p className="small" style={{ margin: 0 }}>{vehicle.notes}</p>
              </>
            )}
          </div>

          <div className="card">
            <div className="card-head">
              <h3 className="grow">Remove vehicle</h3>
            </div>
            <p className="small muted">
              This hides the vehicle and everything on it. Records are tombstoned rather than
              destroyed, so a synced device sees the removal too.
            </p>
            <form action={deleteVehicle}>
              <input type="hidden" name="vehicle_id" value={id} />
              <button type="submit" className="btn btn-danger btn-sm">
                Remove {vehicleLabel(vehicle)}
              </button>
            </form>
          </div>
        </aside>
      </div>
    </>
  );
}
