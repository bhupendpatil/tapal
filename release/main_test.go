package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func TestArchives(t *testing.T) {
	t.Chdir("..")
	info := &debug.BuildInfo{GoVersion: "go1", Deps: []*debug.Module{{Path: "modernc.org/sqlite", Version: "v9"}}, Settings: []debug.BuildSetting{{Key: "vcs.time", Value: "2026-12-24T10:00:00Z"}}}
	for _, target := range targets {
		program := "tapal"
		if target.system == "windows" {
			program = "tapal.exe"
		}
		data, err := target.pack(file{program, []byte("the program"), 0o755}, info)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := target.pack(file{program, []byte("the program"), 0o755}, info); err != nil || !bytes.Equal(data, again) {
			t.Errorf("%s: the same files gave another archive: %v", target.name, err)
		}
		want := []string{program, ".env.example", "README.md", "GUIDE.md", "LICENSE", "THIRD-PARTY.txt"}
		if target.system == "linux" {
			want = append(want, "tapal.service")
		}
		names, legal := []string{}, ""
		see := func(name string, mode os.FileMode, r io.Reader) {
			t.Helper()
			b, err := io.ReadAll(r)
			if err != nil || len(b) == 0 {
				t.Errorf("%s: %s has %d bytes: %v", target.name, name, len(b), err)
			}
			if runs := mode&0o111 != 0; runs != (name == "tapal/"+program) {
				t.Errorf("%s: %s has mode %v", target.name, name, mode)
			}
			if name == "tapal/THIRD-PARTY.txt" {
				legal = string(b)
			}
			names = append(names, strings.TrimPrefix(name, "tapal/"))
		}
		if strings.HasSuffix(target.name, ".zip") {
			z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range z.File {
				r, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				see(f.Name, f.Mode(), r)
			}
		} else {
			g, err := gzip.NewReader(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			r := tar.NewReader(g)
			for {
				h, err := r.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				see(h.Name, h.FileInfo().Mode(), r)
			}
		}
		slices.Sort(names)
		slices.Sort(want)
		if !slices.Equal(names, want) {
			t.Errorf("%s holds %v, want %v", target.name, names, want)
		}
		for _, part := range []string{"Go and its standard library, go1 (LICENSE)", "golang.org/x/crypto, as part of Go", "modernc.org/sqlite v9 (LICENSE)", "modernc.org/sqlite v9 (LICENSE-SQLITE)"} {
			if !strings.Contains(legal, part) {
				t.Errorf("%s: no licence of %s", target.name, part)
			}
		}
	}
}

func TestNoLicenceStopsTheRelease(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/README.md", []byte("free, trust me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := addLicence(new(bytes.Buffer), "a module", dir); err == nil {
		t.Fatal("took a module without a licence")
	}
}
