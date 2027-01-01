package androidapps

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"syscall"
)

type StoredSelection struct {
	Schema int
	Apps   []ID
}

const MaxSelectionFile = 512 << 10

func decodeStoredSelection(raw []byte, out any) error {
	if len(raw) > MaxSelectionFile {
		return os.ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return os.ErrInvalid
	}
	return nil
}

func ReadSelection(root *os.Root) (StoredSelection, error) {
	state := StoredSelection{Schema: 1, Apps: []ID{}}
	f, e := root.OpenFile("apps.json", os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(e, os.ErrNotExist) {
		return state, nil
	}
	if e != nil {
		return state, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		return state, os.ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(f, MaxSelectionFile+1))
	if e != nil {
		return state, e
	}
	if decodeStoredSelection(raw, &state) != nil || state.Schema != 1 || len(state.Apps) > 1024 {
		return state, os.ErrInvalid
	}
	return state, nil
}

func WriteSelection(root *os.Root, state StoredSelection) error {
	raw, e := json.Marshal(state)
	if e != nil || len(raw) > MaxSelectionFile {
		return os.ErrInvalid
	}
	name := ".apps-" + rand.Text()
	f, e := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer root.Remove(name)
	_, e = f.Write(raw)
	if e == nil {
		e = f.Sync()
	}
	e = errors.Join(e, f.Close())
	if e != nil {
		return e
	}
	if e = root.Rename(name, "apps.json"); e != nil {
		return e
	}
	dir, e := root.Open(".")
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
