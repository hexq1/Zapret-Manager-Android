package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strings"
)

type warpRequest struct {
	ID         string `json:"id"`
	AuthToken  string `json:"auth_token"`
	PrivateKey string `json:"private_key"`
	LicenseKey string `json:"license_key"`
	Address    string `json:"address"`
	Port       int    `json:"port"`
	UseIPv6    bool   `json:"use_ipv6"`
	MTU        int    `json:"mtu"`
}

func warpParse(data []byte, mode, cachePath string) (map[string]any, error) {
	if mode != "warp-wg" && mode != "warp-masque" {
		return nil, errors.New("unsupported warp mode")
	}
	if !filepath.IsAbs(cachePath) || filepath.Clean(cachePath) != cachePath {
		return nil, errors.New("invalid cache path")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var req warpRequest
	if err := decoder.Decode(&req); err != nil {
		return nil, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, errors.New("trailing JSON")
	}
	if (req.ID == "") != (req.AuthToken == "") {
		return nil, errors.New("incomplete account")
	}
	if req.Port < 0 || req.Port > 65535 || (req.Port != 0 && req.Address == "") {
		return nil, errors.New("invalid endpoint port")
	}
	if req.Address != "" && (len(req.Address) > 253 || strings.ContainsAny(req.Address, " /\\@") || net.ParseIP(req.Address) == nil && mode == "warp-masque") {
		return nil, errors.New("invalid endpoint address")
	}
	profile := map[string]any{"detour": "direct"}
	if req.ID != "" {
		profile["id"] = req.ID
		profile["auth_token"] = req.AuthToken
	}
	if req.LicenseKey != "" {
		profile["license_key"] = req.LicenseKey
	}
	settings := map[string]any{"type": "warp", "tag": "proxy", "profile": profile}
	cache := map[string]any{"enabled": true, "path": cachePath}
	config := map[string]any{
		"log":          map[string]any{"level": "error"},
		"outbounds":    []any{map[string]any{"type": "direct", "tag": "direct"}},
		"route":        map[string]any{"final": "proxy"},
		"experimental": map[string]any{"cache_file": cache},
	}
	if mode == "warp-wg" {
		if req.MTU != 0 || req.UseIPv6 {
			return nil, errors.New("unsupported warp endpoint option")
		}
		if req.ID != "" && req.PrivateKey == "" {
			return nil, errors.New("existing wireguard key required")
		}
		if req.PrivateKey != "" {
			if err := wgKey(req.PrivateKey); err != nil {
				return nil, err
			}
			profile["private_key"] = req.PrivateKey
		}
		if req.Address != "" {
			settings["address"] = req.Address
		}
		if req.Port != 0 {
			settings["port"] = req.Port
		}
		cache["store_warp_config"] = true
		config["endpoints"] = []any{settings}
	} else {
		if req.PrivateKey != "" || req.MTU != 0 {
			return nil, errors.New("unsupported masque option")
		}
		settings["type"] = "masque"
		settings["use_ipv6"] = req.UseIPv6
		if req.Address != "" {
			settings["address"] = req.Address
		}
		if req.Port != 0 {
			settings["port"] = req.Port
		}
		cache["store_masque_config"] = true
		config["outbounds"] = []any{settings, map[string]any{"type": "direct", "tag": "direct"}}
	}
	return config, nil
}
