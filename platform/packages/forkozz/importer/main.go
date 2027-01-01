package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const maxInput = 1 << 20

func fail() {
	fmt.Fprintln(os.Stderr, "Invalid or unsupported server link")
	os.Exit(1)
}

func decode64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if v, err := enc.DecodeString(s); err == nil {
			return v, nil
		}
	}
	return nil, errors.New("invalid base64")
}

func stringField(v map[string]any, key string) string {
	if s, ok := v[key].(string); ok {
		return s
	}
	return ""
}

func server(u *url.URL) (map[string]any, error) {
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || host == "" {
		return nil, errors.New("invalid server")
	}
	if ip := net.ParseIP(host); ip == nil && (len(host) > 253 || strings.ContainsAny(host, " /\\@")) {
		return nil, errors.New("invalid host")
	}
	return map[string]any{"server": host, "server_port": port}, nil
}

func query(u *url.URL, allowed ...string) (url.Values, error) {
	q := u.Query()
	known := make(map[string]bool)
	for _, key := range allowed {
		known[key] = true
	}
	for key, values := range q {
		if !known[key] || len(values) != 1 {
			return nil, errors.New("unsupported option")
		}
	}
	return q, nil
}

func commonTransport(o map[string]any, q url.Values) error {
	security := q.Get("security")
	if security == "" && q.Get("sni") != "" {
		security = "tls"
	}
	switch security {
	case "", "none":
		if q.Get("pbk") != "" || q.Get("sid") != "" || q.Get("fp") != "" || q.Get("alpn") != "" {
			return errors.New("unexpected TLS options")
		}
	case "tls", "reality":
		if security == "tls" && (q.Get("pbk") != "" || q.Get("sid") != "") {
			return errors.New("unexpected reality options")
		}
		tls := map[string]any{"enabled": true}
		if s := q.Get("sni"); s != "" {
			tls["server_name"] = s
		}
		if s := q.Get("alpn"); s != "" {
			tls["alpn"] = strings.Split(s, ",")
		}
		if security == "reality" {
			if q.Get("pbk") == "" {
				return errors.New("missing reality key")
			}
			tls["reality"] = map[string]any{"enabled": true, "public_key": q.Get("pbk"), "short_id": q.Get("sid")}
		}
		if s := q.Get("fp"); s != "" {
			tls["utls"] = map[string]any{"enabled": true, "fingerprint": s}
		}
		o["tls"] = tls
	default:
		return errors.New("unsupported security")
	}
	switch q.Get("type") {
	case "", "tcp":
		if q.Get("host") != "" || q.Get("path") != "" || q.Get("serviceName") != "" {
			return errors.New("unexpected transport options")
		}
	case "ws":
		if q.Get("serviceName") != "" {
			return errors.New("unexpected grpc option")
		}
		ws := map[string]any{"type": "ws"}
		if s := q.Get("path"); s != "" {
			ws["path"] = s
		}
		if s := q.Get("host"); s != "" {
			ws["headers"] = map[string]string{"Host": s}
		}
		o["transport"] = ws
	case "grpc":
		if q.Get("host") != "" || q.Get("path") != "" {
			return errors.New("unexpected ws option")
		}
		o["transport"] = map[string]any{"type": "grpc", "service_name": q.Get("serviceName")}
	default:
		return errors.New("unsupported transport")
	}
	return nil
}

func quicTLS(q url.Values) (map[string]any, error) {
	tls := map[string]any{"enabled": true}
	if s := q.Get("sni"); s != "" {
		tls["server_name"] = s
	}
	if s := q.Get("alpn"); s != "" {
		tls["alpn"] = strings.Split(s, ",")
	}
	switch q.Get("insecure") {
	case "", "0", "false":
	case "1", "true":
		tls["insecure"] = true
	default:
		return nil, errors.New("invalid insecure")
	}
	return tls, nil
}

func convert(raw string) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return nil, errors.New("invalid URL")
	}
	if u.Scheme == "ss" && u.User == nil {
		encoded := strings.TrimPrefix(raw, "ss://")
		encoded, _, _ = strings.Cut(encoded, "#")
		if strings.Contains(encoded, "?") {
			return nil, errors.New("unsupported option")
		}
		decoded, err := decode64(encoded)
		if err != nil {
			return nil, err
		}
		at := strings.LastIndexByte(string(decoded), '@')
		if at < 0 {
			return nil, errors.New("invalid shadowsocks")
		}
		method, secret, ok := strings.Cut(string(decoded[:at]), ":")
		if !ok || method == "" || secret == "" {
			return nil, errors.New("invalid shadowsocks")
		}
		u = &url.URL{Scheme: "ss", Host: string(decoded[at+1:]), User: url.UserPassword(method, secret)}
	}
	if u.Scheme == "vmess" {
		encoded, _, _ := strings.Cut(strings.TrimPrefix(raw, "vmess://"), "#")
		payload, err := decode64(encoded)
		if err != nil {
			return nil, err
		}
		var v map[string]any
		if json.Unmarshal(payload, &v) != nil {
			return nil, errors.New("invalid vmess")
		}
		allowed := map[string]bool{"v": true, "ps": true, "add": true, "port": true, "id": true, "aid": true, "net": true, "host": true, "path": true, "tls": true, "sni": true, "scy": true, "type": true}
		for key, value := range v {
			if !allowed[key] && value != nil && value != "" {
				return nil, errors.New("unsupported vmess option")
			}
		}
		if kind := stringField(v, "type"); kind != "" && kind != "none" {
			return nil, errors.New("unsupported vmess type")
		}
		port, err := strconv.Atoi(fmt.Sprint(v["port"]))
		if err != nil || port < 1 || port > 65535 || stringField(v, "add") == "" || stringField(v, "id") == "" {
			return nil, errors.New("invalid vmess")
		}
		security := stringField(v, "scy")
		if security == "" {
			security = "auto"
		}
		o := map[string]any{"type": "vmess", "tag": "proxy", "server": stringField(v, "add"), "server_port": port, "uuid": stringField(v, "id"), "security": security}
		if aid := fmt.Sprint(v["aid"]); aid != "<nil>" && aid != "0" {
			return nil, errors.New("unsupported alterId")
		}
		if stringField(v, "tls") == "tls" {
			o["tls"] = map[string]any{"enabled": true, "server_name": stringField(v, "sni")}
		} else if stringField(v, "tls") != "" {
			return nil, errors.New("unsupported tls")
		}
		switch stringField(v, "net") {
		case "", "tcp":
			if stringField(v, "host") != "" || stringField(v, "path") != "" {
				return nil, errors.New("unexpected vmess transport options")
			}
		case "ws":
			ws := map[string]any{"type": "ws", "path": stringField(v, "path")}
			if host := stringField(v, "host"); host != "" {
				ws["headers"] = map[string]string{"Host": host}
			}
			o["transport"] = ws
		default:
			return nil, errors.New("unsupported vmess network")
		}
		return o, nil
	}
	o, err := server(u)
	if err != nil {
		return nil, err
	}
	o["tag"] = "proxy"
	credential := ""
	password := ""
	hasPassword := false
	if u.User != nil {
		credential = u.User.Username()
		password, hasPassword = u.User.Password()
	}
	switch u.Scheme {
	case "vless":
		q, err := query(u, "security", "sni", "alpn", "pbk", "sid", "fp", "type", "host", "path", "serviceName", "flow", "encryption")
		if err != nil || credential == "" || hasPassword || q.Get("encryption") != "" && q.Get("encryption") != "none" {
			return nil, errors.New("invalid vless")
		}
		o["type"] = "vless"
		o["uuid"] = credential
		if q.Get("flow") != "" {
			o["flow"] = q.Get("flow")
		}
		if err := commonTransport(o, q); err != nil {
			return nil, err
		}
	case "trojan":
		q, err := query(u, "security", "sni", "alpn", "fp", "type", "host", "path", "serviceName")
		if err != nil || credential == "" || hasPassword {
			return nil, errors.New("invalid trojan")
		}
		o["type"] = "trojan"
		o["password"] = credential
		if q.Get("security") == "" {
			q.Set("security", "tls")
		}
		if err := commonTransport(o, q); err != nil {
			return nil, err
		}
	case "ss":
		if _, err := query(u); err != nil {
			return nil, err
		}
		userinfo := credential
		if hasPassword {
			userinfo += ":" + password
		} else {
			decoded, err := decode64(credential)
			if err != nil {
				return nil, err
			}
			userinfo = string(decoded)
		}
		method, secret, ok := strings.Cut(userinfo, ":")
		if !ok || method == "" || secret == "" {
			return nil, errors.New("invalid shadowsocks")
		}
		o["type"] = "shadowsocks"
		o["method"] = method
		o["password"] = secret
	case "socks5", "socks", "socks4", "socks4a":
		if _, err := query(u); err != nil {
			return nil, errors.New("invalid socks")
		}
		o["type"] = "socks"
		o["version"] = "5"
		if u.Scheme == "socks4" || u.Scheme == "socks4a" {
			o["version"] = "4"
		}
		if credential != "" {
			o["username"] = credential
		}
		if hasPassword {
			o["password"] = password
		}
	case "http", "https":
		if _, err := query(u); err != nil {
			return nil, errors.New("invalid http proxy")
		}
		o["type"] = "http"
		if credential != "" {
			o["username"] = credential
		}
		if hasPassword {
			o["password"] = password
		}
		if u.Scheme == "https" {
			o["tls"] = map[string]any{"enabled": true}
		}
	case "hysteria2", "hy2":
		q, err := query(u, "sni", "alpn", "insecure", "obfs", "obfs-password", "upmbps", "downmbps")
		if err != nil || credential == "" || hasPassword {
			return nil, errors.New("invalid hysteria2")
		}
		o["type"] = "hysteria2"
		o["password"] = credential
		tls, err := quicTLS(q)
		if err != nil {
			return nil, err
		}
		o["tls"] = tls
		if q.Get("obfs") != "" {
			if q.Get("obfs") != "salamander" || q.Get("obfs-password") == "" {
				return nil, errors.New("unsupported obfs")
			}
			o["obfs"] = map[string]any{"type": "salamander", "password": q.Get("obfs-password")}
		} else if q.Get("obfs-password") != "" {
			return nil, errors.New("orphan obfs password")
		}
		for _, key := range []string{"upmbps", "downmbps"} {
			if s := q.Get(key); s != "" {
				n, err := strconv.Atoi(s)
				if err != nil || n < 0 {
					return nil, errors.New("invalid bandwidth")
				}
				if key == "upmbps" {
					o["up_mbps"] = n
				} else {
					o["down_mbps"] = n
				}
			}
		}
	case "tuic":
		q, err := query(u, "sni", "alpn", "insecure", "congestion_control", "udp_relay_mode")
		if err != nil || credential == "" || !hasPassword || password == "" {
			return nil, errors.New("invalid tuic")
		}
		o["type"] = "tuic"
		o["uuid"] = credential
		o["password"] = password
		tls, err := quicTLS(q)
		if err != nil {
			return nil, err
		}
		o["tls"] = tls
		if s := q.Get("congestion_control"); s != "" {
			o["congestion_control"] = s
		}
		if s := q.Get("udp_relay_mode"); s != "" {
			o["udp_relay_mode"] = s
		}
	default:
		return nil, errors.New("unsupported protocol")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("unsupported path")
	}
	return o, nil
}

func main() {
	input := flag.String("input", "", "input file")
	output := flag.String("output", "", "output file")
	index := flag.Int("index", 0, "one-based server index")
	format := flag.String("format", "uri", "uri or wg")
	cachePath := flag.String("cache-path", "", "private WARP cache path")
	outbound := flag.String("outbound", "", "route list outbound")
	port := flag.Int("port", 0, "local Mihomo mixed port")
	serviceID := flag.String("id", "", "catalog service ID")
	ruleSetPath := flag.String("rule-set-path", "", "local rule-set path")
    profileRoot := flag.String("profile-root", "", "private profile directory")
    editAction := flag.String("edit-action", "", "section edit action")
    editValue := flag.String("edit-value", "", "section edit value")
	flag.Parse()
	if *input == "" || *output == "" || *index < 1 || flag.NArg() != 0 || (*format != "uri" && *format != "wg" && *format != "warp-wg" && *format != "warp-masque" && *format != "route" && *format != "list" && *format != "mihomo" && *format != "mihomo-wg" && *format != "steer-list" && *format != "steer-entry" && *format != "steer-route" && *format != "compose" && *format != "sections" && *format != "sections-edit" && *format != "sections-local") {
		fail()
	}
	info, err := os.Lstat(*input)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxInput {
		fail()
	}
	if existing, err := os.Lstat(*output); err == nil && !existing.Mode().IsRegular() {
		fail()
	}
	data, err := os.ReadFile(*input)
	if err != nil || len(data) > maxInput {
		fail()
	}
	if *format == "steer-list" || *format == "steer-entry" || *format == "steer-route" {
		if *index != 1 {
			fail()
		}
		catalog, err := steerCatalogParse(data)
		if err != nil {
			fail()
		}
		var encoded []byte
		switch *format {
		case "steer-list":
			encoded, err = steerCatalogList(catalog)
		case "steer-entry":
			entry, ok := catalog[*serviceID]
			if !ok {
				fail()
			}
			encoded = []byte(entry.URL + "\n")
		case "steer-route":
			entry, ok := catalog[*serviceID]
			if !ok {
				fail()
			}
			encoded, err = steerCatalogRoute(entry, *ruleSetPath, *outbound)
		}
		if err != nil || os.WriteFile(*output, encoded, 0600) != nil {
			fail()
		}
		return
	}
	if *format == "mihomo" {
		if *index != 1 || *port < 1024 || *port > 65535 {
			fail()
		}
		config, err := mihomoPrepare(data, *port)
		if err != nil || os.WriteFile(*output, config, 0600) != nil {
			fail()
		}
		return
	}
	if *format == "mihomo-wg" {
		if *index != 1 {
			fail()
		}
		config, err := mihomoWG(data)
		if err != nil || os.WriteFile(*output, config, 0600) != nil {
			fail()
		}
		return
	}
	if *format == "wg" {
		if *index != 1 {
			fail()
		}
		config, err := wgParse(data)
		if err != nil {
			fail()
		}
		encoded, err := json.Marshal(config)
		if err != nil || os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
			fail()
		}
		return
	}
	if *format == "warp-wg" || *format == "warp-masque" {
		if *index != 1 {
			fail()
		}
		config, err := warpParse(data, *format, *cachePath)
		if err != nil {
			fail()
		}
		encoded, err := json.Marshal(config)
		if err != nil || os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
			fail()
		}
		return
	}
    if *format == "sections-local" {
        if *index != 1 {
            fail()
        }

        result, err := sectionsLocalRequirements(data)
        if err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        if os.WriteFile(*output, result, 0600) != nil {
            fail()
        }

        return
    }

    if *format == "sections-edit" {
        if *index != 1 {
            fail()
        }

        encoded, err := sectionsEdit(
            data, *editAction, *serviceID, *editValue,
        )

        if err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        if os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
            fail()
        }

        return
    }

    if *format == "sections" {
        if *index != 1 || *profileRoot == "" {
            fail()
        }

        config, err := sectionsParse(data, *profileRoot)
        if err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        encoded, err := json.Marshal(config)
        if err != nil ||
            os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
            fail()
        }

        return
    }

    if *format == "compose" {
        if *index != 1 {
            fail()
        }

        config, err := composeParse(data)
        if err != nil {
            fmt.Fprintln(os.Stderr, err)
            os.Exit(1)
        }

        encoded, err := json.Marshal(config)
        if err != nil ||
            os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
            fail()
        }

        return
    }

	if *format == "route" {
		if *index != 1 {
			fail()
		}
		config, err := routeParse(data)
		if err != nil {
			fail()
		}
		encoded, err := json.Marshal(config)
		if err != nil || os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
			fail()
		}
		return
	}
	if *format == "list" {
		if *index != 1 {
			fail()
		}
		config, err := domainListParse(data, *outbound)
		if err != nil {
			fail()
		}
		encoded, err := json.Marshal(config)
		if err != nil || os.WriteFile(*output, append(encoded, '\n'), 0600) != nil {
			fail()
		}
		return
	}
	lines := strings.Fields(string(data))
	if len(lines) == 1 && !strings.Contains(lines[0], "://") {
		decoded, err := decode64(lines[0])
		if err != nil || len(decoded) > maxInput {
			fail()
		}
		lines = strings.Fields(string(decoded))
	}
	if *index > len(lines) {
		fail()
	}
	o, err := convert(lines[*index-1])
	if err != nil {
		fail()
	}
	config, err := json.Marshal(map[string]any{"outbounds": []any{o, map[string]any{"type": "direct", "tag": "direct"}}, "route": map[string]any{"final": "proxy"}})
	if err != nil {
		fail()
	}
	if err := os.WriteFile(*output, append(config, '\n'), 0600); err != nil {
		fail()
	}
}
