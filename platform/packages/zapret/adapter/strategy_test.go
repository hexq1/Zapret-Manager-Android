package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) Config {
	t.Helper()
	root := os.Getenv("PAYLOAD")
	if root == "" {
		t.Fatal("set PAYLOAD to prepared package directory")
	}
	t.Chdir(root)
	data = t.TempDir()
	check(json.Unmarshal([]byte(read("config/catalog.json")), &catalog))
	return defaults()
}
func TestCatalog(t *testing.T) {
	c := fixture(t)
	total := 0
	for key, prefix := range map[string]string{"main": "v", "youtube": "Yv", "game": "Gv", "discord_id": "Dv", "gv": "gVideo", "flow": "general"} {
		for _, id := range choices(prefix) {
			total++
			field := key
			if field == "flow" {
				field = "main"
			}
			e := attempt(func() { n := c.selectID(field, id); n.prepare() })
			if e != nil {
				t.Errorf("%s: %v", id, e)
			} else {
				dryRun(t, id)
			}
		}
	}
	if read("resources/fake/4pda.bin") != read("resources/fake/tls_clienthello_4pda_to.bin") {
		t.Fatal("wrong TLS resource")
	}
	if err := attempt(func() { Config{"manual": "--dpi-desync-fake-tls=/opt/zapret/files/fake/absent.bin"}.compile() }); err == nil || !strings.Contains(err.Error(), "absent.bin") {
		t.Fatal("missing resource not reported")
	}
	if total != 102 {
		t.Fatal(total)
	}
	c["masque"] = "on"
	c["doh"] = "on"
	c.prepare()
	dryRun(t, "MASQUE and DoH")
	for _, key := range []string{"stun4all", "quic4all", "discord", "discord-media"} {
		v := defaults()
		v["script"] = key
		v.prepare()
		dryRun(t, key)
	}
	for id := range lists {
		normalize(id, c[id])
	}
}
func TestSettings(t *testing.T) {
	c := fixture(t)
	c = c.selectID("youtube", "Yv08").selectID("gv", "gVideo1").selectID("discord_id", "Dv1").selectID("main", "off")
	c["mode"] = "manual"
	c["tcp"] = "443,2222-2225"
	c.prepare()
	args := read(data + "/run/zapret.args")
	if !strings.Contains(args, "--filter-tcp=2053") || strings.Contains(args, "2222") || read(data+"/run/tcp") != "443,2222:2225" || strings.Index(args, "googlevideo.com") > strings.Index(args, "zapret-hosts-google") {
		t.Fatal(args)
	}
	for _, a := range []string{"--uid=0", "--qnum=200", "--hostlist=/etc/hosts", "--dpi-desync-fake-tls=/opt/zapret/files/fake/../x.bin", "--filter-tcp=65536", "--filter-udp=4-1", "--filter-tcp=1;id"} {
		if attempt(func() { Config{"manual": a}.compile() }) == nil {
			t.Fatal(a)
		}
	}
	s := settings()
	s.rpc("select", []string{"main", "v2"})
	s = settings()
	s.rpc("profile", []string{"mobile", "off"})
	if settings().current()["main"] != "v1" {
		t.Fatal("profile leak")
	}
	s = settings()
	s.rpc("save_list", []string{"user", "Example.ORG\nexample.org"})
	if settings().current()["user"] != "example.org\n" {
		t.Fatal("normalization")
	}
	if attempt(func() { s.rpc("save_list", []string{"ips", "bad"}) }) == nil {
		t.Fatal("invalid IP")
	}
}
func TestJobs(t *testing.T) {
	c := fixture(t)
	f := acquire()
	if !busy() {
		t.Fatal("unlocked")
	}
	if attempt(func() { settings().rpc("option", []string{"quic:on"}) }) == nil {
		t.Fatal("mutation during job")
	}
	f.Close()
	if busy() {
		t.Fatal("busy")
	}
	if len(targets("domain", "a.org b.org")) != 2 || len(targets("current", "")) < 50 {
		t.Fatal("targets")
	}
	v := candidate(c, "youtube_ipid_gv3", "Yv08", "")
	if !v.on("ipid") || v["gv"] != "gVideo3" || v["youtube"] != "Yv08" || c["gv"] != "" {
		t.Fatal("candidate leaked")
	}
	if attempt(func() { results("../file") }) == nil {
		t.Fatal("invalid path")
	}
}
func dryRun(t *testing.T, name string) {
	if exe := os.Getenv("NFQWS_DRY_RUN"); exe != "" {
		args := strings.Split(strings.TrimSpace(read(data+"/run/zapret.args")), "\n")
		body, err := exec.Command(exe, append([]string{"--dry-run", "--qnum=23101"}, args...)...).CombinedOutput()
		if err != nil || !strings.Contains(string(body), "parameters verified") {
			t.Errorf("%s: %v %s", name, err, body)
		}
	}
}

func TestPreserveAdditions(t *testing.T) {
	c := fixture(t)
	if attempt(func() { c.selectID("main", "off") }) == nil {
		t.Fatal("disabled last block")
	}
	for _, id := range choices("general") {
		next := c.selectID("main", id).selectID("main", "off")
		if strings.Contains(next.strategy(), mainExclude) || !strings.Contains(next.strategy(), "discord") {
			t.Fatal(id)
		}
		next.prepare()
		dryRun(t, id+" without main")
	}
}

func TestLiveHTTPS(t *testing.T) {
	url := os.Getenv("ZAPRET_HTTPS_TEST")
	if url == "" {
		t.Skip("external requests disabled")
	}
	if !strings.HasPrefix(url, "https://") || !probe(url) {
		t.Fatal("HTTPS probe failed")
	}
}
func TestListOperations(t *testing.T) {
	fixture(t)
	s := settings()
	s.editLists("save_list", "user", "example.org")
	hits := s.editLists("save_list", "user:find", "www.example.org")["found"].([]Object)
	if hits[0]["via"] != "example.org" {
		t.Fatal(hits)
	}
	s.editLists("save_list", "user:add", "another.org")
	s.editLists("save_list", "user:del", "example.org")
	if s.current()["user"] != "another.org\n" {
		t.Fatal(s.current()["user"])
	}
	s.editLists("restore", "nochange=exclude:on", "")
	if attempt(func() { s.editLists("restore", "exclude", "") }) == nil {
		t.Fatal("overwrite")
	}
}
func TestMigration(t *testing.T) {
	fixture(t)
	save("settings.json", encode(Config{"strategy": "v4"}))
	s := settings()
	for _, p := range s.Profiles {
		if p["main"] != "v4" {
			t.Fatal("migration")
		}
	}
}

func TestCustomBlock(t *testing.T) {
	c := fixture(t)
	c.edit("#CustomStart\n--filter-tcp=9000\n--dpi-desync=fake\n#CustomEnd\n--new\n" + c.strategy())
	n := c.selectID("main", "v2")
	if !strings.HasPrefix(n.strategy(), "#CustomStart") || !strings.Contains(n.strategy(), "#v2") {
		t.Fatal(n.strategy())
	}
	n.prepare()
	dryRun(t, "CustomStart")
}

func TestLegacyGuardWaitsForTransientOwner(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "manager.lock")
	check(err)
	defer f.Close()
	g, err := os.Open(f.Name())
	check(err)
	defer g.Close()
	check(waitLegacy(f, time.Second))
	if waitLegacy(g, 0) == nil {
		t.Fatal("entered while legacy lock was held")
	}
	released := make(chan error, 1)
	time.AfterFunc(50*time.Millisecond, func() { released <- f.Close() })
	check(waitLegacy(g, time.Second))
	check(<-released)
}
