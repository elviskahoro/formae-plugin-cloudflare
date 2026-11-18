# Handover prompt: formae-plugin-cloudflare

You are taking over `elviskahoro/formae-plugin-cloudflare`, a plugin for
[formae](https://github.com/platform-engineering-labs/formae) (infrastructure as code with an
always-on agent, Pkl schemas, and no state file) that manages Cloudflare resources. Read
`AGENTS.md` first, then `BACKLOG.md`. This file gives the context and the exact next steps.

## Background
- formae: the CLI talks to an agent. Plugins are separate processes that implement the Go
  `plugin.ResourcePlugin` interface (Create/Read/Update/Delete/Status/List) and ship a Pkl schema.
  Resource types look like `CLOUDFLARE::<Module>::<Resource>`.
- No official Cloudflare plugin existed when this started. This repo was scaffolded with
  `formae plugin init` from the official template (Apache-2.0, Hub-publishable).
- Reference plugins that follow the same patterns:
  https://github.com/platform-engineering-labs/formae-plugin-vercel (closest: a token-based SaaS API)
  and the other `formae-plugin-*` repos. Plugin docs: https://docs.formae.io/plugin-development/index

## Current state (all verified locally)
- `client.go`: Cloudflare v4 HTTP client (bearer auth, error envelope, pagination via `listAll`, 404 detection).
- `resources.go`: one `provisioner` per type. Implemented: `CLOUDFLARE::DNS::Record`
  (native id `{zoneId}/{recordId}`) and `CLOUDFLARE::KV::Namespace` (`{accountId}/{namespaceId}`).
  Each has create/read/update/delete/list.
- `cloudflare.go`: dispatch by resource type, target config (`accountId`, `zoneId`, `baseUrl`),
  token from `CLOUDFLARE_API_TOKEN`, error-code mapping, idempotent delete, trivial Status
  (all calls are synchronous), List returns empty for foreign types.
- `schema/pkl/core/cloudflare.pkl`: `Config`, `DNSRecord`, `KVNamespace`.
- `cloudflare_test.go`: 5 unit tests against an in-memory fake API.
- `testdata/*.pkl` conformance fixtures and `examples/basic/main.pkl`.
- Passing: `go test ./...`, `make build`, `make verify-schema`, `formae eval examples/basic/main.pkl`.

## NOT done / not verified
- The conformance suite (`make conformance-test`) has never been run: no Cloudflare credentials
  were available. Treat the plugin as untested against the real API.
- `resource-replace.pkl` is a guess at a createOnly change (it renames the record); confirm it
  triggers replacement as intended.
- No 429 retry/backoff. No Zone, Workers, R2, D1, WAF. README is still the template's.
- CI credentials, Hub registration, and a release tag are not done.

## Environment setup
```bash
# formae CLI (installer script needs a TTY; use pelmgr directly)
curl -fsSL https://hub.platform.engineering/get/formae.sh -o /tmp/formae.sh   # read it first
# it just downloads pelmgr and runs:  pelmgr install formae standard --yes
export PATH=/opt/pel/bin:$PATH
# Go >= 1.26 is required by go.mod
export GOPROXY=https://proxy.golang.org
```

## Gotchas (learned the hard way)
1. **go.sum checksum mismatch**: `github.com/JeroenSoeters/ergo v1.999.320-pel.1` (a `replace`
   target) fails verification when fetched directly from GitHub, because the upstream tag appears
   to have moved. Fetching via `proxy.golang.org` works with the existing go.sum. NEVER edit
   go.sum, set `GONOSUMCHECK`/`GOFLAGS=-insecure`, or disable the checksum DB to get past it.
   If the proxy ever fails too, stop and report it.
2. **Pkl property name**: `formae.Resource` already defines `type`, so the DNS record's type
   field is `recordType` in Pkl/properties and is mapped to Cloudflare's `type` in `resources.go`
   (`dnsProps` vs `dnsAPI`).
3. Never put the API token in a forma, test fixture, log, or commit.
4. Conformance tests create and delete REAL resources. Use a throwaway account and zone only.
5. Do not edit `minFormaeVersion` in `formae-plugin.pkl`; `make build` manages it.

## Tasks, in order
1. **Credentialed conformance run.** Needs from the owner: `CLOUDFLARE_API_TOKEN` (scoped:
   Zone DNS edit, Workers KV Storage edit, on a throwaway account), `CLOUDFLARE_ACCOUNT_ID`,
   `CLOUDFLARE_ZONE_ID`. Run `make conformance-test`. If credentials are not available, stop and
   ask; do not fake results. Likely fixes: TXT content quoting on read-back, name normalisation
   (Cloudflare returns FQDN), ttl defaults, `proxied` omitted vs false.
2. Add 429/5xx retry with backoff and `Retry-After` handling in `client.do` (limit is
   1200 requests per 5 minutes per user); add unit tests.
3. `CLOUDFLARE::DNS::Zone` (create needs account id; delete is destructive, so require explicit
   opt-in or leave delete unimplemented with a clear error).
4. `CLOUDFLARE::Workers::Script` + routes; `CLOUDFLARE::R2::Bucket`; D1; then rulesets/WAF.
5. Split `resources.go` into one file per type once there are more than three.
6. Real README (install, auth, supported types, examples); fill in `.github/workflows/ci.yml`.
7. Hub: owner registers the plugin (installs a GitHub App); then tag a release.

## Definition of done for every resource type
Pkl schema with correct `createOnly`/`FieldHint`s, full CRUD plus List, a unit test against the
fake API, a `testdata` fixture trio (create/update/replace), a passing conformance test, and an
entry in the README. `go vet`, `gofmt -l .`, `go test ./...`, `make verify-schema` all clean.

## Working rules
- Small PRs, one backlog item each. Keep `BACKLOG.md` current (move items to Done).
- Commit messages describe the change and why. Do not push to `main` without the owner's say-so
  if branch protection is later added.
- If something contradicts this document, trust the code and update the document.

## Gas Town / rig notes
- Not yet registered as a rig. Suggested: `gt install ~/gt --git`, then
  `gt rig add cloudflare https://github.com/elviskahoro/formae-plugin-cloudflare.git`
  (the repo is private: the machine needs GitHub auth), then turn the Todo items in
  `BACKLOG.md` into beads issues with `bd create`. Gas Town also needs Dolt and `bd`.
- Task 1 is blocked on owner-provided credentials. Tasks 2, 5 and 6 can proceed without them.
