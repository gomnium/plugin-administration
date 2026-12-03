# Gomnium Administration

[![Go coverage](https://raw.githubusercontent.com/gomnium/plugin-administration/coverage-badge/go-coverage.svg)](https://github.com/gomnium/plugin-administration/actions/workflows/ci.yml)

Administration provides user and session management, database and cache monitoring, and a scheduler dashboard. The Go backend, English and German messages and Vue views ship together.

## Install

1. Pin `github.com/gomnium/plugin-administration` in the host. Skeleton uses the same submodule for Go and Vue.
2. Register `administration.Administration(app, cfg, authorization.Require(administration.ReadPermission), accountService, accountGrid, apiKeyStore)` using the `backend` Go package. The framework supplies the account service and grid. Install the framework authentication, session activity and account administration and API-key migrations.
3. Register `administrationPlugin(icon)` from `@gomnium/plugin-administration-vue` and enable `administration` in the host plugin list.
4. Publish the messages from `backend/monitoringtext.Messages(language)` with the host's locale catalogs.

Grant `settings:read` for monitoring or `accounts:read` for user and session visibility. Account edits, password resets, session revocation, account status and inactivity settings each require a separate permission. The API checks grants on each request. The monitoring-only installation remains available as `administration.Plugin` and `monitorPlugin` with the `settings` application ID. Its endpoints are `/api/settings/overview` and `/api/settings/scheduler`.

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
