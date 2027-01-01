package main

import (
    "encoding/json"
    "fmt"
    "os"
    "strconv"
    "strings"
)

func sectionLocalProfile(profile string) ([]byte, error) {
    var port int
    var err error

    switch {
    case profile == "ns_byetube_local":
        port, err = strconv.Atoi(os.Getenv("ZM_BYETUBE_PORT"))

    case strings.HasPrefix(profile, "ns_mixomo_"):
        name := strings.TrimPrefix(profile, "ns_mixomo_")

        if !sectionName(name) {
            return nil, fmt.Errorf("invalid Mixomo profile")
        }

        selected := os.Getenv("ZM_MIXOMO_PROFILE")

        if selected != "" && selected != name {
            return nil, fmt.Errorf("multiple Mixomo profiles")
        }

        port, err = strconv.Atoi(os.Getenv("ZM_MIXOMO_PORT"))

    default:
        return nil, fmt.Errorf("unknown local transport")
    }

    // Placeholder ports are permitted only during
    // offline configuration validation.
    if os.Getenv("ZM_LOCAL_VALIDATE") == "1" {
        if profile != "ns_byetube_local" {
            name := strings.TrimPrefix(profile, "ns_mixomo_")

            if !sectionName(name) || len(name) > 32 {
                return nil, fmt.Errorf("invalid Mixomo profile")
            }
        }

        if profile == "ns_byetube_local" {
            port = 17530
        } else {
            port = 17531
        }

        err = nil
    }

    if err != nil || port < 15000 || port > 19999 {
        return nil, fmt.Errorf("local transport is not ready")
    }

    return json.Marshal(map[string]any{
        "outbounds": []any{
            map[string]any{
                "type": "socks",
                "tag": "proxy",
                "server": "127.0.0.1",
                "server_port": port,
                "version": "5",
            },
            map[string]any{
                "type": "direct",
                "tag": "direct",
            },
        },
        "route": map[string]any{
            "final": "proxy",
        },
    })
}

func sectionsLocalRequirements(data []byte) ([]byte, error) {
    var input sectionsInput

    if err := json.Unmarshal(data, &input); err != nil {
        return nil, err
    }

    byetube := false
    mixomo := ""

    for _, transport := range input.Transports {
        profile := transport.Profile

        if profile == "ns_byetube_local" {
            byetube = true
        }

        if strings.HasPrefix(profile, "ns_mixomo_") {
            name := strings.TrimPrefix(profile, "ns_mixomo_")

            if !sectionName(name) || len(name) > 32 {
                return nil, fmt.Errorf("invalid Mixomo profile")
            }

            if mixomo != "" && mixomo != name {
                return nil, fmt.Errorf("one Mixomo instance supported")
            }

            mixomo = name
        }
    }

    result := ""

    if byetube {
        result += "byetube\n"
    }

    if mixomo != "" {
        result += "mixomo " + mixomo + "\n"
    }

    return []byte(result), nil
}
