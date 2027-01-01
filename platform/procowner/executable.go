package procowner

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Verify pins the live loopback listener to the expected executable bytes. The
// expected path/hash must come from the trusted signed package, never the UI.
// This proves a process/socket identity, not ownership of a firewall resource.
func Verify(ctx context.Context, pid, port int, executable string, digest [32]byte) (Proof, error) {
	deny := func() (Proof, error) { return Proof{}, os.ErrPermission }
	if ctx.Err() != nil || !filepath.IsAbs(executable) || filepath.Clean(executable) != executable || digest == ([32]byte{}) {
		return deny()
	}
	before, ok := Listener(pid, port)
	if !ok {
		return deny()
	}
	path := fmt.Sprintf("/proc/%d/exe", pid)
	target, e := os.Readlink(path)
	if e != nil || target != executable {
		return deny()
	}
	f, e := os.Open(path)
	if e != nil {
		return deny()
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() > 128<<20 {
		return deny()
	}
	hash := sha256.New()
	n, e := io.Copy(hash, io.LimitReader(f, (128<<20)+1))
	if e != nil || n != st.Size() || string(hash.Sum(nil)) != string(digest[:]) || ctx.Err() != nil {
		return deny()
	}
	now, e := os.Stat(path)
	target, e2 := os.Readlink(path)
	after, ok := Listener(pid, port)
	if e != nil || e2 != nil || target != executable || !os.SameFile(st, now) || !ok || before != after || ctx.Err() != nil {
		return deny()
	}
	return after, nil
}
