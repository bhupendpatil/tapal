package main

import (
	"os"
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
