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
- `CLOUDFLARE::Workers::Script` CRUD + discovery; conformance passes on real Cloudflare.
- `CLOUDFLARE::R2::Bucket` CRUD + discovery; conformance passes on real Cloudflare.
- `CLOUDFLARE::D1::Database` CRUD + discovery; conformance passes on real Cloudflare.
- `CLOUDFLARE::WAF::CustomRuleset` CRUD + discovery; conformance passes on real Cloudflare.
- R2 conformance fixtures use `Standard` only (Infrequent Access billed ~$10/run, #23); the bucket update fixture was removed.
- `make build`, `make verify-schema`, `go test ./...` all pass.

## Todo
1. **Conformance**: CRUD and discovery pass against real Cloudflare (aichurch.tools). Extract can only pass once the plugin is published on the Hub (task 10); until then it 404s resolving `cloudflare@0.1.0`.
2. **Zone**: add conformance fixtures once a throwaway domain is available.
3. **Workers**: routes (the `Script` type is done).
4. (done) R2 bucket.
5. **KV keys** (optional). (D1 is done.)
6. **Page Rules**, managed/rate-limit rulesets (custom firewall rules are done).
7. (done) `resources.go` split into one file per resource type.
9. **CI**: conformance runs on PRs once the RWX secrets exist (see README); then confirm it is green.
10. **Hub**: register on the formae Hub (installs a GitHub App) and tag a release.
