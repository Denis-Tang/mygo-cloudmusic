// Package mygo stands in for the desktop framework on phones. The kernel in
// internal/netease asks MyGo for three things only: where the app keeps its
// data, whether this is a development build, and a place for the login. Here
// the phone's host gives them, so the kernel is the desktop's, unchanged.
package mygo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type PathName int

const PathUserData PathName = iota

type app struct{}

// App answers where the app keeps its files.
var App app

var (
	mu  sync.Mutex
	dir string
	key []byte
)

// Setup gives the app's private directory and the 32-byte key that seals
// secrets, which the host keeps in the system's keystore.
func Setup(userData string, secretKey []byte) error {
	if userData == "" || len(secretKey) != 32 {
		return errors.New("host: needs a directory and a 32-byte key")
	}
	mu.Lock()
	defer mu.Unlock()
	dir, key = userData, append([]byte(nil), secretKey...)
	return nil
}

func (app) Path(PathName) (string, error) {
	mu.Lock()
	defer mu.Unlock()
	if dir == "" {
		return "", errors.New("host: not set up")
	}
	return dir, nil
}

// IsDev is always false: a development build seals the login too.
func IsDev() bool { return false }

type secrets struct{}

// Secrets keeps small values sealed with AES-GCM in the app's directory.
var Secrets secrets

func (secrets) open(name string) (string, cipher.AEAD, error) {
	mu.Lock()
	defer mu.Unlock()
	if dir == "" {
		return "", nil, errors.New("host: not set up")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", nil, err
	}
	gcm, err := cipher.NewGCM(block)
	return filepath.Join(dir, "secret-"+name), gcm, err
}

func (s secrets) Get(name string) ([]byte, error) {
	path, gcm, err := s.open(name)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < gcm.NonceSize() {
		return nil, errors.New("host: secret is damaged")
	}
	return gcm.Open(nil, b[:gcm.NonceSize()], b[gcm.NonceSize():], []byte(name))
}

func (s secrets) Set(name string, value []byte) error {
	path, gcm, err := s.open(name)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, gcm.Seal(nonce, nonce, value, []byte(name)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s secrets) Delete(name string) error {
	path, _, err := s.open(name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Clear removes every value kept.
func (secrets) Clear() error {
	mu.Lock()
	defer mu.Unlock()
	paths, err := filepath.Glob(filepath.Join(dir, "secret-*"))
	for _, p := range paths {
		if e := os.Remove(p); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = e
		}
	}
	return err
}
