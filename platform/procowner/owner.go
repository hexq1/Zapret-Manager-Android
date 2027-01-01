package procowner

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Stamp struct {
	Start uint64
	UID   uint32
}

type Proof struct {
	Inode uint64
	Owner Stamp
}

func readProcessStamp(dir string) (Stamp, bool) {
	stat, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return Stamp{}, false
	}
	end := strings.LastIndex(string(stat), ") ")
	if end < 0 {
		return Stamp{}, false
	}
	fields := strings.Fields(string(stat[end+2:]))
	if len(fields) < 20 {
		return Stamp{}, false
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || start == 0 {
		return Stamp{}, false
	}
	status, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return Stamp{}, false
	}
	found := false
	var uid uint32
	for _, line := range strings.Split(string(status), "\n") {
		if !strings.HasPrefix(line, "Uid:") {
			continue
		}
		values := strings.Fields(line)
		if found || len(values) != 5 {
			return Stamp{}, false
		}
		for i, v := range values[1:] {
			n, e := strconv.ParseUint(v, 10, 32)
			if e != nil || (i > 0 && uint32(n) != uid) {
				return Stamp{}, false
			}
			uid = uint32(n)
		}
		found = true
	}
	return Stamp{start, uid}, found
}

// A supplied proc root exists only to exercise malformed/ambiguous kernel
// records locally. The running helper always uses /proc.
func inspectListener(proc string, pid, port int) (Proof, bool) {
	if pid <= 1 || port < 1 || port > 65535 {
		return Proof{}, false
	}
	dir := filepath.Join(proc, strconv.Itoa(pid))
	before, ok := readProcessStamp(dir)
	if !ok {
		return Proof{}, false
	}
	f, err := os.Open(filepath.Join(proc, "net/tcp"))
	if err != nil {
		return Proof{}, false
	}
	defer f.Close()
	addr := fmt.Sprintf("0100007F:%04X", port)
	var inode uint64
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		row := strings.Fields(scan.Text())
		if len(row) < 2 || row[1] != addr {
			continue
		}
		if len(row) < 10 {
			return Proof{}, false
		}
		if row[3] != "0A" {
			continue
		}
		uid, e := strconv.ParseUint(row[7], 10, 32)
		n, e2 := strconv.ParseUint(row[9], 10, 64)
		if inode != 0 || e != nil || e2 != nil || n == 0 || uint32(uid) != before.UID || row[2] != "00000000:0000" {
			return Proof{}, false
		}
		inode = n
	}
	if scan.Err() != nil || inode == 0 {
		return Proof{}, false
	}
	entries, err := os.ReadDir(filepath.Join(dir, "fd"))
	if err != nil {
		return Proof{}, false
	}
	for _, fd := range entries {
		dest, e := os.Readlink(filepath.Join(dir, "fd", fd.Name()))
		if e == nil && dest == fmt.Sprintf("socket:[%d]", inode) {
			after, valid := readProcessStamp(dir)
			return Proof{inode, after}, valid && before == after
		}
	}
	return Proof{}, false
}

func Listener(pid, port int) (Proof, bool) { return inspectListener("/proc", pid, port) }
