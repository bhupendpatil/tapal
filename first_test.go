package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/bhupendpatil/tapal/internal/store"
)

// unpacked makes a folder like the one in a download, and starts the test in another one, without any settings.
func unpacked(t *testing.T) (program string) {
	t.Helper()
	for _, v := range os.Environ() {
		if name, val, _ := strings.Cut(v, "="); strings.HasPrefix(name, "TAPAL_") {
			t.Setenv(name, val) // puts it back after the test
			os.Unsetenv(name)
		}
	}
	example, err := os.ReadFile(".env.example")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "my apps", "tapal")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".env.example"), string(example))
	t.Chdir(t.TempDir())
	return filepath.Join(dir, "tapal")
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func workingIn(t *testing.T, want string) {
	t.Helper()
	a, err := os.Stat(".")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(want)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) {
		dir, _ := os.Getwd()
		t.Fatalf("works in %s, want %s", dir, want)
	}
}

func TestFirstStart(t *testing.T) {
	program := unpacked(t)
	dir := filepath.Dir(program)
	var out bytes.Buffer
	typed := "short\n\"quoted pass\"\nback\\slash\narrow\x1b[Dkeys\nlatin \xe9 letters\n  $1 correct=horse#é  \r\n"
	if err := findSettings(program, nil, strings.NewReader(typed), &out); err != nil {
		t.Fatal(err)
	}
	workingIn(t, dir)
	if n := strings.Count(out.String(), "Choose a password"); n != 6 {
		t.Errorf("asked %d times, want 6:\n%s", n, &out)
	}
	if info, err := os.Stat(".env"); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}

	for _, line := range strings.Split(read(t, ".env.example"), "\n") { // so loadEnv leaves nothing behind
		if name, _, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(name, "#") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	if err := loadEnv(".env"); err != nil {
		t.Fatal(err)
	}
	password, key := os.Getenv("TAPAL_PASSWORD"), os.Getenv("TAPAL_SECRET_KEY")
	if password != "$1 correct=horse#é" {
		t.Errorf("the password became %q", password)
	}
	if _, err := store.NewVault(key); err != nil {
		t.Error(err)
	}
	if strings.Contains(out.String(), key) || strings.Contains(out.String(), "horse") {
		t.Error("a secret was printed")
	}
	if a, b := strings.Count(read(t, ".env.example"), "\n"), strings.Count(read(t, ".env"), "\n"); a != b {
		t.Errorf(".env has %d lines, the example %d", b, a)
	}
	if os.Getenv("TAPAL_ADDR") != "127.0.0.1:8080" || os.Getenv("TAPAL_MOCK") != "true" {
		t.Error("a first start has to stay on this computer, in practice mode")
	}
}

func TestLaterStartsKeepTheSettings(t *testing.T) {
	program := unpacked(t)
	dir := filepath.Dir(program)
	write(t, filepath.Join(dir, ".env"), "TAPAL_PASSWORD=\n") // even an unfinished one is the user's
	if err := findSettings(program, nil, strings.NewReader("another password\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	workingIn(t, dir)
	if got := read(t, ".env"); got != "TAPAL_PASSWORD=\n" {
		t.Errorf(".env was changed to %q", got)
	}
	if err := firstStart(strings.NewReader("another password\n"), io.Discard); !errors.Is(err, os.ErrExist) {
		t.Errorf("writing over .env: %v", err)
	}
	if got := read(t, ".env"); got != "TAPAL_PASSWORD=\n" {
		t.Errorf(".env was changed to %q", got)
	}
}

func TestExistingSetupsStayWhereTheyAre(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		".env in the working folder":  func(t *testing.T) { write(t, ".env", "TAPAL_PASSWORD=old password\n") },
		"settings in the environment": func(t *testing.T) { t.Setenv("TAPAL_DATA_DIR", "./data") },
	} {
		t.Run(name, func(t *testing.T) {
			program := unpacked(t)
			write(t, filepath.Join(filepath.Dir(program), ".env"), "TAPAL_PASSWORD=not this one\n")
			here, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			setup(t)
			args := []string{"backup", "a.zip"}
			if err := findSettings(program, args, strings.NewReader(""), io.Discard); err != nil {
				t.Fatal(err)
			}
			workingIn(t, here)
			if args[1] != "a.zip" {
				t.Error(args)
			}
		})
	}
}

func TestAnotherProgramsSettingsDoNotCount(t *testing.T) {
	program := unpacked(t)
	write(t, ".env", "OTHER_KEY=1\n# TAPAL_PASSWORD=no\n")
	t.Setenv("TAPAL_ADDR", "127.0.0.1:8090")
	if err := findSettings(program, nil, strings.NewReader("a long password\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	workingIn(t, filepath.Dir(program))
	if !strings.Contains(read(t, ".env"), "TAPAL_PASSWORD=a long password\n") {
		t.Error("no settings next to the program")
	}
}

func TestPostsWithoutSettings(t *testing.T) {
	program := unpacked(t)
	data := filepath.Join(filepath.Dir(program), "data-live")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(data, "tapal.db"), "posts")
	if err := findSettings(program, nil, strings.NewReader("a long password\n"), io.Discard); err == nil || !strings.Contains(err.Error(), "your posts are in") {
		t.Error(err)
	}
	if there(".env") {
		t.Error("it started an empty Tapal beside the posts")
	}
}

func TestCommandsUseTheProgramsFolder(t *testing.T) {
	program := unpacked(t)
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"restore", "a.zip"}
	if err := findSettings(program, args, strings.NewReader("a long password\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	workingIn(t, filepath.Dir(program))
	if args[1] != filepath.Join(here, "a.zip") {
		t.Errorf("the zip became %s", args[1])
	}
	if there(".env") {
		t.Error("a command made settings")
	}
}

func TestNobodyToAsk(t *testing.T) {
	program := unpacked(t)
	if err := findSettings(program, nil, strings.NewReader(""), io.Discard); !errors.Is(err, errNoPassword) {
		t.Error(err)
	}
	if there(".env") {
		t.Error("it made settings without a password")
	}
}

func TestProgramOnItsOwn(t *testing.T) {
	program := unpacked(t)
	os.Remove(filepath.Join(filepath.Dir(program), ".env.example"))
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := findSettings(program, nil, strings.NewReader("a long password\n"), io.Discard); err == nil || !strings.Contains(err.Error(), "Unpack") {
		t.Error(err)
	}
	workingIn(t, here)
	if there(".env") {
		t.Error("it made settings in a folder that is not Tapal's")
	}

	// "go run", with the example in the working folder
	write(t, ".env.example", "TAPAL_PASSWORD=\r\nTAPAL_SECRET_KEY=\r\n")
	if err := findSettings(program, nil, strings.NewReader("a long password\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	workingIn(t, here)
	if !strings.HasPrefix(read(t, ".env"), "TAPAL_PASSWORD=a long password\nTAPAL_SECRET_KEY=") {
		t.Error("the settings are not in the working folder")
	}
}

func TestStartedInsideAZip(t *testing.T) {
	unpacked(t)
	dir := `C:\Users\me\AppData\Local\Temp\Temp1_tapal.zip\tapal`
	if runtime.GOOS == "windows" {
		t.Skip("cannot make this folder here")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil { // on other systems, one folder with an odd name
		t.Fatal(err)
	}
	write(t, dir+"/.env.example", "TAPAL_PASSWORD=\nTAPAL_SECRET_KEY=\n")
	if err := findSettings(dir+"/tapal", nil, strings.NewReader("a long password\n"), io.Discard); err == nil || !strings.Contains(err.Error(), "Unpack") {
		t.Error(err)
	}
	if there(".env") {
		t.Error("it made settings in a folder that is emptied later")
	}
}

func TestSomeoneElsesExample(t *testing.T) {
	program := unpacked(t)
	write(t, filepath.Join(filepath.Dir(program), ".env.example"), "DATABASE_URL=\n")
	if err := findSettings(program, nil, strings.NewReader("a long password\n"), io.Discard); err == nil || there(".env") {
		t.Error("it used the example of another program", err)
	}
}
