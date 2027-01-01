package main

import "testing"

func TestDeviceCapabilities(t *testing.T) {
	for _, abi := range []string{"arm64-v8a", "armeabi-v7a", "x86", "x86_64"} {
		if packageABI(abi+"\n") != abi {
			t.Fatal("wrong ABI", abi)
		}
	}
	if packageABI("mips") == "arm64-v8a" || packageABI("") != "unsupported" {
		t.Fatal("invented ABI")
	}
	if kernelFeature("NAT6", "n", false).State != "unavailable" {
		t.Fatal("disabled feature advertised")
	}
	if kernelFeature("NFQUEUE", "", false).State != "unknown" {
		t.Fatal("missing proof treated as support")
	}
	if kernelFeature("NFQUEUE", "", listedTarget("NFQUEUE\nREDIRECT\n", "NFQUEUE")).State != "available" {
		t.Fatal("registered feature lost")
	}
	if listedTarget("NOT_NFQUEUE\n", "NFQUEUE") {
		t.Fatal("substring accepted")
	}
}
