package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

const header = "MANGO-STATE-1\n"

func transform(mode string, key, data []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, errors.New("key must contain 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if mode == "encrypt" {
		nonce := make([]byte, aead.NonceSize())
		if _, err = rand.Read(nonce); err != nil {
			return nil, err
		}
		prefix := append([]byte(header), nonce...)
		return aead.Seal(prefix, nonce, data, []byte(header)), nil
	}
	offset := len(header)
	if mode != "decrypt" || len(data) < offset+aead.NonceSize()+aead.Overhead() || string(data[:offset]) != header {
		return nil, errors.New("invalid encrypted state")
	}
	nonce := data[offset : offset+aead.NonceSize()]
	plain, err := aead.Open(nil, nonce, data[offset+aead.NonceSize():], []byte(header))
	if err != nil {
		return nil, errors.New("state authentication failed; do not reset history")
	}
	return plain, nil
}
func run() error {
	if len(os.Args) != 4 {
		return errors.New("usage: statecrypt encrypt|decrypt input output")
	}
	key, err := hex.DecodeString(os.Getenv("STATE_ENCRYPTION_KEY"))
	if err != nil || len(key) != 32 {
		return errors.New("STATE_ENCRYPTION_KEY must be 64 hexadecimal characters")
	}
	stat, err := os.Stat(os.Args[2])
	if err != nil {
		return errors.New("state input unavailable")
	}
	if stat.Size() > 32*1024*1024 {
		return errors.New("state exceeds 32 MiB limit")
	}
	data, err := os.ReadFile(os.Args[2])
	if err != nil {
		return err
	}
	result, err := transform(os.Args[1], key, data)
	if err != nil {
		return err
	}
	tmp := os.Args[3] + ".tmp"
	if err = os.WriteFile(tmp, result, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, os.Args[3])
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
