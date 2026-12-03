# Maintaining Administration

The [plugin README](../../README.md) supplies the Administration reference on gomnium.dev. Update it when installation, permissions or the attention-check API changes. Keep repository maintenance notes in this directory.

## Verify the plugin

Run `go test -race ./...` from the repository root. To test against a sibling Gomnium checkout, use a temporary module file so the committed dependency stays pinned.

```sh
cp go.mod local.mod
cp go.sum local.sum
go mod edit -modfile=local.mod -replace=github.com/gomnium/gomnium=../gomnium
GOWORK=off go test -mod=readonly -modfile=local.mod -race ./...
```

Run `npm test` in [frontend/vue](../../frontend/vue) to check the Vue package. Skeleton also exercises the dashboard, scheduler detail and drawer navigation in Chromium.
