package main

import (
	"os"
	"runtime/debug"
	"strings"
	"testing"
)

func TestLoadEnv(t *testing.T) {
	path := t.TempDir() + "/.env"
	os.WriteFile(path, []byte("# note\r\nTAPAL_T1 = a=b#c \nTAPAL_T2=\"x y\"\nTAPAL_T3=file\n\nnonsense\n"), 0o600)
	t.Setenv("TAPAL_T3", "already set")
	t.Cleanup(func() { os.Unsetenv("TAPAL_T1"); os.Unsetenv("TAPAL_T2") })
	if err := loadEnv(path); err != nil {
		t.Fatal(err)
	}
	if a, b, c := os.Getenv("TAPAL_T1"), os.Getenv("TAPAL_T2"), os.Getenv("TAPAL_T3"); a != "a=b#c" || b != "x y" || c != "already set" {
		t.Fatal(a, b, c)
	}
}

func TestLoadEnvFromWindows(t *testing.T) {
	path := t.TempDir() + "/.env"
	os.WriteFile(path, []byte("\ufeffTAPAL_T4=pä$$ \\ %x% \"q\" #1\r\nTAPAL_T5=C:\\My files\\täpal #1\r\n"), 0o600)
	t.Cleanup(func() { os.Unsetenv("TAPAL_T4"); os.Unsetenv("TAPAL_T5") })
	if err := loadEnv(path); err != nil {
		t.Fatal(err)
	}
	if a, b := os.Getenv("TAPAL_T4"), os.Getenv("TAPAL_T5"); a != `pä$$ \ %x% "q" #1` || b != `C:\My files\täpal #1` {
		t.Fatal(a, b)
	}
	for _, bad := range []string{"\xff\xfeA\x00=\x00b\x00", "A=b\nB\x00=\x00c\x00", "TAPAL_PASSWORD=caf\xe9 au lait"} {
		os.WriteFile(path, []byte(bad), 0o600)
		if err := loadEnv(path); err == nil || !strings.Contains(err.Error(), "UTF-8") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestVersion(t *testing.T) {
	for in, want := range map[string]string{"v0.1.0": "tapal v0.1.0", "(devel)": "tapal, built without a version", "": "tapal, built without a version"} {
		if got := version(&debug.BuildInfo{Main: debug.Module{Version: in}}); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
	if version(nil) != "tapal, built without a version" {
		t.Error(version(nil))
	}
}

func TestMediaURL(t *testing.T) {
	for _, x := range [][3]string{
		{"", "", ""},
		{"", "https://tapal.example/", "https://tapal.example/files"},
		{"https://media.example", "https://tapal.example", "https://media.example"},
		{"", "http://192.168.1.20:8080", ""},
		{"", "https://tapal.example.ts.net", ""}, // private, unless its owner says otherwise
		{"https://tapal.example.ts.net:8443", "https://tapal.example.ts.net", "https://tapal.example.ts.net:8443"},
	} {
		if got := mediaURL(x[0], x[1]); got != x[2] {
			t.Errorf("%q and %q gave %q, want %q", x[0], x[1], got, x[2])
		}
	}
}

func TestBaseURL(t *testing.T) {
	for in, want := range map[string]string{"": "", " https://Tapal.example.com:443/ ": "https://tapal.example.com", "http://localhost:8080": "http://localhost:8080", "https://a.example:8443": "https://a.example:8443"} {
		if got, err := baseURL(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"tapal.example.com", "tapal.example.com:8080", "https://", "https://a.example/tapal", "ftp://a.example"} {
		if got, err := baseURL(in); err == nil {
			t.Errorf("%q was taken as %q", in, got)
		}
	}
}
