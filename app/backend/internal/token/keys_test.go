package token

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestEnsurePrivateKeyPreservesKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "jwt.pem")
	created, err := EnsurePrivateKey(path)
	if err != nil || !created {
		t.Fatalf("create: %t %v", created, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err = EnsurePrivateKey(path)
	if err != nil || created {
		t.Fatalf("repeat: %t %v", created, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("key replaced: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key permissions: %o", info.Mode().Perm())
	}
	if _, err := readPrivateKey(path); err != nil {
		t.Fatal(err)
	}
}

func TestEnsurePrivateKeyConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jwt.pem")
	var created atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := EnsurePrivateKey(path)
			if err != nil {
				t.Error(err)
			}
			if ok {
				created.Add(1)
			}
		}()
	}
	wg.Wait()
	if created.Load() != 1 {
		t.Fatalf("created %d keys", created.Load())
	}
	if _, err := readPrivateKey(path); err != nil {
		t.Fatal(err)
	}
}

func TestEnsurePrivateKeyRejectsCorruptKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jwt.pem")
	data := []byte("invalid key")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsurePrivateKey(path); err == nil {
		t.Fatal("accepted corrupt key")
	}
	actual, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, actual) {
		t.Fatal("corrupt key overwritten")
	}
}
