package main

import (
    "encoding/json"
    "fmt"
    "os"
    "strings"
    "path/filepath"
)

type sectionTransport struct {
    Tag string `json:"tag"`
    Profile string `json:"profile"`
}

type sectionPolicy struct {
    ID string `json:"id"`
    Enabled bool `json:"enabled"`
    Format string `json:"format"`
    Outbound string `json:"outbound"`
    Source string `json:"source"`
}

type sectionsInput struct {
    Groups []sectionGroup `json:"groups,omitempty"`

    Transports []sectionTransport `json:"transports"`
    Sections []sectionPolicy `json:"sections"`
    Final string `json:"final"`
}

func sectionName(name string) bool {
    if len(name) == 0 || len(name) > 48 {
        return false
    }

    for _, c := range name {
        if !(c >= 'a' && c <= 'z' ||
             c >= 'A' && c <= 'Z' ||
             c >= '0' && c <= '9' ||
             c == '-' || c == '_') {
            return false
        }
    }

    return true
}

func sectionRead(root, name, suffix string) ([]byte, error) {
    if !sectionName(name) {
        return nil, fmt.Errorf("invalid section source name")
    }

    path := filepath.Join(root, name + suffix)

    info, err := os.Lstat(path)
    if err != nil {
        return nil, err
    }

    if !info.Mode().IsRegular() || info.Size() > maxInput {
        return nil, fmt.Errorf("invalid section source")
    }

    data, err := os.ReadFile(path)
    if err != nil {
        return nil, err
    }

    if len(data) > maxInput {
        return nil, fmt.Errorf("section source too large")
    }

    return data, nil
}

func sectionsParse(data []byte, root string) (map[string]any, error) {
    var input sectionsInput

    if err := json.Unmarshal(data, &input); err != nil {
        return nil, err
    }

    if len(input.Transports) > 64 ||
        len(input.Sections) > 128 {
        return nil, fmt.Errorf("section limit exceeded")
    }

    composition := composeInput{
        Groups: input.Groups,

        Final: input.Final,
    }

    for _, transport := range input.Transports {
        if transport.Profile == "ns_byetube_local" ||
            strings.HasPrefix(transport.Profile, "ns_mixomo_") {

            profile, err := sectionLocalProfile(
                transport.Profile,
            )

            if err != nil {
                return nil, err
            }

            composition.Transports = append(
                composition.Transports,
                composeTransport{
                    Tag: transport.Tag,
                    Config: json.RawMessage(profile),
                },
            )

            continue
        }

        profile, err := sectionRead(
            filepath.Join(root, "profiles"),
            transport.Profile,
            ".json",
        )

        if err != nil {
            return nil, err
        }

        composition.Transports = append(
            composition.Transports,
            composeTransport{
                Tag: transport.Tag,
                Config: json.RawMessage(profile),
            },
        )
    }

    seen := make(map[string]bool)

    for _, section := range input.Sections {
        if !sectionName(section.ID) || seen[section.ID] {
            return nil, fmt.Errorf("invalid or duplicate section")
        }

        seen[section.ID] = true

        if !section.Enabled {
            continue
        }

        if !routeDestinationValid(section.Outbound) {
            return nil, fmt.Errorf("invalid section destination")
        }

        var policy map[string]any

        switch section.Format {
        case "list":
            source, err := sectionRead(
                filepath.Join(root, "section-lists"),
                section.Source,
                ".txt",
            )

            if err != nil {
                return nil, err
            }

            policy, err = sectionDomainList(
                source,
                section.Outbound,
            )

            if err != nil {
                return nil, err
            }

        case "srs":
            if !sectionName(section.Source) {
                return nil, fmt.Errorf("invalid rule set name")
            }

            path := filepath.Join(
                root,
                "section-lists",
                section.Source + ".srs",
            )

            info, err := os.Lstat(path)

            if err != nil || !info.Mode().IsRegular() {
                return nil, fmt.Errorf("missing rule set")
            }

            tag := "section-" + section.ID

            policy = map[string]any{
                "route": map[string]any{
                    "rules": []any{
                        map[string]any{
                            "rule_set": []string{tag},
                            "outbound": section.Outbound,
                        },
                    },
                    "rule_set": []any{
                        map[string]any{
                            "type": "local",
                            "tag": tag,
                            "format": "binary",
                            "path": path,
                        },
                    },
                },
            }

        default:
            return nil, fmt.Errorf("unsupported section format")
        }

        // Imported lists already contain normalized sing-box rules.
        encoded, err := json.Marshal(policy)
        if err != nil {
            return nil, err
        }

        composition.Policies = append(
            composition.Policies,
            json.RawMessage(encoded),
        )
    }

    return composeBuild(composition, true)
}
