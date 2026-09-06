# Garage Logbook

Garage Logbook is a web app for people who maintain multiple vehicles. Each
vehicle has its own logbook where owners can track mileage, plan maintenance,
and record completed work, parts, and costs.

For example, after an oil change, an owner can log the date, odometer reading,
and parts used. The vehicle's history and maintenance schedule help them see
when the next change is due by time or distance.

## Architecture

The Next.js web app talks to a Go API through a shared TypeScript client.
The API manages accounts, vehicles, and service records. It stores structured
data in PostgreSQL and uses S3-compatible storage for attachments.

```mermaid
flowchart LR
    Browser --> Web[Next.js web app]
    Web --> API[Go API]
    API --> DB[(PostgreSQL)]
    API --> Files[S3-compatible storage]
    Worker[Go background worker] --> DB
```

The API and background worker share a Go codebase. The worker uses River,
a PostgreSQL-backed job queue, for recurring tasks such as clearing expired
sessions. Shared TypeScript packages provide the API client, unit conversions,
formatting, and maintenance calculations.
