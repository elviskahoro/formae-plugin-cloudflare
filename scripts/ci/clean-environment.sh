#!/bin/bash
# © 2026 Elvis Kahoro
# SPDX-License-Identifier: Apache-2.0
#
# Removes leftovers from failed conformance runs. Runs before AND after the
# tests, so it must be idempotent. It only touches resources whose name starts
# with "formae-test-", and only when the credentials are present.

set -u
[ -n "${CLOUDFLARE_API_TOKEN:-}" ] && [ -n "${CLOUDFLARE_ACCOUNT_ID:-}" ] || {
  echo "clean-environment.sh: CLOUDFLARE_API_TOKEN/CLOUDFLARE_ACCOUNT_ID not set, skipping"
  exit 0
}

API=https://api.cloudflare.com/client/v4
A="$API/accounts/$CLOUDFLARE_ACCOUNT_ID"
H="Authorization: Bearer $CLOUDFLARE_API_TOKEN"
PREFIX="formae-test-"

# ids <url> <python expr over the parsed JSON "d" yielding "id name" lines>
ids() { curl -s -H "$H" "$1" | python3 -c "
import sys, json
d = json.load(sys.stdin)
for line in ($2): print(line)
" 2>/dev/null; }

del() { echo "clean-environment.sh: deleting $2"; curl -s -X DELETE -H "$H" "$1" >/dev/null; }

ids "$A/workers/scripts" "[s['id'] for s in d['result'] if s['id'].startswith('$PREFIX')]" |
  while read -r n; do del "$A/workers/scripts/$n" "worker $n"; done

ids "$A/containers/applications" "[x['id'] for x in d['result'] if x['name'].startswith('$PREFIX')]" |
  while read -r u; do del "$A/containers/applications/$u" "container application $u"; done

ids "$A/workers/scripts" "[s['id'] for s in d['result'] if s['id'].startswith('$PREFIX')]" |
  while read -r n; do del "$A/workers/scripts/$n" "worker $n"; done

ids "$A/r2/buckets?per_page=1000" "[b['name'] for b in d['result']['buckets'] if b['name'].startswith('$PREFIX')]" |
  while read -r n; do del "$A/r2/buckets/$n" "r2 bucket $n"; done

ids "$A/d1/database?per_page=100" "[x['uuid'] for x in d['result'] if x['name'].startswith('$PREFIX')]" |
  while read -r u; do del "$A/d1/database/$u" "d1 database $u"; done

if [ -n "${CLOUDFLARE_ZONE_ID:-}" ]; then
  Z="$API/zones/$CLOUDFLARE_ZONE_ID"
  ids "$Z/dns_records?per_page=100" "[r['id'] for r in d['result'] if r['name'].startswith('$PREFIX')]" |
    while read -r r; do del "$Z/dns_records/$r" "dns record $r"; done
  ids "$Z/rulesets" "[r['id'] for r in d['result'] if r['kind']=='zone' and r['phase']=='http_request_firewall_custom' and r['name'].startswith('$PREFIX')]" |
    while read -r r; do del "$Z/rulesets/$r" "waf ruleset $r"; done
fi
exit 0
