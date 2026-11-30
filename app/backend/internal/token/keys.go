package token

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func readPrivateKey(path string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read JWT private key: %w", err)
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" || len(rest) != 0 {
		return nil, errors.New("invalid private key PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}
	privateKey, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("expected Ed25519 private key")
	}
	return privateKey, nil
}

// EnsurePrivateKey publishes a complete key atomically and never overwrites an
// existing key, including when two initializers run at the same time.
func EnsurePrivateKey(path string) (bool, error) {
	if path == "" {
		return false, errors.New("JWT key path is required")
	}
	if _, err := readPrivateKey(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return false, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return false, err
	}
	f, err := os.CreateTemp(dir, ".jwt-key-*")
	if err != nil {
		return false, err
	}
	// Best-effort cleanup on every exit. The successful write path checks Close below.
	defer func() {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}()
	if err := f.Chmod(0o600); err != nil {
		return false, err
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		return false, err
	}
	if err := f.Sync(); err != nil {
		return false, err
	}
	if err := f.Close(); err != nil {
		return false, err
	}
	if err := os.Link(f.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return false, fmt.Errorf("publish JWT key: %w", err)
		}
		_, err = readPrivateKey(path)
		return false, err
	}
	// Persist the directory entry as well as file contents.
	d, err := os.Open(dir)
	if err != nil {
		return true, err
	}
	// Sync below checks persistence; closing this read-only directory is cleanup.
	defer func() { _ = d.Close() }()
	if err := d.Sync(); err != nil {
		return true, err
	}
	return true, nil
}
