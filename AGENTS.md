# formae-plugin-cloudflare

A [formae](https://github.com/platform-engineering-labs/formae) plugin that manages Cloudflare
resources. Scaffolded with `formae plugin init` from the official plugin template.
Namespace: `CLOUDFLARE` (resource types look like `CLOUDFLARE::<Module>::<Resource>`).

## Layout
- `cloudflare.go`: `ResourcePlugin` implementation (Create/Read/Update/Delete/List/Status).
- `main.go`: plugin entrypoint.
- `schema/pkl/`: Pkl resource schemas (one module per Cloudflare product).
- `formae-plugin.pkl`: plugin manifest (name, version, license; do not edit `minFormaeVersion`).
- `testdata/*.pkl`: conformance fixtures. `examples/basic/`: usage example.
- `conformance_test.go`: conformance suite.

## Commands
- `export PATH=/opt/pel/bin:$PATH` (formae CLI)
- `make build`, `make conformance-test`
- `formae eval examples/basic/main.pkl`
- `formae apply --mode reconcile --watch examples/basic/main.pkl`

## Rules
- Never commit credentials. Tests read `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` from the environment.
- Use a scoped API token on a throwaway Cloudflare account or zone for conformance tests.
- License must stay one of Apache-2.0, BSD-3-Clause, MIT, MPL-2.0 (Hub requirement).
- Every new resource needs: Pkl schema, CRUD in Go, a `testdata` fixture, and a passing conformance test.
- Use the official `cloudflare-go` SDK for API calls. Handle pagination and rate limits.

## Backlog (see BACKLOG.md for details)
Work through it in order; each item is a self-contained unit of work.
