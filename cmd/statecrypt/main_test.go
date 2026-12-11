package main

import (
	"bytes"
	"testing"
)

func TestStateEncryption(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	plain := []byte(`{"topics":[],"private":"secret"}`)
	encrypted, err := transform("encrypt", key, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encrypted, []byte("secret")) {
		t.Fatal("plaintext leaked")
	}
	got, err := transform("decrypt", key, encrypted)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatal("round trip failed")
	}
	encrypted[len(encrypted)-1] ^= 1
	if _, err = transform("decrypt", key, encrypted); err == nil {
		t.Fatal("tampering accepted")
	}
	if _, err = transform("decrypt", key, []byte("bad")); err == nil {
		t.Fatal("bad envelope accepted")
	}
	if _, err = transform("encrypt", nil, plain); err == nil {
		t.Fatal("bad key accepted")
	}
}
