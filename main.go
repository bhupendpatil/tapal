// Tapal is a small, self-hosted social post scheduler for one person.
package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Windows and small containers have no time zones of their own
)

func main() {
	log.SetFlags(log.LstdFlags)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := loadEnv(".env"); err != nil {
		return err
	}
	dir := cmp.Or(os.Getenv("TAPAL_DATA_DIR"), "data")
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "key":
		fmt.Println("TAPAL_SECRET_KEY=" + newKey())
		return nil
	case len(args) == 0:
		return serve(dir)
	case len(args) == 2 && args[0] == "backup":
		if err := Backup(dir, args[1]); err != nil {
			return err
		}
		log.Printf("saved %s. Keep a copy of your .env as well: it is not inside.", args[1])
		return nil
	case len(args) == 2 && args[0] == "restore", len(args) == 3 && args[0] == "restore" && args[2] == "keep-schedule":
		if err := Restore(dir, args[1], time.Now(), len(args) == 3); err != nil {
			return err
		}
		if len(args) == 2 {
			log.Printf("Posts still to come are now drafts, so none goes out twice. If nothing was posted since this backup, restore it with: tapal restore %s keep-schedule", args[1])
		}
		log.Printf("restored into %s. Start Tapal, then check any posts marked \"Check this\".", dir)
		return nil
	}
	return errors.New("usage: tapal | tapal key | tapal backup <new file.zip> | tapal restore <file.zip> [keep-schedule]")
}

func serve(dir string) error {
	password := os.Getenv("TAPAL_PASSWORD")
	if len(password) < 8 {
		return errors.New("set TAPAL_PASSWORD in .env to at least 8 characters")
	}
	if os.Getenv("TAPAL_MOCK") != "true" {
		return errors.New("this version can only pretend to post: set TAPAL_MOCK=true in .env")
	}
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o700); err != nil {
		return err
	}

	// Taking the port first stops a second copy from touching posts the first one is sending.
	ln, err := net.Listen("tcp", cmp.Or(os.Getenv("TAPAL_ADDR"), "127.0.0.1:8080"))
	if err != nil {
		return err
	}
	store, err := OpenStore(filepath.Join(dir, "tapal.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	if err := store.UseMode("mock"); err != nil {
		return err
	}
	if err := addMockAccounts(store); err != nil {
		return err
	}
	sched := &Scheduler{store: store, pub: mockPublisher{}, now: time.Now, mediaDir: filepath.Join(dir, "media")}
	if err := sched.Recover(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	web := &Web{store: store, password: password, mediaDir: filepath.Join(dir, "media"),
		secure: strings.HasPrefix(os.Getenv("TAPAL_BASE_URL"), "https://"),
		base:   cmp.Or(strings.TrimRight(os.Getenv("TAPAL_BASE_URL"), "/"), fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port))}
	if id, secret := os.Getenv("LINKEDIN_CLIENT_ID"), os.Getenv("LINKEDIN_CLIENT_SECRET"); id != "" && secret != "" {
		web.linkedin = newLinkedIn(id, secret)
	}
	if key := os.Getenv("TAPAL_SECRET_KEY"); key != "" {
		if web.vault, err = newVault(key); err != nil {
			return err
		}
	}
	srv := &http.Server{Handler: web.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web server: %v", err)
			stop()
		}
	}()
	go func() {
		for {
			if err := CleanMedia(store, filepath.Join(dir, "media"), time.Now()); err != nil {
				log.Printf("cleaning up: %v", err)
			}
			time.Sleep(24 * time.Hour)
		}
	}()
	log.Printf("Tapal is running at http://%s (mock mode: nothing is really posted)", ln.Addr())

	sched.Run(ctx) // returns after a stop signal, once posts being sent have finished
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(end)
}

// loadEnv reads KEY=value lines. Variables that are already set win.
func loadEnv(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		key, val, ok := strings.Cut(strings.TrimSpace(lines.Text()), "=")
		if !ok || strings.HasPrefix(key, "#") {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		if n := len(val); n > 1 && (val[0] == '"' || val[0] == '\'') && val[n-1] == val[0] {
			val = val[1 : n-1]
		}
		if _, set := os.LookupEnv(key); !set {
			if err := os.Setenv(key, val); err != nil {
				return err
			}
		}
	}
	return lines.Err()
}
