package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRuntimeBundleOnlyHashVerifiedOwnExecutablesGainMode(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "bt"), 0700)
	helper := filepath.Join(root, "bt", "helper")
	original := []byte("authored fixture helper; never executed")
	os.WriteFile(helper, original, 0600)
	hash := sha256.Sum256(original)
	cfg := RuntimeBundle{SchemaVersion: 1, Platform: runtime.GOOS, Arch: runtime.GOARCH, BT: "bt/helper", Files: map[string]string{"bt/helper": hex.EncodeToString(hash[:])}}
	save := func() { b, _ := json.Marshal(cfg); os.WriteFile(filepath.Join(root, "RUNTIME.json"), b, 0600) }
	save()
	got, e := PrepareRuntimeBundle(root)
	if e != nil || got.BT != helper {
		t.Fatal(got, e)
	}
	stat, _ := os.Stat(helper)
	if stat.Mode().Perm() != 0700 {
		t.Fatal("helper x not prepared")
	}
	os.Chmod(helper, 0600)
	os.WriteFile(helper, []byte("tampered"), 0600)
	if _, e = PrepareRuntimeBundle(root); e == nil {
		t.Fatal("unverified helper accepted")
	}
	stat, _ = os.Stat(helper)
	if stat.Mode().Perm() != 0600 {
		t.Fatal("checksum failed but mode expanded")
	}
	os.WriteFile(helper, original, 0600)
	cfg.Files["../outside"] = cfg.Files["bt/helper"]
	save()
	if _, e = PrepareRuntimeBundle(root); e == nil {
		t.Fatal("runtime traversal accepted")
	}
	delete(cfg.Files, "../outside")
	cfg.Arch = "wrong"
	save()
	if _, e = PrepareRuntimeBundle(root); e == nil {
		t.Fatal("foreign architecture accepted")
	}
	cfg.Arch = runtime.GOARCH
	save()
	os.Remove(helper)
	os.Symlink(filepath.Join(root, "RUNTIME.json"), helper)
	if _, e = PrepareRuntimeBundle(root); e == nil {
		t.Fatal("runtime symlink accepted")
	}
}
