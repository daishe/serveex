// Copyright 2026 Marek Dalewski
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ipset_test

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/daishe/serveex/internal/ipset"
)

func TestIPSet(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cidrs    []string
		checkIPs []struct {
			ip   string
			want bool
		}
	}{
		{
			name:  "empty-ipset",
			cidrs: nil,
			checkIPs: []struct {
				ip   string
				want bool
			}{
				{"1.1.1.1", false},
			},
		},
		{
			name:  "single-cidr",
			cidrs: []string{"192.168.1.0/24"},
			checkIPs: []struct {
				ip   string
				want bool
			}{
				{"192.168.2.1", false},
				{"192.168.1.1", true},
				{"192.168.0.255", false},
				{"192.168.1.0", true},
				{"192.168.1.255", true},
				{"192.168.2.0", false},
			},
		},
		{
			name:  "multiple-cidrs",
			cidrs: []string{"10.0.0.0/8", "172.16.0.0/12"},
			checkIPs: []struct {
				ip   string
				want bool
			}{
				{"192.168.1.1", false},
				{"10.1.2.3", true},
				{"9.255.255.255", false},
				{"10.0.0.0", true},
				{"10.255.255.255", true},
				{"11.0.0.0", false},
				{"172.16.5.4", true},
				{"172.15.255.255", false},
				{"172.16.0.0", true},
				{"172.16.255.255", true},
				{"172.17.0.0", false},
			},
		},
		{
			name:  "single-cidr-32",
			cidrs: []string{"8.8.8.8/32"},
			checkIPs: []struct {
				ip   string
				want bool
			}{
				{"8.8.4.4", false},
				{"8.8.8.8", true},
				{"8.8.8.7", false},
				{"8.8.8.9", false},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			set := &ipset.IPSet{}

			for _, cidr := range test.cidrs {
				_, ipNet, err := net.ParseCIDR(cidr)
				require.NoError(t, err, "bad test: failed to parse CIDR %q", cidr)
				ipNetIP, ipNetMask := ipset.IPNetBits(ipNet)
				t.Logf("adding %s [%s] [%s]", ipNet, ipNetIP, ipNetMask)
				set.Add(ipNet)
			}

			ipSetDump := ipset.IPSetBits(set)
			if len(ipSetDump) == 0 {
				t.Logf("ipset is empty")
			}
			for _, entry := range ipSetDump {
				t.Logf("ipset [%s]", entry)
			}

			for _, check := range test.checkIPs {
				ip := net.ParseIP(check.ip)
				require.NotZero(t, ip, "bad test: failed to parse IP %q", check.ip)
				t.Logf("checking IP %s [%s]", ip, ipset.IPBits(ip))
				assert.Equal(t, check.want, set.Has(ip), "IPSet.Has bad result for IP %q", check.ip)
			}
		})
	}
}
