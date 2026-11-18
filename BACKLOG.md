# Backlog

Each item is sized for one agent / one PR. Import into beads (`bd create`) when the rig is added.

1. **Auth/target config**: define the Cloudflare target schema (API token, account ID) and wire it into the plugin; read credentials from env.
2. **Zone**: `CLOUDFLARE::DNS::Zone` full CRUD + conformance test.
3. **DNS Record**: `CLOUDFLARE::DNS::Record` (A, AAAA, CNAME, TXT, MX), including List for discovery.
4. **Discovery/List** support for all implemented types so `formae` can find unmanaged resources.
5. **Workers**: `CLOUDFLARE::Workers::Script` and routes.
6. **R2**: `CLOUDFLARE::R2::Bucket`.
7. **KV and D1**: namespaces and databases.
8. **Rulesets/WAF/Page Rules** (scope after 2 to 7).
9. **CI**: fill in `.github/workflows/ci.yml` credentials and run conformance on PRs.
10. **Hub**: register the plugin on the formae Hub and tag a release.
11. **Docs**: README with install, auth, supported types, and examples.
