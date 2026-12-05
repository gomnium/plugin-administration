# Gomnium Administration

[![Go coverage](https://raw.githubusercontent.com/gomnium/plugin-administration/coverage-badge/go-coverage.svg)](https://github.com/gomnium/plugin-administration/actions/workflows/ci.yml)

Administration provides user and session management, database and cache monitoring, and a scheduler dashboard. The Go backend, English and German messages and Vue views ship together.

## Install

1. Pin `github.com/gomnium/plugin-administration` in the host. Skeleton uses the same submodule for Go and Vue.
2. Configure the Go framework's `auth/postgres` runtime with your chosen management permission and browser origin. Include its histories, profile, locale, navigation and `grid/fieldreview/postgres` migrations in the host's plan. Add `administration.Histories()` when this plugin is enabled.
3. Install authentication and field requirements on the host. Call `runtime.RegisterMaintenance(app.RegisterJob)` if the scheduler is enabled. These services work independently of the editors.
4. Initialize uptime state with `administration.ImportUptime(ctx, db, legacyPath, secrets)`. Use an empty path for a fresh installation. Set the same key on `translations.Secrets` and supply the catalog source, editor, public directory and provider database.
5. Use the `backend` package to build the plugin. Include it in the application registry, mount the selected plugins, synchronize page and endpoint grants, and import their messages with `Registry.ImportLocales`.
6. Register `administrationPlugin(icon)` from `@gomnium/plugin-administration-vue` and enable the `administration` ID on the host.

```go
plugin, err := administration.New(app, cfg, administration.Options{
    Auth: runtime,
    Navigation: navigationStore,
    Translations: translations,
})
if err != nil {
    return err
}
```

Grant `settings:read` for monitoring or `accounts:read` for user and session visibility. Account edits, password resets, session revocation, account status and inactivity settings each require a separate permission. The API checks grants on each request. The monitoring-only installation remains available as `administration.Plugin` and `monitorPlugin` with the `settings` application ID. Its endpoints are `/api/settings/overview` and `/api/settings/scheduler`.

## Uptime checks

Open **Administration → Monitoring → Uptime** and choose **Add check**. Use the row actions to edit or delete a check. Both the Dashboard and Uptime show the latest results. A check can be up, retrying, down or backlogged. A down or backlogged check also appears under **Attention needed**.

Set the active and idle heartbeat for each check in seconds. The defaults are 60 seconds while viewed and zero when idle. Set the idle heartbeat to 300, 600 or 3600 for occasional background checks. Visible monitoring pages renew a shared 35-second activity window by fetching cached results every 10 seconds. A scheduler task admits due checks every five seconds, up to four concurrent probes per application instance. The timeout covers the probe. Three retries allow three more heartbeat attempts after the first failure. A successful response clears the failure count.

| Check | What is measured |
| --- | --- |
| Ping | A single ICMP echo using the host's ping utility. |
| HTTP / HTTPS | HTTP status 200–399 from the configured URL. Supports GET, HEAD, POST, PUT and PATCH with optional JSON, form or text payloads. Redirects are reported at the configured URL. |
| SFTP | Verified SSH host key, password authentication and SFTP subsystem availability. Optional folders report the regular file count and oldest file age, excluding subdirectories and symlinks. Count above the configured limit or age reaching the limit marks a backlog. |
| SMTP | A plain SMTP connection, greeting and NOOP response. |
| PostgreSQL | A TLS-verified pgx connection and health query. |
| MySQL / MariaDB / SQL Server | An authenticated health query using the installed mysql, mariadb or sqlcmd executable, respectively. |

Database connections accept separate host, port, user, password and database values or an imported connection URI. Use a monitoring account with read access. The default query is `SELECT 1`. A constant SELECT or `SELECT COUNT(*) FROM schema.table` is supported. Success means the query completed.

The database-backed installation stores definitions, the latest ten heartbeats, the most recent downtime and per-user acknowledgements in PostgreSQL. Use one scheduler instance for probes. The monitoring-only installer reads no files and exposes no editing or acknowledgement endpoints. Use `MonitoringFromFile` with an explicit host-owned filename for read-only probes. File-backed history lives in memory. The former file settings API is retired.

### Protect stored settings

Pass a random 32-byte key encoded as standard base64 to `NewSecrets`, then supply the result through `Options.Translations.Secrets`. Keep the key outside the database. Use the same key for initialization and all processes sharing the installation. With an empty key, only settings without confidential values can be saved.

Stored probe passwords, HTTP bodies and URL parameters, and translation provider passwords and API keys use AES-256-GCM with random nonces. Ciphertext is bound to its destination and purpose. Editing responses omit those values. Names, URL paths, usernames and SQL health queries are readable metadata. File-based probes use the contents of the explicitly supplied file as written. Restrict access to that file.

- Call `ImportUptime(ctx, db, path, secrets)` when the installation is enabled. An empty path initializes storage without reading a file. Only the first initialization can import legacy JSON. It never rewrites the source file.
- For an existing database with plaintext credentials, stop old processes, back up the database and apply pending migrations. Explicitly run `EncryptLegacySettings(ctx, db, secrets)` before serving requests. It verifies existing ciphertext and upgrades plaintext atomically. Repeating the upgrade with the same key is safe.
- Preserve the key separately for restores. The upgrade leaves old backups untouched. Automatic key rotation is unavailable.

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
