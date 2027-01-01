package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

func wgKey(s string) error {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return errors.New("invalid wireguard key")
	}
	return nil
}

func wgNumber(s string, min, max int) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < min || n > max {
		return 0, errors.New("invalid wireguard number")
	}
	return n, nil
}

func wgPrefixes(s string) ([]string, error) {
	parts := strings.Split(s, ",")
	if len(parts) == 0 || len(parts) > 16 {
		return nil, errors.New("invalid addresses")
	}
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, "/") {
			ip, err := netip.ParseAddr(part)
			if err != nil {
				return nil, err
			}
			if ip.Is4() {
				part += "/32"
			} else {
				part += "/128"
			}
		}
		if _, err := netip.ParsePrefix(part); err != nil {
			return nil, err
		}
		result = append(result, part)
	}
	return result, nil
}

func wgParse(data []byte) (map[string]any, error) {
	sections := []map[string]string{}
	kinds := []string{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), maxInput)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			kind := strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if kind != "interface" && kind != "peer" {
				return nil, errors.New("unsupported section")
			}
			if kind == "interface" && len(sections) != 0 {
				return nil, errors.New("invalid interface placement")
			}
			if kind == "peer" && (len(sections) == 0 || len(sections) > 16) {
				return nil, errors.New("too many peers")
			}
			sections = append(sections, map[string]string{})
			kinds = append(kinds, kind)
			continue
		}
		if len(sections) == 0 {
			return nil, errors.New("missing interface")
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New("invalid entry")
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		if key == "" || value == "" {
			return nil, errors.New("empty entry")
		}
		current := sections[len(sections)-1]
		if _, exists := current[key]; exists {
			return nil, errors.New("duplicate entry")
		}
		current[key] = value
	}
	if scanner.Err() != nil || len(sections) < 2 || kinds[0] != "interface" {
		return nil, errors.New("invalid wireguard config")
	}
	iface := sections[0]
	for key := range iface {
		switch key {
		case "privatekey", "address", "mtu", "listenport", "jc", "jmin", "jmax", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "i1", "i2", "i3", "i4", "i5":
		default:
			return nil, errors.New("unsupported interface option")
		}
	}
	if err := wgKey(iface["privatekey"]); err != nil {
		return nil, err
	}
	addresses, err := wgPrefixes(iface["address"])
	if err != nil {
		return nil, err
	}
	endpoint := map[string]any{"type": "wireguard", "tag": "proxy", "system": false, "address": addresses, "private_key": iface["privatekey"]}
	if iface["mtu"] != "" {
		n, err := wgNumber(iface["mtu"], 576, 9000)
		if err != nil {
			return nil, err
		}
		endpoint["mtu"] = n
	}
	if iface["listenport"] != "" {
		n, err := wgNumber(iface["listenport"], 0, 65535)
		if err != nil {
			return nil, err
		}
		endpoint["listen_port"] = n
	}
	amnezia := map[string]any{}
	for _, key := range []string{"jc", "jmin", "jmax", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4"} {
		if iface[key] == "" {
			continue
		}
		n, err := wgNumber(iface[key], 0, 2147483647)
		if err != nil {
			return nil, err
		}
		amnezia[key] = n
	}
	for _, key := range []string{"i1", "i2", "i3", "i4", "i5"} {
		if iface[key] != "" {
			amnezia[key] = iface[key]
		}
	}
	if len(amnezia) != 0 {
		endpoint["amnezia"] = amnezia
	}
	peers := make([]any, 0, len(sections)-1)
	for i := 1; i < len(sections); i++ {
		p := sections[i]
		for key := range p {
			switch key {
			case "publickey", "presharedkey", "allowedips", "endpoint", "persistentkeepalive":
			default:
				return nil, errors.New("unsupported peer option")
			}
		}
		if err := wgKey(p["publickey"]); err != nil {
			return nil, err
		}
		allowed, err := wgPrefixes(p["allowedips"])
		if err != nil {
			return nil, err
		}
		host, portText, err := net.SplitHostPort(p["endpoint"])
		if err != nil || host == "" {
			return nil, errors.New("invalid peer endpoint")
		}
		port, err := wgNumber(portText, 1, 65535)
		if err != nil {
			return nil, err
		}
		peer := map[string]any{"address": host, "port": port, "public_key": p["publickey"], "allowed_ips": allowed}
		if p["presharedkey"] != "" {
			if err := wgKey(p["presharedkey"]); err != nil {
				return nil, err
			}
			peer["pre_shared_key"] = p["presharedkey"]
		}
		if p["persistentkeepalive"] != "" {
			n, err := wgNumber(p["persistentkeepalive"], 0, 65535)
			if err != nil {
				return nil, err
			}
			peer["persistent_keepalive_interval"] = n
		}
		peers = append(peers, peer)
	}
	endpoint["peers"] = peers
	return map[string]any{"endpoints": []any{endpoint}, "outbounds": []any{map[string]any{"type": "direct", "tag": "direct"}}, "route": map[string]any{"final": "proxy"}}, nil
}
