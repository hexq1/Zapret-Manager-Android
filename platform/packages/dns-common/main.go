// Adapt provider settings to the standalone DNSCrypt manager without
// exposing submitted stamps through argv, status or config RPCs.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/ameshkov/dnsstamps"
)

var tool string // fixed at build time
type result map[string]any

func fail(message string) result { return result{"error": message} }
func run(verb, stamp string) int {
	cmd := exec.Command("sh", "resources/engine.sh", verb)
	cmd.Stdin = strings.NewReader(stamp + "\n")
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		return 1
	}
	return 0
}

func decode(value string) (dnsstamps.ServerStamp, bool) {
	if !strings.HasPrefix(value, "sdns://") || len(value) > 4103 {
		return dnsstamps.ServerStamp{}, false
	}
	s, err := dnsstamps.NewServerStampFromString(value)
	if err != nil || s.ProviderName == "" || strings.ContainsAny(s.ProviderName, "\r\n\x00") {
		return s, false
	}
	if _, err := netip.ParseAddrPort(s.ServerAddrStr); err != nil {
		return s, false
	}
	switch s.Proto {
	case dnsstamps.StampProtoTypeDNSCrypt:
		return s, tool == "dnscrypt" && len(s.ServerPk) == 32
	case dnsstamps.StampProtoTypeDoH:
		return s, strings.HasPrefix(s.Path, "/")
	}
	return s, false
}

func provider(id, addr string) string {
	var providers map[string]string
	b, e := os.ReadFile("resources/providers.json")
	if e != nil || json.Unmarshal(b, &providers) != nil {
		return ""
	}
	u, e := url.Parse(providers[id])
	ip, e2 := netip.ParseAddr(addr)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || e2 != nil || !ip.IsGlobalUnicast() || ip.Zone() != "" {
		return ""
	}
	stamp := dnsstamps.ServerStamp{Proto: dnsstamps.StampProtoTypeDoH, ServerAddrStr: net.JoinHostPort(ip.String(), "443"), ProviderName: u.Hostname(), Path: u.RequestURI()}
	return stamp.String()
}
func rpc() result {
	var q struct{ Args []string }
	if len(os.Args) != 3 || json.NewDecoder(os.Stdin).Decode(&q) != nil {
		return fail("Неверный запрос")
	}
	switch os.Args[2] {
	case "profile", "profile_save", "profile_rollback":
		return profileRPC(os.Args[2], q.Args)
	case "catalog":
		return catalogRPC(q.Args)
	case "probe":
		if len(q.Args) != 0 {
			return fail("Неверный запрос")
		}
		return checkListeners()
	case "save":
		var value string
		if tool == "doh" && len(q.Args) == 2 {
			value = provider(q.Args[0], q.Args[1])
		}
		if tool == "dnscrypt" && len(q.Args) == 1 {
			value = strings.TrimSpace(q.Args[0])
		}
		if _, ok := decode(value); !ok {
			return fail("Проверьте сервер, протокол и IP-адрес")
		}
		if run("save", value) != 0 {
			return fail("Не удалось сохранить. Для правки остановите пакет.")
		}
	case "config":
	default:
		return fail("Неизвестный запрос")
	}
	b, e := os.ReadFile(filepath.Join(os.Getenv("ZM_DATA"), "config/dnscrypt/config.toml"))
	if os.IsNotExist(e) {
		return result{"configured": false}
	}
	if e == nil {
		if p, ok := profileMetadata(b); ok {
			return result{"configured": true, "protocol": "Каталог DNSCrypt", "profile": p}
		}
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "stamp = '") {
				continue
			}
			value := strings.TrimSuffix(strings.TrimPrefix(line, "stamp = '"), "'")
			if s, ok := decode(value); ok {
				out := result{"configured": true, "protocol": s.Proto.String()}
				if tool == "doh" {
					ip, _, _ := net.SplitHostPort(s.ServerAddrStr)
					out["ip"] = ip
					out["url"] = "https://" + s.ProviderName + s.Path
				}
				return out
			}
		}
	}
	return fail("Не удалось прочитать параметры")
}

func main() {
	syscall.Umask(0077)
	if len(os.Args) < 2 || !filepath.IsAbs(os.Getenv("ZM_DATA")) {
		os.Exit(2)
	}
	switch os.Args[1] {
	case "rpc":
		json.NewEncoder(os.Stdout).Encode(rpc())
	case "start", "stop", "status":
		code := run(os.Args[1], "")
		if os.Args[1] == "start" && code != 0 {
			fmt.Fprintln(os.Stderr, "Проверьте параметры локального DNS и доступность порта")
		}
		os.Exit(code)
	default:
		os.Exit(2)
	}
}
