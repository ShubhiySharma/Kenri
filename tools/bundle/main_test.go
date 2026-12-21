package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SynthReaper/Kenri/packages/engine"
)

// writeBundle creates a signed bundle over two files in a temp dir and
// returns the manifest path, public key path, and the manifest struct.
func writeBundle(t *testing.T) (string, string, bundleManifest, func(*bundleManifest)) {
	t.Helper()
	dir := t.TempDir()
	entries := map[string]string{}
	for name, content := range map[string]string{
		"a.yaml": "id: in.example\n",
		"b.yaml": "id: uk.example\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(content))
		entries[path] = hex.EncodeToString(sum[:])
	}
	m := bundleManifest{
		Entries: entries,
		Rulepacks: []engine.Rulepack{
			{ID: "in.example", Version: "0.1.0"},
			{ID: "uk.example", Version: "0.1.0"},
		},
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(m *bundleManifest) {
		payload, _ := json.Marshal(m.Entries)
		digest := sha256.Sum256(payload)
		sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		m.Signature = hex.EncodeToString(sig)
	}
	sign(&m)
	manifestPath := filepath.Join(dir, "bundle.json")
	writeManifest := func(m bundleManifest) {
		raw, _ := json.Marshal(m)
		if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeManifest(m)
	pubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pubPath := filepath.Join(dir, "pub.pem")
	if err := os.WriteFile(pubPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	resign := func(m *bundleManifest) { sign(m); writeManifest(*m) }
	return manifestPath, pubPath, m, resign
}

func TestVerifyBundleValid(t *testing.T) {
	manifest, pub, _, _ := writeBundle(t)
	if err := verifyBundle(manifest, pub); err != nil {
		t.Fatalf("valid bundle rejected: %v", err)
	}
}

func TestVerifyBundleRejectsTamperedDiskFile(t *testing.T) {
	manifest, pub, m, _ := writeBundle(t)
	for path := range m.Entries {
		if strings.HasSuffix(path, "a.yaml") {
			if err := os.WriteFile(path, []byte("id: tampered\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	err := verifyBundle(manifest, pub)
	if err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("expected digest mismatch, got %v", err)
	}
}

func TestVerifyBundleRejectsDivergence(t *testing.T) {
	manifest, pub, m, resign := writeBundle(t)
	m.Rulepacks = m.Rulepacks[:1] // entries still has 2, signature still valid
	resign(&m)
	err := verifyBundle(manifest, pub)
	if err == nil || !strings.Contains(err.Error(), "diverge") {
		t.Fatalf("expected divergence error, got %v", err)
	}
}

func TestVerifyBundleRejectsBadSignature(t *testing.T) {
	manifest, pub, m, _ := writeBundle(t)
	// Change a digest to another well-formed one without re-signing:
	// disk check fires first for that entry, so also update the file to
	// isolate the signature failure.
	for path := range m.Entries {
		if strings.HasSuffix(path, "a.yaml") {
			content := []byte("id: in.example.v2\n")
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(content)
			m.Entries[path] = hex.EncodeToString(sum[:])
		}
	}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(manifest, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	err := verifyBundle(manifest, pub)
	if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("expected signature failure, got %v", err)
	}
}
