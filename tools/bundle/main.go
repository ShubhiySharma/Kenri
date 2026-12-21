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
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/SynthReaper/Kenri/packages/engine"
	"github.com/SynthReaper/Kenri/packages/engine/rpfile"
)

type bundleManifest struct {
	Entries   map[string]string `json:"entries"`
	Rulepacks []engine.Rulepack `json:"rulepacks"`
	Signature string            `json:"signature_hex"`
	PublicKey string            `json:"public_key_pem,omitempty"`
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "web" {
		doc, err := rpfile.Load(os.Args[2])
		if err == nil {
			if problems := rpfile.Lint(doc); len(problems) != 0 {
				err = fmt.Errorf("%s: %v", os.Args[2], problems)
			} else if _, dateErr := time.Parse(time.DateOnly, doc.ReviewDue); dateErr != nil {
				err = fmt.Errorf("%s: web rulepack needs a valid review_due date", os.Args[2])
			} else {
				err = json.NewEncoder(os.Stdout).Encode(struct {
					Rulepack  engine.Rulepack `json:"rulepack"`
					ReviewDue string          `json:"review_due"`
				}{Rulepack: doc.Rulepack, ReviewDue: doc.ReviewDue})
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) >= 4 && os.Args[1] == "verify" {
		if err := verifyBundle(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintf(os.Stderr, "bundle verify failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("bundle verify: OK")
		return
	}

	target := "./rulepacks"
	if len(os.Args) > 1 {
		target = os.Args[1]
	}
	files, err := rpfile.FindRulepacks(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bundle: %v\n", err)
		os.Exit(1)
	}
	entries := make(map[string]string, len(files))
	rulepacks := make([]engine.Rulepack, 0, len(files))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read %s: %v\n", f, err)
			os.Exit(1)
		}
		sum := sha256.Sum256(raw)
		entries[f] = hex.EncodeToString(sum[:])
		doc, err := rpfile.Load(f)
		if err != nil {
			// A rulepack that cannot be parsed must not silently drop
			// out of the bundle while its entry digest stays signed.
			fmt.Fprintf(os.Stderr, "load %s: %v\n", f, err)
			os.Exit(1)
		}
		rulepacks = append(rulepacks, doc.Rulepack)
	}
	payload, _ := json.Marshal(entries)
	digest := sha256.Sum256(payload)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	sig, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "sign: %v\n", err)
		os.Exit(1)
	}
	pubDER, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

	out, _ := json.MarshalIndent(bundleManifest{
		Entries:   entries,
		Rulepacks: rulepacks,
		Signature: hex.EncodeToString(sig),
		PublicKey: pubPEM,
	}, "", "  ")
	fmt.Println(string(out))
}

func verifyBundle(manifestPath, pubKeyPath string) error {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var m bundleManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	pubPEM, err := os.ReadFile(pubKeyPath)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(pubPEM)
	if block == nil {
		return fmt.Errorf("invalid PEM public key")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	pub, ok := pubAny.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("not an ECDSA public key")
	}
	if err := checkManifestConsistency(&m, filepath.Dir(manifestPath)); err != nil {
		return err
	}
	payload, _ := json.Marshal(m.Entries)
	digest := sha256.Sum256(payload)
	sig, err := hex.DecodeString(m.Signature)
	if err != nil {
		return err
	}
	if !ecdsa.VerifyASN1(pub, digest[:], sig) {
		return fmt.Errorf("ECDSA P-256 signature verification failed")
	}
	return nil
}

// checkManifestConsistency rejects manifests whose entries and rulepacks
// diverge, and verifies every entry digest against the file on disk.
// Entry paths are resolved relative to the working directory first (how
// the bundle was built) and then relative to the manifest's directory.
func checkManifestConsistency(m *bundleManifest, manifestDir string) error {
	if len(m.Entries) == 0 {
		return fmt.Errorf("bundle manifest has no entries")
	}
	if len(m.Entries) != len(m.Rulepacks) {
		return fmt.Errorf("entries (%d) and rulepacks (%d) diverge", len(m.Entries), len(m.Rulepacks))
	}
	seen := map[string]bool{}
	for _, rp := range m.Rulepacks {
		if rp.ID == "" {
			return fmt.Errorf("rulepack with empty id in bundle manifest")
		}
		if seen[rp.ID] {
			return fmt.Errorf("duplicate rulepack id %q in bundle manifest", rp.ID)
		}
		seen[rp.ID] = true
	}
	paths := make([]string, 0, len(m.Entries))
	for path := range m.Entries {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		expected := strings.ToLower(m.Entries[path])
		if len(expected) != 64 {
			return fmt.Errorf("entry %s: digest is not a SHA-256 hex string", path)
		}
		if _, err := hex.DecodeString(expected); err != nil {
			return fmt.Errorf("entry %s: digest is not valid hex: %w", path, err)
		}
		raw, err := os.ReadFile(path)
		if err != nil && manifestDir != "" && manifestDir != "." {
			raw, err = os.ReadFile(filepath.Join(manifestDir, path))
		}
		if err != nil {
			return fmt.Errorf("entry %s: cannot read file on disk: %w", path, err)
		}
		sum := sha256.Sum256(raw)
		if actual := hex.EncodeToString(sum[:]); actual != expected {
			return fmt.Errorf("entry %s: digest mismatch (manifest %s, disk %s)", path, expected, actual)
		}
	}
	return nil
}
