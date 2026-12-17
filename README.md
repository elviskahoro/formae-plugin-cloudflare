# formae plugin for Cloudflare

A [formae](https://github.com/platform-engineering-labs/formae) plugin that manages Cloudflare
resources. Namespace: `NET`. Licensed under Apache-2.0.

> Status: unit-tested against an in-memory fake API. The conformance suite has not yet been run
> against real Cloudflare.

## Supported Resources

| Resource Type | Description | Native ID |
|---------------|-------------|-----------|
| `NET::DNS::Record` | DNS record in a zone (the record type field is `recordType`) | `{zoneId}/{recordId}` |
| `NET::KV::Namespace` | Workers KV namespace | `{accountId}/{namespaceId}` |
| `NET::DNS::Zone` | Zone (domain). Delete is refused unless `CLOUDFLARE_ALLOW_ZONE_DELETE=true` | `{accountId}/{zoneId}` |
| `NET::Workers::Script` | Workers script (single ES module; optional Durable Object bindings and SQLite migrations on create, output `durableObjectNamespaceIds`) | `{accountId}/{name}` |
| `NET::R2::Bucket` | R2 bucket (storage class updatable; delete fails if not empty) | `{accountId}/{name}` |
| `NET::D1::Database` | D1 database (read replication updatable) | `{accountId}/{databaseUuid}` |
| `NET::Containers::Application` | Containers application linked to a Durable Object namespace. Image must already be in Cloudflare's registry (`wrangler containers push`); changing `image`/`instanceType` triggers a rolling rollout | `{accountId}/{applicationId}` |
| `NET::WAF::CustomRuleset` | Zone custom firewall rules (one ruleset per zone) | `{zoneId}/{rulesetId}` |

Both types support create, read, update, delete and discovery (list).

## Authentication

Set `CLOUDFLARE_API_TOKEN` in the environment of the formae agent. Use a scoped token
(Zone DNS edit, Workers KV Storage edit). Never put the token in a forma.

## Configuration

```pkl
new formae.Target {
    label = "cloudflare"
    namespace = "NET"
    config = new Mapping {
        ["accountId"] = "<account id>"
        ["zoneId"] = "<zone id>"
        // ["baseUrl"] = "https://api.cloudflare.com/client/v4"  // optional override
    }
}
```

## Behaviour

- Requests that get HTTP 429 or 5xx are retried up to 5 attempts with exponential backoff,
  honouring `Retry-After`. Transport errors are retried for GET requests only.
- Deleting a resource that no longer exists succeeds.
- DNS records are validated before any API call: `MX` and `SRV` require `priority`, and `proxied` is only allowed on `A`, `AAAA` and `CNAME`.

### DNS record content by type

| Type | `content` | Example | `priority` |
|------|-----------|---------|------------|
| A | IPv4 address | `192.0.2.1` | no |
| AAAA | IPv6 address | `2001:db8::1` | no |
| CNAME | target hostname | `target.example.com` | no |
| MX | mail server hostname | `mail.example.com` | required |
| TXT | text value | `v=spf1 include:_spf.example.com ~all` | no |
| NS | nameserver hostname | `ns1.example.com` | no |
| CAA | `flags tag value` | `0 issue "letsencrypt.org"` | no |
| SRV | `weight port target` | `5 5060 sipserver.example.com` | required |


## Examples

```bash
formae eval examples/basic/main.pkl
formae apply --mode reconcile --watch examples/basic/main.pkl
```

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md). Run `go test ./...` (no credentials needed),
`make build`, `make verify-schema`. `make conformance-test` creates real resources and needs
`CLOUDFLARE_API_TOKEN`, `CLOUDFLARE_ACCOUNT_ID` and `CLOUDFLARE_ZONE_ID` for a throwaway account.

> **Billing risk:** R2 Infrequent Access has no free tier and bills per operation, so one test run can cost about $10. The conformance fixtures use `Standard` storage only; Infrequent Access is covered by the unit tests against the fake API. Do not add `storageClass = "InfrequentAccess"` to `testdata/`.

### CI conformance

`.rwx/ci.yml` runs `make conformance-test` against a real throwaway account and zone. Add these secrets to the `formae-plugin-cloudflare` RWX vault first (the run fails without them):

```bash
rwx vaults secrets set --vault formae-plugin-cloudflare CLOUDFLARE_API_TOKEN=... CLOUDFLARE_ACCOUNT_ID=... CLOUDFLARE_ZONE_ID=... CLOUDFLARE_ZONE_NAME=example.com
```

`scripts/ci/clean-environment.sh` runs before and after the suite and deletes leftover `formae-test-*` resources from failed runs. Extract validation needs the plugin published on the Hub.
