# Backlog

Each item is sized for one agent / one PR. Import into beads (`bd create`) when the rig is added.

## Done
- Scaffold from the official template; Apache-2.0.
- HTTP client (`client.go`): bearer auth, error envelope, pagination, 404 detection.
- Target config (`accountId`, `zoneId`, `baseUrl`); token from `CLOUDFLARE_API_TOKEN`.
- `CLOUDFLARE::DNS::Record` full CRUD + discovery (`resources.go`).
- `CLOUDFLARE::KV::Namespace` full CRUD + discovery.
- Pkl schema, examples, conformance fixtures; unit tests against a fake API (`cloudflare_test.go`).
- 429/5xx retry with backoff and `Retry-After` in `client.do`, with unit tests.
- README rewritten; CI Go version aligned with `go.mod` (1.26).
- `CLOUDFLARE::DNS::Zone` CRUD + discovery; delete guarded by `CLOUDFLARE_ALLOW_ZONE_DELETE=true`. No conformance fixture yet (would create a real zone; needs a throwaway domain).
- `make build`, `make verify-schema`, `go test ./...` all pass.

## Todo
1. **Run conformance tests for real** (`make conformance-test`) against a throwaway account/zone: needs `CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID`, `CLOUDFLARE_ZONE_ID`. Fix whatever the harness finds (likely: DNS read-back normalisation of `content`/`name`, TXT quoting, `resource-replace.pkl` semantics).
2. **Zone**: add conformance fixtures once a throwaway domain is available.
3. **Workers**: `CLOUDFLARE::Workers::Script` and routes.
4. **R2**: `CLOUDFLARE::R2::Bucket`.
5. **D1** databases; **KV keys** (optional).
6. **Rulesets/WAF/Page Rules**.
7. **Refactor**: split `resources.go` into one file per resource type once there are more than 3.
9. **CI**: fill in `.rwx/ci.yml` credentials and run conformance on PRs.
10. **Hub**: register on the formae Hub (installs a GitHub App) and tag a release.
