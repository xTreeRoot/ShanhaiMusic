package nas

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type RuntimeBundle struct {
	SchemaVersion int               `json:"schemaVersion"`
	Platform      string            `json:"platform"`
	Arch          string            `json:"arch"`
	BT            string            `json:"bt"`
	Browser       string            `json:"browser"`
	VLC           string            `json:"vlc"`
	Files         map[string]string `json:"files"`
}

// PrepareRuntimeBundle verifies every manifest-listed native payload without
// following symlinks. Only the declared helper executables receive +x, because
// installers intentionally unpack ordinary payload files with mode 0600.
func PrepareRuntimeBundle(directory string) (RuntimeBundle, error) {
	var cfg RuntimeBundle
	root, err := os.OpenRoot(directory)
	if err != nil {
		return cfg, err
	}
	defer root.Close()
	f, err := root.Open("RUNTIME.json")
	if err != nil {
		return cfg, err
	}
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	f.Close()
	if err != nil || len(data) > 1<<20 {
		return cfg, errors.New("invalid runtime manifest size")
	}
	if json.Unmarshal(data, &cfg) != nil || cfg.SchemaVersion != 1 || cfg.Platform != runtime.GOOS || cfg.Arch != runtime.GOARCH || len(cfg.Files) > 9990 {
		return cfg, errors.New("runtime bundle platform/manifest mismatch")
	}
	for name, expected := range cfg.Files {
		if !filepath.IsLocal(name) || strings.Contains(name, "\\") || filepath.ToSlash(filepath.Clean(name)) != name || len(expected) != 64 {
			return cfg, errors.New("unsafe runtime payload path/hash")
		}
		parts := strings.Split(name, "/")
		for i := range parts {
			info, e := root.Lstat(filepath.Join(parts[:i+1]...))
			if e != nil || info.Mode()&os.ModeSymlink != 0 {
				return cfg, errors.New("runtime links are not accepted")
			}
		}
		file, e := root.Open(name)
		if e != nil {
			return cfg, e
		}
		stat, e := file.Stat()
		if e != nil || !stat.Mode().IsRegular() {
			file.Close()
			return cfg, errors.New("runtime payload must be regular")
		}
		hash := sha256.New()
		_, e = io.Copy(hash, file)
		file.Close()
		if e != nil || hex.EncodeToString(hash.Sum(nil)) != expected {
			return cfg, errors.New("runtime payload checksum mismatch")
		}
	}
	for _, name := range []string{cfg.BT, cfg.Browser, cfg.VLC} {
		if name != "" && cfg.Files[name] == "" {
			return cfg, errors.New("runtime entry not covered by checksum")
		}
	}
	// The directory is an immutable, trusted installed release. This isn't a
	// permission for a downloaded plugin to chmod or execute arbitrary files.
	for _, name := range []string{cfg.BT, cfg.Browser} {
		if name != "" {
			if err = root.Chmod(name, 0700); err != nil {
				return cfg, err
			}
		}
	}
	full := func(name string) string {
		if name == "" {
			return ""
		}
		return filepath.Join(directory, filepath.FromSlash(name))
	}
	cfg.BT = full(cfg.BT)
	cfg.Browser = full(cfg.Browser)
	cfg.VLC = full(cfg.VLC)
	return cfg, nil
}
