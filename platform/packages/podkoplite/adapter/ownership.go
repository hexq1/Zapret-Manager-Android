package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type processOwner struct {
	PID              int
	Start            uint64
	Boot, Executable string
}

// Same PID/starttime/executable checks as process.sh, plus the Android boot ID.
// No signal is sent while inspecting a process.
func inspectOwner(pid int) (processOwner, error) {
	var out processOwner
	if pid <= 1 {
		return out, errors.New("invalid process")
	}
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return out, err
	}
	end := strings.LastIndexByte(string(raw), ')')
	if end < 0 {
		return out, errors.New("invalid process stat")
	}
	fields := strings.Fields(string(raw)[end+1:])
	if len(fields) < 20 {
		return out, errors.New("short process stat")
	}
	start, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || start == 0 {
		return out, errors.New("invalid process start")
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return out, err
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return out, err
	}
	out = processOwner{pid, start, strings.TrimSpace(string(boot)), exe}
	if !out.valid() {
		return processOwner{}, errors.New("invalid process identity")
	}
	return out, nil
}
func (o processOwner) valid() bool {
	return o.PID > 1 && o.Start > 0 && len(o.Boot) == 36 && filepath.IsAbs(o.Executable) &&
		filepath.Clean(o.Executable) == o.Executable && !strings.ContainsAny(o.Executable, "\x00\r\n") &&
		!strings.HasSuffix(o.Executable, " (deleted)")
}
func (o processOwner) alive() (bool, error) {
	now, err := inspectOwner(o.PID)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return now == o, nil
}
