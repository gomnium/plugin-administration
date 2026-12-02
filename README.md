# Gomnium Monitor

[![Go coverage](https://raw.githubusercontent.com/gomnium/plugin-monitor/coverage-badge/go-coverage.svg)](https://github.com/gomnium/plugin-monitor/actions/workflows/ci.yml)

Monitor adds the Settings application to a Gomnium host. It provides live SQL pool and cache statistics, a scheduler dashboard, and per-job outcome and error details. The Go backend, English and German messages, and Vue implementation ship together.

## Install

Pin a release of this repository in your application. The skeleton uses a Git submodule so the Go and Vue halves always come from the same commit.

1. Require the Go module `github.com/gomnium/plugin-monitor`. For a submodule install, use a Go module replacement pointing to its root.
2. Import its `/backend` package as `monitor`. Register `monitor.Plugin(app, cfg, authorization.Require(monitor.ReadPermission))`. The host supplies its initialized server, provider configuration and permission middleware.
3. Add the npm dependency `@gomnium/plugin-monitor-vue` from the checkout’s `frontend/vue` directory. Import `monitorPlugin` and register `monitorPlugin(icon)` with your Gomnium Vue application host. The package exports Vue source for Vite to compile and shares the host's Vue, Vuetify and Gomnium instances.
4. Enable `settings` in the host's plugins array and grant `settings:read` to the appropriate roles. Publish the catalog returned by `backend/monitoringtext.Messages(language)` alongside the host's own messages.

The install ID, permission, and existing read endpoints (`/api/settings/overview` and `/api/settings/scheduler`) are stable across the extraction. Cache size counts measurable payload bytes. Scheduler failures are retained for the lifetime of the running provider. Disabling the plugin unmounts its endpoints. It owns no database tables.

## Contribute to Attention needed

Pass checks to `monitor.Plugin` when wiring the host. Each dashboard load or refresh evaluates them against current application data. For example, a personal library app can check when its catalog was due to sync:

```go
catalogSync := monitor.AttentionCheck{
    ID: "library.catalog-sync",
    Evaluate: func(ctx context.Context) (*monitor.Finding, error) {
        due, err := library.NextCatalogSyncDeadline(ctx) // your application's data
        if err != nil || due.IsZero() || time.Now().Before(due) {
            return nil, err
        }
        return &monitor.Finding{
            TitleKey: "library.catalog_sync_overdue",
            Since: due,
            Path: "/library/sync",
        }, nil
    },
}
monitor.Plugin(app, cfg, authorization.Require(monitor.ReadPermission), catalogSync)
```

Publish the title key in your catalog and point `Path` at an existing application route. Register only checks from enabled applications. Return `nil, nil` when healthy, or an error when the source cannot be checked. A failed check shows its ID and leaves the other results visible. Set `Critical: true` for urgent findings. Checks share the request context and can run concurrently across requests. Use quick, read-only lookups and return details suitable for everyone with `settings:read`. The destination enforces its own access rules.

Scheduler failures appear automatically and clear after success. Interval jobs are overdue after two intervals without a successful completion, measured from the later of scheduling start or last success. For other schedules Monitor flags an idle job whose reported next run is at least a minute past due. Use an application check for business calendars or deadlines that must survive restarts.

## Verification

Run `go test -race ./...` against the matching Gomnium source. With a private framework checkout alongside the plugin, the following commands use its source during verification.

```sh
cp go.mod local.mod
cp go.sum local.sum
go mod edit -modfile=local.mod -replace=github.com/gomnium/gomnium=../gomnium
GOWORK=off go test -mod=readonly -modfile=local.mod -race ./...
```
The skeleton additionally exercises the Vue dashboard, scheduler detail and drawer navigation in Chromium.
