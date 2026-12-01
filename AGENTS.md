# formae-plugin-cloudflare

A [formae](https://github.com/platform-engineering-labs/formae) plugin that manages Cloudflare
resources. Scaffolded with `formae plugin init` from the official plugin template.
Namespace: `CLOUDFLARE` (resource types look like `CLOUDFLARE::<Module>::<Resource>`).

## Layout
- `cloudflare.go`: `ResourcePlugin` implementation: dispatch, target config, CRUD, List.
- `client.go`: Cloudflare v4 HTTP client. `resource.go`: provisioner interface and shared helpers; one file per resource type (`dns_record.go`, `dns_zone.go`, `kv_namespace.go`).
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

## Working issues and labels

gh-dash hides issues labeled `status::*` and `gas-city`, so label hygiene decides what humans see.

| Label | Meaning |
| --- | --- |
| `status::in_progress` | Claimed and being worked on by an agent. Do not pick up. |
| `status::blocked` | Waiting on another issue in this repo ("blocked by #N"). |
| `status::blocked-external` | Waiting on something outside the repo (another repo, upstream, a vendor). |
| `status::deferred` | Parked on purpose; revisit date is in a comment. |
| `needs-human` | A person must decide. Agents must not pick up. |
| `gas-city` | Routed to Gas City. Conductor dispatch must not pick up. |
| `stale-claim` | Claim has no recent heartbeat; reclaimable. |

### Picking up work
1. Never pick up an issue labeled `needs-human`, `status::in_progress`, `status::blocked`, `status::blocked-external`, `status::deferred`, or `gas-city`.
2. An issue labeled `stale-claim` may be reclaimed. Re-claim it and comment that you took over.

### Claiming (required before any work)
3. When you start an issue, claim it first: add `status::in_progress`, assign yourself, and leave a one-line "starting" comment.
4. If `status::in_progress` is already present, stop. Two agents must never work one issue.
5. Re-read the labels right after claiming. If another agent claimed at the same moment, back off.
6. For long-running work, comment periodically so the claim does not become a `stale-claim`.

### Releasing
7. When done, put `Closes #N` in the PR body and remove `status::in_progress` once the PR is open. Merge closes the issue.
8. If you abandon or fail, remove `status::in_progress` and comment what happened and what remains. Never leave a dead claim.
9. If you need a decision you cannot make, remove `status::in_progress`, add `needs-human`, and comment the exact question. Do not guess. Never remove `needs-human` yourself.

### Blocked and deferred
10. Blocked by another issue in this repo: add `status::blocked`, comment "blocked by #N", and release the claim.
11. Blocked by something outside the repo: add `status::blocked-external`, comment what you are waiting on, and release the claim.
12. Never set `status::deferred` yourself. Only a human parks work.
