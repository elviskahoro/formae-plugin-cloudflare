// © 2026 Elvis Kahoro
//
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

func TestDNSValidate(t *testing.T) {
	yes, prio := true, 10
	cases := []struct {
		name string
		p    dnsProps
		ok   bool
	}{
		{"A proxied", dnsProps{Type: "A", Proxied: &yes}, true},
		{"MX with priority", dnsProps{Type: "MX", Priority: &prio}, true},
		{"MX without priority", dnsProps{Type: "MX"}, false},
		{"SRV without priority", dnsProps{Type: "SRV"}, false},
		{"TXT proxied", dnsProps{Type: "TXT", Proxied: &yes}, false},
		{"TXT plain", dnsProps{Type: "TXT"}, true},
	}
	for _, c := range cases {
		if err := c.p.validate(); (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}
