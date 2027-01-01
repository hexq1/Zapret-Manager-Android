package transport

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"zm/procowner"
)

type natPlan struct {
	Schema     int
	Chain, Tag string
	Owner      workerReady
	UIDs       []int
	ProxyUID   int
	Rules      [][]string
	Hook       []string
}
type natCommand func(context.Context, string, []string, string) (string, error)

func nativeNAT(ctx context.Context, binary string, args []string, input string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, binary, args...)
	c.Stdin = strings.NewReader(input)
	raw, e := c.CombinedOutput()
	return string(raw), e
}
func prepareNAT(p policy, owner workerReady) (natPlan, error) {
	if !owner.Address.Addr().Is4() || !owner.Address.Addr().IsLoopback() || len(p.selected) == 0 || len(p.selected) > 64 {
		return natPlan{}, denied
	}
	token := strings.ToLower(rand.Text()[:12])
	n := natPlan{Schema: 1, ProxyUID: p.proxyUID, Chain: "ZM_TG_" + token, Tag: "zm-tgws-" + token, Owner: owner}
	n.Rules = append(n.Rules, []string{"-m", "owner", "--uid-owner", strconv.Itoa(p.proxyUID), "-m", "comment", "--comment", n.Tag, "-j", "RETURN"})
	ids := []int{}
	for uid := range p.selected {
		if uid < 10000 || uid > 19999 || uid == p.proxyUID {
			return natPlan{}, denied
		}
		ids = append(ids, uid)
	}
	sort.Ints(ids)
	n.UIDs = ids
	for _, uid := range ids {
		for _, prefix := range telegramNetworks() {
			if !prefix.Addr().Is4() {
				continue
			}
			n.Rules = append(n.Rules, []string{"-d", prefix.String(), "-p", "tcp", "-m", "owner", "--uid-owner", strconv.Itoa(uid), "-m", "multiport", "--dports", "80,443,5222", "-m", "comment", "--comment", n.Tag, "-j", "REDIRECT", "--to-ports", strconv.Itoa(int(owner.Address.Port()))})
		}
	}
	n.Hook = []string{"-p", "tcp", "-m", "comment", "--comment", n.Tag, "-j", n.Chain}
	return n, nil
}
func (n natPlan) script(remove bool) string {
	var b strings.Builder
	b.WriteString("*nat\n")
	if remove {
		fmt.Fprintf(&b, "-D OUTPUT %s\n-F %s\n-X %s\n", strings.Join(n.Hook, " "), n.Chain, n.Chain)
	} else {
		fmt.Fprintf(&b, ":%s - [0:0]\n", n.Chain)
		for _, rule := range n.Rules {
			fmt.Fprintf(&b, "-A %s %s\n", n.Chain, strings.Join(rule, " "))
		}
		fmt.Fprintf(&b, "-A OUTPUT %s\n", strings.Join(n.Hook, " "))
	}
	b.WriteString("COMMIT\n")
	return b.String()
}
func saveNAT(root *os.Root, n natPlan) error {
	raw, e := json.Marshal(n)
	if e != nil {
		return e
	}
	if e := root.Remove("nat.next"); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	file, e := root.OpenFile("nat.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer root.Remove("nat.next")
	_, e = file.Write(raw)
	if e == nil {
		e = file.Sync()
	}
	e = errors.Join(e, file.Close())
	if e != nil {
		return e
	}
	if e = root.Rename("nat.next", "nat.json"); e != nil {
		return e
	}
	dir, e := root.Open(".")
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func (n natPlan) remove(ctx context.Context, run natCommand) error {
	raw, e := run(ctx, "/system/bin/iptables", []string{"-w", "2", "-t", "nat", "-S", n.Chain}, "")
	if e != nil {
		// Only an explicit missing-chain response proves cleanup already completed.
		if strings.Contains(raw, "No chain/target/match by that name") || strings.Contains(raw, "does not exist") {
			return nil
		}
		return denied
	}
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != len(n.Rules)+1 {
		return denied
	}
	for _, rule := range n.Rules {
		if _, e = run(ctx, "/system/bin/iptables", append([]string{"-w", "2", "-t", "nat", "-C", n.Chain}, rule...), ""); e != nil {
			return denied
		}
	}
	if _, e = run(ctx, "/system/bin/iptables", append([]string{"-w", "2", "-t", "nat", "-C", "OUTPUT"}, n.Hook...), ""); e != nil {
		return denied
	}
	_, e = run(ctx, "/system/bin/iptables-restore", []string{"-w", "2", "--noflush"}, n.script(true))
	return e
}
func (n natPlan) install(ctx context.Context, root *os.Root, run natCommand) error {
	// A random chain is private to this intent. Never replace an existing chain.
	raw, e := run(ctx, "/system/bin/iptables", []string{"-w", "2", "-t", "nat", "-S", n.Chain}, "")
	if e == nil || (!strings.Contains(raw, "No chain/target/match by that name") && !strings.Contains(raw, "does not exist")) {
		return denied
	}
	if e = saveNAT(root, n); e != nil {
		return e
	}
	_, e = run(ctx, "/system/bin/iptables-restore", []string{"-w", "2", "--noflush"}, n.script(false))
	if e != nil {
		return errors.Join(e, n.remove(context.Background(), run))
	}
	return nil
}

func readNAT(root *os.Root) (natPlan, error) {
	var n natPlan
	f, e := root.OpenFile("nat.json", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return n, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return n, denied
	}
	raw, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 {
		return n, denied
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&n) != nil {
		return n, denied
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return n, denied
	}
	if n.Schema != 1 || !regexp.MustCompile(`^ZM_TG_[a-z2-7]{12}$`).MatchString(n.Chain) || n.Tag != "zm-tgws-"+strings.TrimPrefix(n.Chain, "ZM_TG_") {
		return n, denied
	}
	p := policy{proxyUID: n.ProxyUID, selected: map[int]string{}}
	for _, uid := range n.UIDs {
		if _, dup := p.selected[uid]; dup {
			return n, denied
		}
		p.selected[uid] = "recorded"
	}
	rebuilt, e := prepareNAT(p, n.Owner)
	if e != nil {
		return n, denied
	}
	// Rebuild using the recorded, strictly bounded ownership token.
	rebuilt.Chain = n.Chain
	rebuilt.Tag = n.Tag
	for _, rule := range rebuilt.Rules {
		for i, v := range rule {
			if i > 0 && rule[i-1] == "--comment" {
				rule[i] = n.Tag
			}
			_ = v
		}
	}
	rebuilt.Hook = []string{"-p", "tcp", "-m", "comment", "--comment", n.Tag, "-j", n.Chain}
	if !reflect.DeepEqual(rebuilt.Rules, n.Rules) || !reflect.DeepEqual(rebuilt.Hook, n.Hook) {
		return n, denied
	}
	return n, nil
}
func recoverNAT(root *os.Root, run natCommand) error {
	n, e := readNAT(root)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	current, ok := procowner.Listener(n.Owner.PID, int(n.Owner.Address.Port()))
	if ok && current == n.Owner.Proof {
		return errors.New("previous worker is alive")
	}
	if e = n.remove(context.Background(), run); e != nil {
		return e
	}
	return root.Remove("nat.json")
}
