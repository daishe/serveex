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
	"fmt"
	"net"
)

type IPSet struct {
	node node
}

func IPNet(ip net.IP) *net.IPNet {
	return &net.IPNet{IP: ipTo16(ip), Mask: net.CIDRMask(128, 128)}
}

func ipTo16(ip net.IP) net.IP {
	return ip.To16()
}

func ipNetTo16(ipNet *net.IPNet) (net.IP, net.IPMask) {
	netIp, mask := ipNet.IP, ipNet.Mask
	if len(netIp) != 16 {
		netIp = netIp.To16()
	}

	maskOnes, maskSize := mask.Size()
	if maskSize == 128 {
		return netIp, mask
	}
	if maskSize != 32 {
		panic(fmt.Errorf("ipset: bad IP mask size %d", maskSize))
	}
	return netIp, net.CIDRMask(maskOnes+96, 128)
}

func (set *IPSet) Has(ip net.IP) bool {
	return set.node.Has(ipTo16(ip))
}

func (set *IPSet) Add(ipNet *net.IPNet) {
	set.node.Add(ipNetTo16(ipNet))
}

func (set *IPSet) AddIP(ip net.IP) {
	set.node.Add(ipTo16(ip), net.CIDRMask(128, 128))
}

type node struct {
	bit  byte
	zero *node
	one  *node
}

func (n *node) sub(v byte) *node {
	if v == 0 {
		return n.zero
	}
	return n.one
}

func (n *node) subOrCreate(v byte) *node {
	var selected **node
	if v == 0 {
		selected = &n.zero
	} else {
		selected = &n.one
	}
	if *selected == nil {
		*selected = &node{bit: n.bit + 1}
	}
	return *selected
}

func ipBit(ip net.IP, bit byte) (byte, bool) {
	octet := int(bit) / 8
	bitInOctet := bit % 8
	if len(ip) <= octet {
		return 0, false
	}
	return (ip[octet] >> bitInOctet) & 0x01, true
}

func (n *node) Has(ip net.IP) bool {
	if n == nil {
		return false
	}
	v, ok := ipBit(ip, n.bit)
	if !ok {
		return true
	}
	return n.sub(v).Has(ip)
}

func (n *node) Add(netIP net.IP, mask net.IPMask) {
	maskSize, _ := mask.Size()
	if int(n.bit) >= maskSize {
		*n = node{bit: 0xff}
		return
	}

	v, ok := ipBit(netIP, n.bit)
	if !ok {
		return
	}
	n.subOrCreate(v).Add(netIP, mask)

	if n.zero != nil && n.one != nil && n.zero.bit == 0xff && n.one.bit == 0xff {
		*n = node{bit: 0xff}
		return
	}
}
