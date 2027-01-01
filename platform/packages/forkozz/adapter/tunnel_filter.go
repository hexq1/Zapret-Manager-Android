package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Zapret can see the same ClientHello twice, first on the TUN leg and
// then on the physical interface. Keep its processing for direct egress.
// Never skip an OEM rule or modify the other package's chain.
func beforeZapret(list string) (int, error) {
	pos, found := 0, 0
	for _, line := range strings.Split(list, "\n") {
		if !strings.HasPrefix(line, "-A OUTPUT ") {
			continue
		}
		pos++
		if strings.HasSuffix(line, " -j ZM_PKG_Z1") && strings.Contains(line, "zm-owner:") {
			found = pos
		}
	}
	if found != 0 && found != pos {
		return 0, fmt.Errorf("После Zapret обнаружены дополнительные правила mangle OUTPUT")
	}
	return found, nil
}

func filterRule(binary string, remove bool) error {
	cmd := func(args ...string) (string, error) {
		b, e := exec.Command("/system/bin/"+binary, append([]string{"-w", "2", "-t", "mangle"}, args...)...).Output()
		if e != nil {
			return "", fmt.Errorf("Не удалось проверить или применить правило Forkozz (%s)", binary)
		}
		return string(b), nil
	}
	list, err := cmd("-S", "OUTPUT")
	if err != nil {
		return err
	}
	const owner = "zm-forkozz:inner-tls"
	match := []string{"-o", tunName, "-p", "tcp", "--dport", "443", "-m", "comment", "--comment", owner, "-j", "RETURN"}
	present := strings.Contains(list, owner)
	if remove {
		if present {
			_, err = cmd(append([]string{"-D", "OUTPUT"}, match...)...)
		}
		return err
	}
	if present {
		return nil
	}
	pos, err := beforeZapret(list)
	if err != nil || pos == 0 {
		return err
	}
	_, err = cmd(append([]string{"-I", "OUTPUT", strconv.Itoa(pos)}, match...)...)
	return err
}

func tunnelFilters(remove bool) error {
	for _, binary := range []string{"iptables", "ip6tables"} {
		if err := filterRule(binary, remove); err != nil {
			return err
		}
	}
	return nil
}
