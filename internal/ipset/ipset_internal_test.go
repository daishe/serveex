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

package ipset

import (
	"net"
	"strings"
)

func IPBits(ip net.IP) string {
	s := strings.Builder{}
	for _, b := range ipTo16(ip) {
		for i := range 8 {
			if (b>>i)&0x01 == 1 {
				s.WriteByte('1')
				continue
			}
			s.WriteByte('0')
		}
	}
	return s.String()
}

func IPNetBits(ipNet *net.IPNet) (string, string) {
	netIP, mask := ipNetTo16(ipNet)
	return IPBits(netIP), IPBits(net.IP(mask))
}

func IPSetBits(ipSet *IPSet) []string {
	return nodeBits(&ipSet.node)
}

func nodeBits(n *node) []string {
	if n == nil {
		return []string{}
	}
	if n.bit == 0xff {
		return []string{"x"}
	}
	zero := nodeBits(n.zero)
	for i := range zero {
		zero[i] = "0" + zero[i]
	}
	one := nodeBits(n.one)
	for i := range one {
		one[i] = "1" + one[i]
	}
	return append(zero, one...)
}
