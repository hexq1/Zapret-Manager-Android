package main

import (
    "encoding/json"
    "fmt"
    "strconv"
)

func sectionsEdit(data []byte, action, id, value string) ([]byte, error) {
    var input sectionsInput

    if err := json.Unmarshal(data, &input); err != nil {
        return nil, err
    }

    if !sectionName(id) && action != "final" {
        return nil, fmt.Errorf("invalid identifier")
    }

    index := -1

    for i, section := range input.Sections {
        if section.ID == id {
            index = i
            break
        }
    }

    switch action {
    case "section-put":
        var section sectionPolicy

        if err := json.Unmarshal([]byte(value), &section); err != nil {
            return nil, err
        }

        section.ID = id

        if !sectionName(section.Source) ||
            !routeDestinationValid(section.Outbound) {
            return nil, fmt.Errorf("invalid section")
        }

        if section.Format != "list" && section.Format != "srs" {
            return nil, fmt.Errorf("invalid list format")
        }

        if index < 0 {
            input.Sections = append(input.Sections, section)
        } else {
            input.Sections[index] = section
        }

    case "section-delete":
        if index < 0 {
            return nil, fmt.Errorf("section not found")
        }

        input.Sections = append(
            input.Sections[:index],
            input.Sections[index+1:]...,
        )

    case "section-enable":
        if index < 0 {
            return nil, fmt.Errorf("section not found")
        }

        switch value {
        case "true":
            input.Sections[index].Enabled = true
        case "false":
            input.Sections[index].Enabled = false
        default:
            return nil, fmt.Errorf("invalid enabled value")
        }

    case "section-outbound":
        if index < 0 || !routeDestinationValid(value) {
            return nil, fmt.Errorf("invalid section destination")
        }

        input.Sections[index].Outbound = value

    case "section-move":
        position, err := strconv.Atoi(value)

        if err != nil || index < 0 ||
            position < 0 || position >= len(input.Sections) {
            return nil, fmt.Errorf("invalid section position")
        }

        item := input.Sections[index]

        if index < position {
            copy(input.Sections[index:position],
                 input.Sections[index+1:position+1])
        } else if index > position {
            copy(input.Sections[position+1:index+1],
                 input.Sections[position:index])
        }

        input.Sections[position] = item

    case "transport-put":
        if id == "direct" || !routeDestinationValid(id) ||
            !sectionName(value) {
            return nil, fmt.Errorf("invalid transport")
        }

        found := false

        for i := range input.Transports {
            if input.Transports[i].Tag == id {
                input.Transports[i].Profile = value
                found = true
                break
            }
        }

        if !found {
            input.Transports = append(
                input.Transports,
                sectionTransport{Tag: id, Profile: value},
            )
        }

    case "group-put":
        var group sectionGroup

        if err := json.Unmarshal([]byte(value), &group); err != nil {
            return nil, err
        }

        group.Tag = id
        found := false

        for i := range input.Groups {
            if input.Groups[i].Tag == id {
                input.Groups[i] = group
                found = true
                break
            }
        }

        if !found {
            input.Groups = append(input.Groups, group)
        }

    case "group-delete":
        if input.Final == id {
            return nil, fmt.Errorf("group is the default route")
        }

        for _, section := range input.Sections {
            if section.Outbound == id {
                return nil, fmt.Errorf("group is referenced by a section")
            }
        }

        found := false

        for i, group := range input.Groups {
            if group.Tag == id {
                input.Groups = append(
                    input.Groups[:i],
                    input.Groups[i+1:]...,
                )
                found = true
                break
            }
        }

        if !found {
            return nil, fmt.Errorf("group not found")
        }

    case "transport-delete":
        for _, group := range input.Groups {
            for _, member := range group.Members {
                if member == id {
                    return nil, fmt.Errorf("transport is referenced by a group")
                }
            }
        }

        if input.Final == id {
            return nil, fmt.Errorf("transport is the default route")
        }

        for _, section := range input.Sections {
            if section.Outbound == id {
                return nil, fmt.Errorf("transport is referenced by a section")
            }
        }

        found := false

        for i, transport := range input.Transports {
            if transport.Tag == id {
                input.Transports = append(
                    input.Transports[:i],
                    input.Transports[i+1:]...,
                )
                found = true
                break
            }
        }

        if !found {
            return nil, fmt.Errorf("transport not found")
        }

    case "final":
        if !routeDestinationValid(value) {
            return nil, fmt.Errorf("invalid final destination")
        }

        input.Final = value

    default:
        return nil, fmt.Errorf("unsupported section action")
    }

    if len(input.Transports) > 64 ||
        len(input.Sections) > 128 {
        return nil, fmt.Errorf("section limit exceeded")
    }

    return json.MarshalIndent(input, "", "  ")
}
