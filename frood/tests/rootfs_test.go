package tests

import (
	"bytes"
	"crypto/x509"
	"debug/buildinfo"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The rootfs tests check the built system, and run from frood-build.sh with
// FROOD_ROOTFS pointing at the rootfs before it's packed into the initramfs.

func rootfs(t *testing.T) string {
	root := os.Getenv("FROOD_ROOTFS")
	if root == "" {
		t.Skip("FROOD_ROOTFS not set")
	}
	return root
}

// walkFiles calls f with the contents of every regular file in the rootfs.
func walkFiles(t *testing.T, f func(path string, data []byte)) {
	root := rootfs(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		f("/"+rel, data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestRootfsDistrustedRoots checks that roots involved in the October 2026
// eMudhra intermediates key compromise are not anywhere on the system, in PEM
// or DER form, including as a different certificate for the same key.
func TestRootfsDistrustedRoots(t *testing.T) {
	var roots []*x509.Certificate
	for _, name := range []string{
		"testdata/aaa-certificate-services.pem",
		"testdata/emsign-ecc-root-ca-g3.pem",
	} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := pem.Decode(data)
		if block == nil {
			t.Fatalf("%s: no PEM block", name)
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		roots = append(roots, c)
	}

	var files int
	walkFiles(t, func(path string, data []byte) {
		files++
		for _, r := range roots {
			if bytes.Contains(data, r.Raw) {
				t.Errorf("%s: contains %q", path, r.Subject.CommonName)
			} else if bytes.Contains(data, r.RawSubjectPublicKeyInfo) {
				t.Errorf("%s: contains the key of %q", path, r.Subject.CommonName)
			}
		}
		if !bytes.Contains(data, []byte("-----BEGIN CERTIFICATE-----")) {
			return
		}
		for rest := data; ; {
			var block *pem.Block
			block, rest = pem.Decode(rest)
			if block == nil {
				break
			}
			if block.Type != "CERTIFICATE" {
				continue
			}
			c, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				continue
			}
			for _, r := range roots {
				if bytes.Equal(c.RawSubjectPublicKeyInfo, r.RawSubjectPublicKeyInfo) {
					t.Errorf("%s: contains PEM %q with the key of %q",
						path, c.Subject.CommonName, r.Subject.CommonName)
				}
			}
		}
	})
	if files == 0 {
		t.Error("no files found in rootfs")
	}
}

// TestRootfsGovulncheck runs govulncheck on every Go binary, and logs the
// results without failing.
func TestRootfsGovulncheck(t *testing.T) {
	root := rootfs(t)
	var binaries []string
	walkFiles(t, func(path string, data []byte) {
		if _, err := buildinfo.Read(bytes.NewReader(data)); err == nil {
			binaries = append(binaries, path)
		}
	})
	if len(binaries) == 0 {
		t.Fatal("no Go binaries found in rootfs")
	}
	for _, path := range binaries {
		cmd := exec.Command("go", "tool", "govulncheck", "-mode=binary", "-format=json",
			filepath.Join(root, path))
		out, err := cmd.Output()
		if err != nil {
			t.Logf("govulncheck %s: %v", path, err)
			continue
		}
		lines, err := summarizeGovulncheck(out)
		if err != nil {
			t.Logf("govulncheck %s: %v", path, err)
			continue
		}
		t.Logf("govulncheck %s: %d findings\n%s", path, len(lines), strings.Join(lines, "\n"))
	}
}

// summarizeGovulncheck returns one line per vulnerability and module from
// govulncheck's JSON output, considering only reachable vulnerable symbols
// like the default text output does.
func summarizeGovulncheck(out []byte) ([]string, error) {
	type frame struct {
		Module   string `json:"module"`
		Version  string `json:"version"`
		Function string `json:"function"`
	}
	type message struct {
		OSV *struct {
			ID      string `json:"id"`
			Summary string `json:"summary"`
		} `json:"osv"`
		Finding *struct {
			OSV          string  `json:"osv"`
			FixedVersion string  `json:"fixed_version"`
			Trace        []frame `json:"trace"`
		} `json:"finding"`
	}
	summaries := make(map[string]string)
	var lines []string
	seen := make(map[string]bool)
	d := json.NewDecoder(bytes.NewReader(out))
	for {
		var m message
		if err := d.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if m.OSV != nil {
			summaries[m.OSV.ID] = m.OSV.Summary
		}
		f := m.Finding
		if f == nil || len(f.Trace) == 0 || f.Trace[0].Function == "" {
			continue
		}
		mod := f.Trace[0].Module + "@" + f.Trace[0].Version
		if seen[f.OSV+" "+mod] {
			continue
		}
		seen[f.OSV+" "+mod] = true
		fixed := f.FixedVersion
		if fixed == "" {
			fixed = "no fix"
		}
		lines = append(lines, fmt.Sprintf("  %s %s -> %s: %s", f.OSV, mod, fixed, summaries[f.OSV]))
	}
	slices.Sort(lines)
	return lines, nil
}
