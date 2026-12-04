# Gomnium Administration

[![Go coverage](https://raw.githubusercontent.com/gomnium/plugin-administration/coverage-badge/go-coverage.svg)](https://github.com/gomnium/plugin-administration/actions/workflows/ci.yml)

Administration provides user and session management, database and cache monitoring, and a scheduler dashboard. The Go backend, English and German messages and Vue views ship together.

## Install

1. Pin `github.com/gomnium/plugin-administration` in the host. Skeleton uses the same submodule for Go and Vue.
2. Register `administration.Administration(app, cfg, authorization.Require(administration.ReadPermission), accountService, accountGrid, apiKeyStore)` using the `backend` Go package. The framework supplies the account service and grid. Install the framework authentication, session activity and account administration and API-key migrations.
3. Register `administrationPlugin(icon)` from `@gomnium/plugin-administration-vue` and enable `administration` in the host plugin list.
4. Publish the messages from `backend/monitoringtext.Messages(language)` with the host's locale catalogs.

Grant `settings:read` for monitoring or `accounts:read` for user and session visibility. Account edits, password resets, session revocation, account status and inactivity settings each require a separate permission. The API checks grants on each request. The monitoring-only installation remains available as `administration.Plugin` and `monitorPlugin` with the `settings` application ID. Its endpoints are `/api/settings/overview` and `/api/settings/scheduler`.

## Uptime checks

Open **Administration → Monitoring → Uptime** and choose **Add check**. Use the row actions to edit or delete a check. Both the Dashboard and Uptime show the latest results. A check can be up, retrying, down or backlogged. A down or backlogged check also appears under **Attention needed**.

Set the active and idle heartbeat for each check in seconds. The defaults are 60 seconds while viewed and zero when idle. Set the idle heartbeat to 300, 600 or 3600 for occasional background checks. Visible monitoring pages renew a shared 35-second activity window by fetching cached results every 10 seconds. A scheduler task admits due checks once per minute, up to four concurrent probes per application instance. The timeout covers the probe. Three retries allow three more heartbeat attempts after the first failure. A successful response clears the failure count.

| Check | What is measured |
| --- | --- |
| Ping | A single ICMP echo using the host's ping utility. |
| HTTP / HTTPS | HTTP status 200–399 from the configured URL. Supports GET, HEAD, POST, PUT and PATCH with optional JSON, form or text payloads. Redirects are reported at the configured URL. |
| SFTP | Verified SSH host key, password authentication and SFTP subsystem availability. Optional folders report the regular file count and oldest file age, excluding subdirectories and symlinks. Count above the configured limit or age reaching the limit marks a backlog. |
| SMTP | A plain SMTP connection, greeting and NOOP response. |
| PostgreSQL | A TLS-verified pgx connection and health query. |
| MySQL / MariaDB / SQL Server | An authenticated health query using the installed mysql, mariadb or sqlcmd executable, respectively. |

Database connections accept separate host, port, user, password and database values or an imported connection URI. Use a monitoring account with read access. The default query is `SELECT 1`. A constant SELECT or `SELECT COUNT(*) FROM schema.table` is supported. Success means the query completed.

Skeleton stores check definitions in PostgreSQL through the Administration migration. On first startup it imports the existing local uptime JSON file, if present, in one transaction. The database grid exposes check names and protocols. Runtime status, timing, and folder counts come from the latest probe. Credentials stay in the management path and passwords are omitted from responses. Protect access to the database and its backups. Probe results and the start time of the current incident are held in memory. Configure one active scheduler instance for probes.

## Service accounts

Administrators can create service accounts independently of the human login provider. Assign an existing RBAC role, choose a key lifetime of 1–365 days, and set a limit of 1–10,000 requests per UTC calendar minute. Rotation replaces the secret immediately and preserves the current usage bucket. Revocation stops subsequent calls. Copy a new secret from its one-time dialog. Use the Authorization header with the Bearer scheme over HTTPS.

The framework admits keys only on secure router groups explicitly tagged for API-key access. The ordinary endpoint and grid field permissions apply. The report shows the current bucket and 30 UTC calendar days of calls grouped by HTTP method and registered route pattern. Total calls include rate-limited requests. Usage records avoid raw URLs and query strings.

## Contribute to Attention needed

Pass checks to `administration.Plugin` when wiring the host. Each dashboard load or refresh evaluates them against current application data. For example, a personal library app can check when its catalog was due to sync:

```go
catalogSync := administration.AttentionCheck{
    ID: "library.catalog-sync",
    Evaluate: func(ctx context.Context) (*administration.Finding, error) {
        due, err := library.NextCatalogSyncDeadline(ctx) // your application's data
        if err != nil || due.IsZero() || time.Now().Before(due) {
            return nil, err
        }
        return &administration.Finding{
            TitleKey: "library.catalog_sync_overdue",
            Since: due,
            Path: "/library/sync",
        }, nil
    },
}
administration.Plugin(app, cfg, authorization.Require(administration.ReadPermission), catalogSync)
```

Publish the title key in your catalog and point `Path` at an existing application route. Register only checks from enabled applications. Return `nil, nil` when healthy, or an error when the source cannot be checked. A failed check shows its ID and leaves the other results visible. Set `Critical: true` for urgent findings. Checks share the request context and can run concurrently across requests. Use quick, read-only lookups and return details suitable for everyone with `settings:read`. The destination enforces its own access rules.

Scheduler failures appear automatically and clear after success. Interval jobs are overdue after two intervals without a successful completion, measured from the later of scheduling start or last success. For other schedules Monitor flags an idle job whose reported next run is at least a minute past due. Use an application check for business calendars or deadlines that must survive restarts.

The dashboard Security widget shows the configured CORS policy. Users with account read and inactivity-policy access also see the effective inactivity threshold from Users & sessions.
