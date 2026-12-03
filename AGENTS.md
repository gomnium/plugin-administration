# Working on Administration

The [Go entry point](backend/plugin.go) registers permissions and API routes. The [Vue entry point](frontend/vue/index.ts) registers the dashboard with the host application. Keep their installation contract in the [public reference](README.md).

Run `go test -race ./...` from the repository root and `npm test` in `frontend/vue`. The [maintainer guide](docs/internal/README.md) covers testing against a sibling Gomnium checkout.
