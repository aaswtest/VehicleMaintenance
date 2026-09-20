# GitHub publication and security checklist

Reviewed 2026-12-23. The local main branch has three rewritten commits. Publish only the reviewed branch. **Rotate any previously used example credentials before running an existing installation.** Git cleanup cannot invalidate credentials.

## Changes across the three revisions

- Removed shared signing, database and storage secrets, personal email addresses in the README and commit identities, and the tracked TypeScript build cache. The author's name and project namespace remain visible. Future local commits use a GitHub noreply address. Confirm GitHub associates it with your account if attribution matters.
- Fresh setups generate independent random secrets with OpenSSL in a private, ignored `.env`. The template has blank secret fields. PostgreSQL and MinIO publish only on loopback. The local API defaults to loopback. The web dev server can still be reachable on the network. Use an isolated network and test accounts for LAN testing.
- Updated pnpm to 12.10.0, Next.js to 15.5.31, Go to 1.26.12, chi to 5.5.0 and x/crypto to 0.62.0. The workspace overrides cover PostCSS, js-yaml, brace-expansion, source-map-js, sharp and semver. Review overrides with each dependency update and remove them once upstream versions pass the audit.
- The initial pnpm audit reported 19 advisories, including two critical. Go reported 23 standard library findings with call paths. After upgrades, pnpm audit and govulncheck reported no known vulnerabilities. Go tests, six core tests, TypeScript checks, the Next production build and a frozen install passed. Fresh environment generation and Compose configuration were checked without starting services. End-to-end tests and container image scans remain outstanding.

## Existing installations

Skip this section for a new checkout. Run `make setup` there. An old `.env` is deliberately preserved and may lack the newly required `GARAGE_DB_PASSWORD`. Compose will reject an incomplete configuration.

1. Isolate the host, stop application traffic and back up the database, storage and local configuration securely. Do not run `make reset-db` or remove volumes. Check for other instances that used the old values.
2. Move the existing `.env` to a secure location outside this repository. Run `make .env` in the project root. Restore only necessary custom settings. Keep the new JWT key, storage secret and matching database password and URL. Set `GARAGE_HTTP_ADDR=127.0.0.1:8081` for local use. Keep permissions at 0600. Never paste secret output into an issue or commit.
3. Start only the database with `docker compose up -d postgres`. For an existing Compose volume, run `docker compose exec postgres psql -U garage -d garage`. At the psql prompt run `\password garage` and enter the new GARAGE_DB_PASSWORD twice from the private file. Changing the container environment alone does not change a persisted PostgreSQL role. Adapt the role and database names for custom deployments.
4. On a migrated database, sign everyone out by running `UPDATE refresh_tokens SET revoked_at = now() WHERE revoked_at IS NULL;` in psql. Exit with `\q`. Restart every API and worker process with the new signing key after storage is ready.
5. Run `docker compose config -q` and `docker compose up -d --force-recreate minio minio-init`. Verify bucket access and preserved receipts. Rotate any external provider keys separately at their provider. Check that old passwords and tokens fail, existing data is intact and ports 5433, 9000, 9001 and 8081 cannot be reached from another machine. Review access logs for unexpected activity.

## Before publishing

Run these checks from the repository root with Gitleaks installed. Inspect staged changes privately. A clean tree alone cannot establish that older revisions are safe.

```sh
git status --short --branch
git diff --cached --stat
git log --all --format='%h %ae %ce %s'
git log --all --name-only --format= | sort -u
git check-ignore -v .env apps/web/tsconfig.tsbuildinfo
gitleaks git --redact --log-opts=--all .
pnpm install --frozen-lockfile
pnpm audit
(cd apps/api && go test ./... && go run golang.org/x/vuln/cmd/govulncheck@latest ./...)
git ls-remote --heads --tags origin
```

Expect three local commits at review time, no private environment files or keys in the path list and no scanner findings. Only the blank template belongs in Git. Stop on any unexpected output. Revoke a leaked credential first, remove it from every affected revision and rescan. Use a normal push of main only after confirming the destination. If the remote has diverged, reconcile it before publishing. Avoid mirror pushes and force pushes.

Old objects can remain locally in reflogs until Git expires them. A normal branch push sends reachable history. Never share the entire .git directory. A fresh clone of the sanitized branch provides a separate check. Remote caches, forks, backups and other clones require independent cleanup if the original history was ever shared. Enable GitHub secret scanning, push protection and dependency alerts where available. Automated scans cannot guarantee the absence of secrets or vulnerabilities.

## Before production deployment

| Risk | Remediation and acceptance check |
| --- | --- |
| Apple account linking and registration in apps/api/internal/identity/service.go | Keep Apple disabled until linking requires a signed-in user, proof of both identities and verified addresses. Require the invite code for new Apple accounts when configured. Test matching email alone, unverified addresses and missing invites. Each must fail to link or bypass registration. |
| Free checkout in apps/api/internal/billing/service.go | Restrict stub grants to explicit development mode. Reject missing Stripe key, webhook secret or price ID in production. Test each missing setting and verify no entitlement is written. |
| Abuse of authentication routes in apps/api/internal/server/server.go | Limit login, registration and invite attempts by client and account. Verify repeated failures return HTTP 429 and normal access recovers. |
| Transport and infrastructure | Use HTTPS, Secure cookies, restricted database and storage access, and a dedicated least-privilege storage identity. Pin scanned container images by digest instead of relying on floating tags. Run smoke tests only against disposable data. |
