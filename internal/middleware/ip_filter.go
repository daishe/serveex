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

package middleware

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/headers"
	"github.com/daishe/serveex/internal/ipset"
	"github.com/daishe/serveex/internal/logging"
)

func newIPSet(list []string) (*ipset.IPSet, error) {
	set := &ipset.IPSet{}
	for _, el := range list {
		_, ipNet, err := net.ParseCIDR(el)
		if err == nil {
			set.Add(ipNet)
			continue
		}
		ip := net.ParseIP(el)
		if ip != nil {
			set.Add(ipset.IPNet(ip))
			continue
		}
		return nil, fmt.Errorf("invalid entry %q, expected IP or CIDR", el)
	}
	return set, nil
}

func parseRemoteAddr(r *http.Request) (net.IP, error) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil, fmt.Errorf("failed to parse remote address %q: %w", r.RemoteAddr, err)
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return nil, fmt.Errorf("failed to parse remote address %q: invalid IP value %q", r.RemoteAddr, host)
	}
	return ip, nil
}

func parseXRealIPHeader(r *http.Request) (net.IP, error) {
	v := strings.TrimSpace(r.Header.Get(headers.XRealIP))
	if v == "" {
		return nil, nil
	}
	ip := net.ParseIP(v)
	if ip == nil {
		return nil, fmt.Errorf("failed to parse %q header: invalid IP value %q", headers.XRealIP, v)
	}
	return ip, nil
}

func parseXForwardedForHeader(r *http.Request) ([]net.IP, error) {
	ips := []net.IP(nil)
	for v := range strings.SplitSeq(r.Header.Get(headers.XForwardedFor), ",") {
		v := strings.TrimSpace(v)
		if v == "" {
			continue
		}
		ip := net.ParseIP(v)
		if ip == nil {
			return nil, fmt.Errorf("failed to parse %q header: invalid IP value %q", headers.XForwardedFor, v)
		}
		ips = append(ips, ip)
	}
	return ips, nil
}

func requestIPList(r *http.Request, checkRealIP, checkForwardedFor bool) ([]net.IP, error) {
	li := []net.IP(nil)

	ra, err := parseRemoteAddr(r)
	if err != nil {
		return nil, err
	}
	li = append(li, ra)

	if checkRealIP {
		rip, err := parseXRealIPHeader(r)
		if err != nil {
			return nil, err
		}
		if rip != nil {
			li = append(li, rip)
		}
	}

	if checkForwardedFor {
		ffips, err := parseXForwardedForHeader(r)
		if err != nil {
			return nil, err
		}
		li = append(li, ffips...)
	}

	return li, nil
}

func denyIPFilter(conf *configv1.Config) (func(r *http.Request) bool, error) {
	if len(conf.GetDenyIp()) == 0 {
		return func(_ *http.Request) bool { return true }, nil
	}
	denySet, err := newIPSet(conf.GetDenyIp())
	if err != nil {
		return nil, err
	}

	filter := func(r *http.Request) bool {
		toCheck, err := requestIPList(r, conf.GetCheckRealIpHeader(), conf.GetCheckForwardedForHeader())
		if err != nil {
			logging.Error(r.Context(), "failed to obtain request IPs", err)
			logging.AccessDenied(r, "failed to obtain request IPs")
			return false
		}

		for _, ip := range toCheck {
			if denySet.Has(ip) {
				logging.AccessDenied(r, "IP blacklisted", slog.String("ip", ip.String()))
				return false
			}
		}
		logging.Debug(r.Context(), "deny IP filter: access granted")
		return true
	}
	return filter, nil
}

func allowIPFilter(conf *configv1.Config) (func(r *http.Request) bool, error) {
	if len(conf.GetAllowIp()) == 0 {
		return func(_ *http.Request) bool { return true }, nil
	}
	allowSet, err := newIPSet(conf.GetAllowIp())
	if err != nil {
		return nil, err
	}

	filter := func(r *http.Request) bool {
		toCheck, err := requestIPList(r, conf.GetCheckRealIpHeader(), conf.GetCheckForwardedForHeader())
		if err != nil {
			logging.Error(r.Context(), "failed to obtain request IPs", err)
			logging.AccessDenied(r, "failed to obtain request IPs")
			return false
		}

		for _, ip := range toCheck {
			if !allowSet.Has(ip) {
				logging.AccessDenied(r, "IP not whitelisted", slog.String("ip", ip.String()))
				return false
			}
		}
		logging.Debug(r.Context(), "allow IP filter: access granted")
		return true
	}
	return filter, nil
}
