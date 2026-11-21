# formae-plugin-cloudflare

A [formae](https://github.com/platform-engineering-labs/formae) plugin that manages Cloudflare
resources. Scaffolded with `formae plugin init` from the official plugin template.
Namespace: `CLOUDFLARE` (resource types look like `CLOUDFLARE::<Module>::<Resource>`).

## Layout
- `cloudflare.go`: `ResourcePlugin` implementation: dispatch, target config, CRUD, List.
- `client.go`: Cloudflare v4 HTTP client. `resources.go`: one provisioner per resource type (DNS Record, KV Namespace).
- `cloudflare_test.go`: unit tests against an in-memory fake API (`go test ./...`, no credentials needed).
- `main.go`: plugin entrypoint.
- `schema/pkl/`: Pkl resource schemas (one module per Cloudflare product).
- `formae-plugin.pkl`: plugin manifest (name, version, license; do not edit `minFormaeVersion`).
- `testdata/*.pkl`: conformance fixtures. `examples/basic/`: usage example.
- `conformance_test.go`: conformance suite.

## Commands
- `export PATH=/opt/pel/bin:$PATH` (formae CLI)
- `make build`, `make verify-schema`, `go test ./...`, `make conformance-test` (needs real credentials)
- `formae eval examples/basic/main.pkl`
- `formae apply --mode reconcile --watch examples/basic/main.pkl`

## Rules
- Never commit credentials. Tests read `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` from the environment.
- Use a scoped API token on a throwaway Cloudflare account or zone for conformance tests.
- License must stay one of Apache-2.0, BSD-3-Clause, MIT, MPL-2.0 (Hub requirement).
- Every new resource needs: Pkl schema, CRUD in Go, a `testdata` fixture, and a passing conformance test.
- Use the official `cloudflare-go` SDK for API calls. Handle pagination and rate limits.

## Backlog (see BACKLOG.md for details)
Start with GitHub issue #7 (full context and ordered tasks). Work through the backlog in order; each item is a self-contained unit of work.

## Gotchas
- The Pkl `formae.Resource` base class already defines `type`, so the DNS record type property is `recordType` (the plugin maps it to Cloudflare's `type`).
- Go modules: the `replace`d `github.com/JeroenSoeters/ergo` tag fetched directly from GitHub failed its go.sum check here. Fetching via the public proxy worked with hashes verified: `export GOPROXY=https://proxy.golang.org`. Do not edit go.sum or disable checksum verification to get around it.
- Status is trivial because every implemented Cloudflare call is synchronous.
- Conformance tests have NOT been run against real Cloudflare yet (no credentials were available).

## Issue claims
Before starting work on an issue, follow
https://github.com/elviskahoro/oss-hq/blob/main/AGENT-LABELS.md
