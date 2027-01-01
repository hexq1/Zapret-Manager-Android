package main

import (
    "encoding/json"
    "fmt"
    "path/filepath"
)

type composeTransport struct {
    Tag string `json:"tag"`
    Config json.RawMessage `json:"config"`
}

type composeInput struct {
    Groups []sectionGroup `json:"groups,omitempty"`

    Transports []composeTransport `json:"transports"`
    Policies []json.RawMessage `json:"policies"`
    Final string `json:"final"`
}

func composeParse(data []byte) (map[string]any, error) {
    var input composeInput

    if err := json.Unmarshal(data, &input); err != nil {
        return nil, err
    }

    return composeBuild(input, false)
}

func composeBuild(input composeInput, normalized bool) (map[string]any, error) {
    if len(input.Transports) > 64 ||
        len(input.Policies) > 128 {
        return nil, fmt.Errorf("composition limit exceeded")
    }

    destinations := map[string]bool{"direct": true}
    outbounds := []any{
        map[string]any{
            "type": "direct",
            "tag": "direct",
        },
    }

    endpoints := make([]any, 0)
    var experimental map[string]any

    for _, transport := range input.Transports {
        tag := transport.Tag

        if !routeDestinationValid(tag) || destinations[tag] {
            return nil, fmt.Errorf("invalid or duplicate transport: %s", tag)
        }

        var profile map[string]any
        if err := json.Unmarshal(transport.Config, &profile); err != nil {
            return nil, err
        }

        // Complex profiles must use a dedicated adapter.
        // Never silently discard endpoint or cache configuration.
        for key := range profile {
            switch key {
            case "outbounds", "route", "endpoints", "experimental", "log":
            default:
                return nil, fmt.Errorf(
                    "transport %s requires dedicated adapter: %s",
                    tag, key,
                )
            }
        }

        if raw, exists := profile["route"]; exists {
            route, ok := raw.(map[string]any)
            if !ok {
                return nil, fmt.Errorf("invalid transport route")
            }

            for key, value := range route {
                if key != "final" || value != "proxy" {
                    return nil, fmt.Errorf(
                        "transport %s contains independent routing",
                        tag,
                    )
                }
            }
        }

        var selected map[string]any
        isEndpoint := false

        for _, section := range []string{"outbounds", "endpoints"} {
            raw, exists := profile[section]
            if !exists {
                continue
            }

            items, ok := raw.([]any)
            if !ok {
                return nil, fmt.Errorf("invalid transport section")
            }

            for _, item := range items {
                node, ok := item.(map[string]any)
                if !ok {
                    return nil, fmt.Errorf("invalid transport node")
                }

                switch node["tag"] {
                case "direct":
                    if section != "outbounds" ||
                        node["type"] != "direct" || len(node) != 2 {
                        return nil, fmt.Errorf("unsupported direct node")
                    }
                case "proxy":
                    if selected != nil {
                        return nil, fmt.Errorf("duplicate proxy node")
                    }

                    selected = node
                    isEndpoint = section == "endpoints"
                default:
                    return nil, fmt.Errorf("complex transport graph")
                }
            }
        }

        if selected == nil {
            return nil, fmt.Errorf("missing proxy node: %s", tag)
        }

        kind, ok := selected["type"].(string)
        if !ok {
            return nil, fmt.Errorf("missing transport type")
        }

        switch kind {
        case "wireguard", "warp":
            if !isEndpoint {
                return nil, fmt.Errorf("endpoint required")
            }
        case "masque", "vless", "vmess", "trojan",
             "shadowsocks", "socks", "http", "hysteria2", "tuic":
            if isEndpoint {
                return nil, fmt.Errorf("outbound required")
            }
        default:
            return nil, fmt.Errorf("unsupported transport type: %s", kind)
        }

        if kind == "wireguard" && selected["system"] != false {
            return nil, fmt.Errorf("userspace WireGuard required")
        }

        for _, key := range []string{"outbounds", "default"} {
            if _, exists := selected[key]; exists {
                return nil, fmt.Errorf("dependent transport")
            }
        }

        if detour, exists := selected["detour"]; exists &&
            detour != "direct" {
            return nil, fmt.Errorf("unsupported transport detour")
        }

        if raw, exists := profile["experimental"]; exists {
            if kind != "warp" && kind != "masque" {
                return nil, fmt.Errorf("unsupported experimental config")
            }

            if experimental != nil {
                return nil, fmt.Errorf(
                    "multiple WARP caches require isolated instances",
                )
            }

            exp, ok := raw.(map[string]any)
            if !ok || len(exp) != 1 {
                return nil, fmt.Errorf("invalid experimental config")
            }

            cache, ok := exp["cache_file"].(map[string]any)
            if !ok || cache["enabled"] != true {
                return nil, fmt.Errorf("invalid WARP cache")
            }

            path, ok := cache["path"].(string)
            if !ok || !filepath.IsAbs(path) ||
                filepath.Clean(path) != path {
                return nil, fmt.Errorf("invalid WARP cache path")
            }

            for key := range cache {
                switch key {
                case "enabled", "path",
                     "store_warp_config", "store_masque_config":
                default:
                    return nil, fmt.Errorf("unsupported cache option")
                }
            }

            experimental = exp
        } else if kind == "warp" || kind == "masque" {
            return nil, fmt.Errorf("missing WARP cache")
        }

        selected["tag"] = tag
        destinations[tag] = true

        if isEndpoint {
            endpoints = append(endpoints, selected)
        } else {
            outbounds = append(outbounds, selected)
        }
    }

    groups, err := composeGroups(input.Groups, destinations)
    if err != nil {
        return nil, err
    }

    outbounds = append(outbounds, groups...)

    rules := make([]any, 0)
    ruleSets := make([]any, 0)
    setTags := make(map[string]bool)

    for _, raw := range input.Policies {
        var parsed map[string]any
        var err error

        if normalized {
            err = json.Unmarshal(raw, &parsed)
        } else {
            parsed, err = parseRouteFor(raw, func(tag string) bool { return destinations[tag] })
        }

        if err != nil {
            return nil, err
        }

        encoded, err := json.Marshal(parsed["route"])
        if err != nil {
            return nil, err
        }

        var policy struct {
            Rules []map[string]any `json:"rules"`
            RuleSet []map[string]any `json:"rule_set"`
            Final string `json:"final"`
        }

        if err := json.Unmarshal(encoded, &policy); err != nil {
            return nil, err
        }

        if policy.Final != "" {
            return nil, fmt.Errorf("set final destination in composition")
        }

        for _, set := range policy.RuleSet {
            tag, _ := set["tag"].(string)

            if tag == "" || setTags[tag] {
                return nil, fmt.Errorf("duplicate rule set: %s", tag)
            }

            setTags[tag] = true
            ruleSets = append(ruleSets, set)
        }

        for _, rule := range policy.Rules {
            tag, _ := rule["outbound"].(string)

            if !destinations[tag] {
                return nil, fmt.Errorf("unknown destination: %s", tag)
            }

            rules = append(rules, rule)
        }
    }

    if input.Final == "" {
        input.Final = "direct"
    }

    if !destinations[input.Final] {
        return nil, fmt.Errorf("unknown final destination")
    }

    result := map[string]any{
        "outbounds": outbounds,
        "route": map[string]any{
            "rules": rules,
            "rule_set": ruleSets,
            "final": input.Final,
        },
    }

    if len(endpoints) != 0 {
        result["endpoints"] = endpoints
    }

    if experimental != nil {
        result["experimental"] = experimental
    }

    return result, nil
}
