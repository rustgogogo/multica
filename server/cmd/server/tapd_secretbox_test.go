package main

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestTapdSecretBoxDerivesKeyWhenEnvUnset(t *testing.T) {
	t.Setenv("MULTICA_TAPD_SECRET_KEY", "")
	first, err := tapdSecretBox()
	if err != nil {
		t.Fatalf("tapdSecretBox: %v", err)
	}
	second, err := tapdSecretBox()
	if err != nil {
		t.Fatalf("tapdSecretBox: %v", err)
	}
	sealed, err := first.Seal([]byte("tapd-token"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	opened, err := second.Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(opened) != "tapd-token" {
		t.Fatalf("opened = %q, want tapd-token", opened)
	}
}

func TestTapdSecretBoxUsesEnvKey(t *testing.T) {
	envKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	t.Setenv("MULTICA_TAPD_SECRET_KEY", envKey)
	box, err := tapdSecretBox()
	if err != nil {
		t.Fatalf("tapdSecretBox: %v", err)
	}
	sealed, err := box.Seal([]byte("tapd-token"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	opened, err := box.Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(opened) != "tapd-token" {
		t.Fatalf("opened = %q, want tapd-token", opened)
	}
}

func TestTapdSecretBoxIgnoresInvalidEnvKey(t *testing.T) {
	t.Setenv("MULTICA_TAPD_SECRET_KEY", "not-base64")
	box, err := tapdSecretBox()
	if err != nil {
		t.Fatalf("tapdSecretBox: %v", err)
	}
	sealed, err := box.Seal([]byte("tapd-token"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if _, err := box.Open(sealed); err != nil {
		t.Fatalf("open: %v", err)
	}
}
