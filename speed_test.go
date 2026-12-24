//go:build !race

// The race detector makes everything many times slower and bigger, so this is only measured without it.
package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// Starts the real program on a data folder with 1,000 posts and 200 pictures, a few times. The best time counts, so a busy computer does not fail the test.
func TestStartsFastAndStaysSmall(t *testing.T) {
	dir := t.TempDir()
	program := filepath.Join(dir, "tapal.exe") // Windows needs the ending, the others do not mind it
	if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
		t.Skipf("cannot build Tapal here: %v\n%s", err, out)
	}
	fill(t, filepath.Join(dir, "data"))

	started, memory := time.Hour, 0
	for range 3 {
		took, mb := measure(t, program, dir)
		started = min(started, took)
		if memory == 0 || mb < memory {
			memory = mb
		}
	}
	t.Logf("start-up %v, idle memory %d MB", started, memory)
	if started > time.Second {
		t.Errorf("starting took %v, want under 1 second", started)
	}
	if memory >= 50 {
		t.Errorf("Tapal uses %d MB when idle, want under 50", memory)
	}
	if memory == 0 {
		t.Skipf("no ps command here to measure memory on %s", runtime.GOOS)
	}
}

func fill(t *testing.T, dir string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(dir, 0o700))
	db, err := store.Open(filepath.Join(dir, "tapal.db"))
	must(err)
	defer db.Close()
	must(store.AddAccounts(db))
	for i := range 200 {
		_, err := db.DB.Exec(`INSERT INTO media (file, name, kind, size) VALUES (?, 'photo.jpg', 'image', 1)`, fmt.Sprintf("%d.jpg", i))
		must(err)
	}
	for i := range 1000 {
		p := &post.Post{Date: time.Now().Add(time.Duration(i+1) * time.Hour), Text: "post text" + strings.Repeat(" words", 30), Acc: []string{"fb", "x"}, Media: []int64{int64(i%200 + 1)}}
		must(db.SavePost(p, false))
	}
}

// measure returns how long the program took to answer, and its memory in MB once the page has been used, or 0 if that cannot be told.
func measure(t *testing.T, program, dir string) (time.Duration, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0") // finds a free port
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	cmd := exec.Command(program)
	cmd.Dir = dir // has no .env, so nobody's real settings are used
	cmd.Env = []string{"TAPAL_PASSWORD=correct horse", "TAPAL_MOCK=true", "TAPAL_ADDR=" + addr, "SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
	var says strings.Builder
	cmd.Stderr = &says
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() { cmd.Process.Kill(); cmd.Wait() }
	defer stop()

	for {
		res, err := http.Get("http://" + addr + "/login")
		if err == nil {
			res.Body.Close()
			break
		}
		if time.Since(start) > 20*time.Second {
			stop()
			t.Fatalf("Tapal does not answer: %v\n%s", err, says.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	took := time.Since(start)

	jar, _ := cookiejar.New(nil)
	browser := http.Client{Jar: jar}
	for range 10 { // logs in and opens the page, as in normal use
		res, err := browser.PostForm("http://"+addr+"/login", url.Values{"password": {"correct horse"}})
		if err != nil {
			t.Fatal(err)
		}
		page, err := io.ReadAll(res.Body)
		res.Body.Close()
		if n := strings.Count(string(page), "post text"); err != nil || n != 1000 {
			t.Fatalf("the page has %d posts, want 1000: %v", n, err)
		}
	}
	time.Sleep(300 * time.Millisecond)
	out, err := exec.Command("ps", "-o", "rss=", "-p", fmt.Sprint(cmd.Process.Pid)).Output()
	if err != nil {
		return took, 0
	}
	kb, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return took, 0
	}
	return took, kb / 1024
}
