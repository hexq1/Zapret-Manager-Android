package main

import (
    "fmt"
    "net/url"
    "time"
)

type sectionGroup struct {
    Tag string `json:"tag"`
    Mode string `json:"mode"`
    Members []string `json:"members"`
    Default string `json:"default,omitempty"`
    URL string `json:"url,omitempty"`
    Interval string `json:"interval,omitempty"`
    Tolerance int `json:"tolerance,omitempty"`
}

func composeGroups(
    groups []sectionGroup,
    destinations map[string]bool,
) ([]any, error) {
    if len(groups) > 32 {
        return nil, fmt.Errorf("group limit exceeded")
    }

    result := make([]any, 0, len(groups))
    available := make(map[string]bool)

    for tag := range destinations {
        available[tag] = true
    }

    for _, group := range groups {
        if !routeDestinationValid(group.Tag) ||
            destinations[group.Tag] {
            return nil, fmt.Errorf("invalid group tag")
        }

        if len(group.Members) == 0 ||
            len(group.Members) > 32 {
            return nil, fmt.Errorf("invalid group size")
        }

        seen := make(map[string]bool)

        for _, member := range group.Members {
            if !available[member] || seen[member] {
                return nil, fmt.Errorf(
                    "invalid group member: %s", member,
                )
            }

            // Do not silently fall back to direct.
            if member == "direct" {
                return nil, fmt.Errorf(
                    "direct fallback is not permitted",
                )
            }

            seen[member] = true
        }

        node := map[string]any{
            "tag": group.Tag,
            "outbounds": group.Members,
        }

        switch group.Mode {
        case "manual":
            node["type"] = "selector"

            if group.Default != "" {
                if !seen[group.Default] {
                    return nil, fmt.Errorf("invalid default member")
                }

                node["default"] = group.Default
            }

        case "auto":
            node["type"] = "urltest"

            if group.URL == "" {
                group.URL = "https://www.gstatic.com/generate_204"
            }

            parsed, err := url.Parse(group.URL)

            if err != nil || parsed.Scheme != "https" ||
                parsed.Hostname() == "" || parsed.User != nil {
                return nil, fmt.Errorf("invalid probe URL")
            }

            if group.Interval == "" {
                group.Interval = "5m"
            }

            interval, err := time.ParseDuration(group.Interval)

            if err != nil || interval < time.Minute ||
                interval > 24*time.Hour {
                return nil, fmt.Errorf("invalid probe interval")
            }

            if group.Tolerance == 0 {
                group.Tolerance = 100
            }

            if group.Tolerance < 0 || group.Tolerance > 5000 {
                return nil, fmt.Errorf("invalid tolerance")
            }

            node["url"] = group.URL
            node["interval"] = group.Interval
            node["tolerance"] = group.Tolerance

        default:
            return nil, fmt.Errorf("unsupported group mode")
        }

        node["interrupt_exist_connections"] = false

        destinations[group.Tag] = true
        result = append(result, node)
    }

    return result, nil
}
