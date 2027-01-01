package main

import (
	"bufio"
	"bytes"
	"errors"
	"net/netip"
	"strings"
)

func domainValid(s string) bool {
	if s == "" || len(s) > 253 || strings.ContainsAny(s, " /\\@#*:") {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func domainListParse(data []byte, outbound string) (map[string]any, error) {
	if !standaloneDestination(outbound) {
		return nil, errors.New("unknown outbound")
	}
	return sectionDomainList(data, outbound)
}

func sectionDomainList(data []byte, outbound string) (map[string]any, error) {
	if !routeDestinationValid(outbound) {
		return nil, errors.New("invalid outbound")
	}
	domains := make([]string, 0)
	prefixes := make([]string, 0)
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), maxInput)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		if len(seen) > 4096 {
			return nil, errors.New("too many entries")
		}
		if strings.Contains(line, "/") {
			if _, err := netip.ParsePrefix(line); err != nil {
				return nil, err
			}
			prefixes = append(prefixes, line)
		} else if addr, err := netip.ParseAddr(line); err == nil {
			if addr.Is4() {
				prefixes = append(prefixes, line+"/32")
			} else {
				prefixes = append(prefixes, line+"/128")
			}
		} else {
			if !domainValid(line) {
				return nil, errors.New("invalid domain list entry")
			}
			domains = append(domains, strings.ToLower(line))
		}
	}
	if scanner.Err() != nil || len(seen) == 0 {
		return nil, errors.New("empty or invalid list")
	}
	rules := make([]any, 0, 2)
	if len(domains) != 0 {
		rules = append(rules, map[string]any{"domain_suffix": domains, "outbound": outbound})
	}
	if len(prefixes) != 0 {
		rules = append(rules, map[string]any{"ip_cidr": prefixes, "outbound": outbound})
	}
	return map[string]any{"rules": rules}, nil
}
