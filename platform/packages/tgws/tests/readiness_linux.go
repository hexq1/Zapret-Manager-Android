package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"syscall"

	"zm/procowner"
)

type readyRecord struct {
	Schema     int
	Worker     workerReady
	ProxyPID   int
	ProxyProof procowner.Proof
}

type readinessFile struct {
	root  *os.Root
	lock  *os.File
	owned []byte
}

func privateStateRoot(dir string) (*os.Root, error) {
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, denied
	}
	st, e := root.Stat(".")
	if e != nil {
		root.Close()
		return nil, denied
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 || !ok || stat.Uid != uint32(os.Geteuid()) {
		root.Close()
		return nil, denied
	}
	return root, nil
}

func openReadiness(dir string) (*readinessFile, error) {
	root, e := privateStateRoot(dir)
	if e != nil {
		return nil, denied
	}
	lock, e := root.OpenFile("worker.lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		root.Close()
		return nil, denied
	}
	st, e := lock.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		lock.Close()
		root.Close()
		return nil, denied
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 || syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		lock.Close()
		root.Close()
		return nil, denied
	}
	return &readinessFile{root: root, lock: lock}, nil
}

func (f *readinessFile) sync() error {
	d, e := f.root.Open(".")
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}

func (f *readinessFile) publish(ctx context.Context, r workerReady, proxy *proxyResource) error {
	if r.PID != os.Getpid() || !r.valid(ctx, proxy) {
		return denied
	}
	raw, e := json.Marshal(readyRecord{1, r, proxy.pid, proxy.proof})
	if e != nil {
		return denied
	}
	if e = f.root.Remove("ready.next"); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	file, e := f.root.OpenFile("ready.next", os.O_CREATE|os.O_EXCL|os.O_WRONLY|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer f.root.Remove("ready.next")
	_, e = file.Write(raw)
	if e == nil {
		e = file.Sync()
	}
	e = errors.Join(e, file.Close())
	if e != nil {
		return e
	}
	if e = f.root.Rename("ready.next", "ready"); e != nil {
		return e
	}
	f.owned = raw
	return f.sync()
}

func (f *readinessFile) revoke() error {
	if len(f.owned) == 0 {
		return nil
	}
	file, e := f.root.OpenFile("ready", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(e, os.ErrNotExist) {
		f.owned = nil
		return nil
	}
	if e != nil {
		return denied
	}
	defer file.Close()
	st, e := file.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return denied
	}
	raw, e := io.ReadAll(io.LimitReader(file, 4097))
	if errors.Is(e, os.ErrNotExist) {
		f.owned = nil
		return nil
	}
	if e != nil || !bytes.Equal(raw, f.owned) {
		return denied
	}
	if e = f.root.Remove("ready"); e != nil {
		return e
	}
	f.owned = nil
	return f.sync()
}

func (f *readinessFile) close() error {
	e := f.revoke()
	return errors.Join(e, f.lock.Close(), f.root.Close())
}

func checkReadiness(ctx context.Context, dir string, proxy *proxyResource, exe string, hash [32]byte) (workerReady, error) {
	deny := func() (workerReady, error) { return workerReady{}, denied }
	root, e := privateStateRoot(dir)
	if e != nil {
		return deny()
	}
	defer root.Close()
	lock, e := root.OpenFile("worker.lock", os.O_RDWR|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return deny()
	}
	defer lock.Close()
	st, e := lock.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return deny()
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 {
		return deny()
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e == nil {
		syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		return deny()
	}
	if e != syscall.EWOULDBLOCK {
		return deny()
	}
	file, e := root.OpenFile("ready", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return deny()
	}
	defer file.Close()
	st, e = file.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return deny()
	}
	raw, e := io.ReadAll(io.LimitReader(file, 4097))
	if e != nil || len(raw) > 4096 {
		return deny()
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var record readyRecord
	if dec.Decode(&record) != nil {
		return deny()
	}
	var extra any
	if dec.Decode(&extra) != io.EOF || record.Schema != 1 || proxy == nil || record.ProxyPID != proxy.pid || record.ProxyProof != proxy.proof || !record.Worker.valid(ctx, proxy) {
		return deny()
	}
	proof, e := procowner.Verify(ctx, record.Worker.PID, int(record.Worker.Address.Port()), exe, hash)
	if e != nil || proof != record.Worker.Proof {
		return deny()
	}
	return record.Worker, nil
}

func runPrivateWorker(ctx context.Context, dir string, p policy, proxy *proxyResource) (result error) {
	f, e := openReadiness(dir)
	if e != nil {
		return e
	}
	defer func() { result = errors.Join(result, f.close()) }()
	return runProxyWorker(ctx, p, proxy, func(r workerReady) error { return f.publish(ctx, r, proxy) }, f.revoke)
}

func checkLaunchedReadiness(ctx context.Context, dir string, proxy *proxyResource, pid int, started uint64, exe string, hash [32]byte) (workerReady, error) {
	record, e := checkReadiness(ctx, dir, proxy, exe, hash)
	if e != nil || record.PID != pid || record.Proof.Owner.Start != started || started == 0 {
		return workerReady{}, denied
	}
	return record, nil
}
