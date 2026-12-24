// Release makes the files of a release in dist/. Run it from the top folder:
//
//	go run ./release          a try, with whatever is in the folder
//	go run ./release v0.1.0   stops if the program does not say that it is v0.1.0
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/macho"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

type target struct{ name, system, chip string }

var targets = []target{
	{"tapal-windows-amd64.zip", "windows", "amd64"},
	{"tapal-windows-arm64.zip", "windows", "arm64"},
	{"tapal-macos-arm64.zip", "darwin", "arm64"},
	{"tapal-macos-amd64.zip", "darwin", "amd64"},
	{"tapal-linux-amd64.tar.gz", "linux", "amd64"},
	{"tapal-linux-arm64.tar.gz", "linux", "arm64"},
}

type file struct {
	name string
	data []byte
	mode int64
}

func main() {
	log.SetFlags(0)
	want := ""
	if len(os.Args) > 1 {
		want = os.Args[1]
	}
	if err := run(want); err != nil {
		log.Fatal(err)
	}
}

func run(want string) error {
	if err := os.MkdirAll("dist", 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "tapal-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var sums strings.Builder
	for _, t := range targets {
		data, err := t.make(tmp, want)
		if err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		if err := os.WriteFile(filepath.Join("dist", t.name), data, 0o644); err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), t.name)
		log.Printf("%s %.1f MB", t.name, float64(len(data))/1e6)
	}
	return os.WriteFile(filepath.Join("dist", "checksums.txt"), []byte(sums.String()), 0o644)
}

func (t target) make(tmp, want string) ([]byte, error) {
	program := "tapal"
	if t.system == "windows" {
		program = "tapal.exe"
	}
	path := filepath.Join(tmp, program)
	build := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", path, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.system, "GOARCH="+t.chip)
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		return nil, err
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if want != "" && info.Main.Version != want {
		return nil, fmt.Errorf("the program says it is %q, not %q: build a clean copy of that Git tag", info.Main.Version, want)
	}
	if t.system == "darwin" && t.chip == "arm64" {
		if err := signed(path); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return t.pack(file{program, data, 0o755}, info)
}

func (t target) pack(program file, info *debug.BuildInfo) ([]byte, error) {
	files := []file{program}
	from := []string{".env.example", "README.md", "GUIDE.md", "LICENSE"}
	if t.system == "linux" {
		from = append(from, "deploy/tapal.service")
	}
	for _, f := range from {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		files = append(files, file{filepath.Base(f), data, 0o644})
	}
	legal, err := licences(info)
	if err != nil {
		return nil, err
	}
	files = append(files, file{"THIRD-PARTY.txt", legal, 0o644})
	if strings.HasSuffix(t.name, ".zip") {
		return zipped(files, commitTime(info))
	}
	return tarred(files, commitTime(info))
}

// signed makes sure of the signature that Go adds by itself: Macs with Apple's own chips refuse a program without one.
func signed(path string) error {
	f, err := macho.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const codeSignature = 0x1d // LC_CODE_SIGNATURE
	for _, l := range f.Loads {
		if f.ByteOrder.Uint32(l.Raw()) == codeSignature {
			return nil
		}
	}
	return errors.New("the program for Apple's chips is not signed")
}

// commitTime is used for every file, so the same code gives the same archives.
func commitTime(info *debug.BuildInfo) time.Time {
	for _, s := range info.Settings {
		if at, err := time.Parse(time.RFC3339, s.Value); s.Key == "vcs.time" && err == nil {
			return at.UTC()
		}
	}
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
}

func zipped(files []file, at time.Time) ([]byte, error) {
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range files {
		h := &zip.FileHeader{Name: "tapal/" + f.name, Method: zip.Deflate, Modified: at}
		h.SetMode(os.FileMode(f.mode)) // macOS needs to know what is a program
		w, err := z.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return out.Bytes(), err
}

func tarred(files []file, at time.Time) ([]byte, error) {
	var out bytes.Buffer
	g, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	w := tar.NewWriter(g)
	for _, f := range files {
		if err := w.WriteHeader(&tar.Header{Name: "tapal/" + f.name, Mode: f.mode, Size: int64(len(f.data)), ModTime: at}); err != nil {
			return nil, err
		}
		if _, err := w.Write(f.data); err != nil {
			return nil, err
		}
	}
	err = errors.Join(w.Close(), g.Close())
	return out.Bytes(), err
}

// licences collects the texts for everything that is in the program, as the program itself lists it.
func licences(info *debug.BuildInfo) ([]byte, error) {
	root, err := output("go", "env", "GOROOT")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString("Tapal contains the work of others, under the licences below.\n")
	// Homebrew keeps Go's licence one folder up.
	if err := addLicence(&out, "Go and its standard library, "+info.GoVersion, root, filepath.Dir(root)); err != nil {
		return nil, err
	}
	inside, err := filepath.Glob(filepath.Join(root, "src", "vendor", "golang.org", "x", "*"))
	if err != nil {
		return nil, err
	}
	for _, dir := range inside {
		if err := addLicence(&out, "golang.org/x/"+filepath.Base(dir)+", as part of Go", dir); err != nil {
			return nil, err
		}
	}
	for _, m := range info.Deps {
		m = cmp.Or(m.Replace, m)
		dir, err := output("go", "list", "-m", "-f", "{{.Dir}}", m.Path)
		if err != nil {
			return nil, err
		}
		if err := addLicence(&out, m.Path+" "+m.Version, dir); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// addLicence takes the texts from the first folder that has a licence.
func addLicence(out *bytes.Buffer, name string, dirs ...string) error {
	for _, dir := range dirs {
		files, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		starts := func(f os.DirEntry, with ...string) bool {
			return !f.IsDir() && slices.ContainsFunc(with, func(s string) bool { return strings.HasPrefix(strings.ToUpper(f.Name()), s) })
		}
		if !slices.ContainsFunc(files, func(f os.DirEntry) bool { return starts(f, "LICENSE", "LICENCE", "COPYING") }) {
			continue
		}
		for _, f := range files {
			if !starts(f, "LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS") {
				continue
			}
			text, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "\n%s\n%s (%s)\n\n%s\n", strings.Repeat("=", 72), name, f.Name(), bytes.TrimSpace(text))
		}
		return nil
	}
	return fmt.Errorf("%s has no licence text", name)
}

func output(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(out)), err
}
