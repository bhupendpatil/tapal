// Tapal is a small, self-hosted social post scheduler for one person.
package main

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // Windows and small containers have no time zones of their own
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/alert"
	"github.com/bhupendpatil/tapal/internal/linkedin"
	"github.com/bhupendpatil/tapal/internal/meta"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/public"
	"github.com/bhupendpatil/tapal/internal/schedule"
	"github.com/bhupendpatil/tapal/internal/store"
	"github.com/bhupendpatil/tapal/internal/web"
	"github.com/bhupendpatil/tapal/internal/x"
	"github.com/bhupendpatil/tapal/internal/youtube"
)

//go:embed GUIDE.md
var guide string

func main() {
	log.SetFlags(log.LstdFlags)
	if err := run(); err != nil {
		log.Print(err)
		holdWindow()
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "version" { // first, so that a broken .env does not hide it
		info, _ := debug.ReadBuildInfo()
		fmt.Println(version(info))
		return nil
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(program); err == nil {
		program = real
	}
	if err := findSettings(program, os.Args[1:], keyboard(), os.Stdout); err != nil {
		return err
	}
	if err := loadEnv(".env"); err != nil {
		return err
	}
	dir := cmp.Or(os.Getenv("TAPAL_DATA_DIR"), "data")
	full := dir // for the messages of backup and restore
	if abs, err := filepath.Abs(dir); err == nil {
		full = abs
	}
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "key":
		fmt.Println("TAPAL_SECRET_KEY=" + store.NewKey())
		return nil
	case len(args) == 0:
		return serve(dir)
	case len(args) == 2 && args[0] == "backup":
		if err := store.Backup(dir, args[1]); err != nil {
			return err
		}
		log.Printf("saved %s from the folder %s. Keep a copy of your .env as well: it is not inside.", args[1], full)
		return nil
	case len(args) == 2 && args[0] == "restore", len(args) == 3 && args[0] == "restore" && args[2] == "keep-schedule":
		if err := store.Restore(dir, args[1], time.Now(), len(args) == 3); err != nil {
			return err
		}
		if len(args) == 2 {
			log.Printf("Posts still to come are now drafts, so none goes out twice. If nothing was posted since this backup, you can keep them scheduled: move the folder %s away again, then run this command with keep-schedule at the end", full)
		}
		log.Print("If you post to X: what it cost since this backup is not counted any more. Compare with console.x.com, and lower your limit in Settings for the rest of this month.")
		log.Printf("restored into %s. Start Tapal, then check any posts marked \"Check this\".", full)
		return nil
	}
	return errors.New("usage: tapal | tapal version | tapal key | tapal backup <new file.zip> | tapal restore <file.zip> [keep-schedule]")
}

func serve(dir string) error {
	password := os.Getenv("TAPAL_PASSWORD")
	if len(password) < 8 {
		return errNoPassword
	}
	mode, says := "mock", "practice mode: nothing is really posted"
	switch os.Getenv("TAPAL_MOCK") {
	case "true":
	case "false":
		mode, says = "live", "posting for real"
	default:
		return errors.New("set TAPAL_MOCK in .env to true, to practise, or to false, to post for real")
	}
	var li *linkedin.App
	if id, secret := os.Getenv("LINKEDIN_CLIENT_ID"), os.Getenv("LINKEDIN_CLIENT_SECRET"); id != "" && secret != "" {
		li = linkedin.New(id, secret)
	}
	var page *linkedin.App
	if id, secret := os.Getenv("LINKEDIN_PAGE_CLIENT_ID"), os.Getenv("LINKEDIN_PAGE_CLIENT_SECRET"); id != "" && secret != "" {
		page = linkedin.NewPage(id, secret)
	}
	var fb *meta.App
	if id, token := os.Getenv("META_APP_ID"), os.Getenv("META_SYSTEM_USER_TOKEN"); id != "" && token != "" {
		fb = meta.New(id, token)
	}
	var th *meta.Threads
	if id, secret := os.Getenv("THREADS_APP_ID"), os.Getenv("THREADS_APP_SECRET"); id != "" && secret != "" {
		th = meta.NewThreads(id, secret)
		th.Results = os.Getenv("THREADS_RESULTS") == "yes"
	}
	xID, xSecret := os.Getenv("X_CLIENT_ID"), os.Getenv("X_CLIENT_SECRET")
	hasX := xID != "" && xSecret != ""
	ytID, ytSecret := os.Getenv("YOUTUBE_CLIENT_ID"), os.Getenv("YOUTUBE_CLIENT_SECRET")
	hasYT := ytID != "" && ytSecret != ""
	var links *public.Links
	base, err := baseURL(os.Getenv("TAPAL_BASE_URL"))
	if err != nil {
		return err
	}
	if to := mediaURL(os.Getenv("TAPAL_MEDIA_URL"), base); to != "" {
		var err error
		if links, err = public.New(to); err != nil {
			return err
		}
	}
	var tell func(context.Context, string) error
	if to := os.Getenv("TAPAL_ALERT_URL"); to != "" {
		send, err := alert.To(to)
		if err != nil {
			return err
		}
		tell = send
		if mode == "mock" {
			tell = func(ctx context.Context, text string) error { return send(ctx, "Practice mode. "+text) }
		}
	}
	if mode == "live" && (li == nil && page == nil && fb == nil && th == nil && !hasX && !hasYT) {
		return errors.New("to post for real, fill in the keys of a platform in .env: the guide shows how")
	}
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o700); err != nil {
		return err
	}

	// Taking the port first stops a second copy from touching posts the first one is sending.
	addr := cmp.Or(os.Getenv("TAPAL_ADDR"), "127.0.0.1:8080")
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("Tapal cannot use the address %s. Is it running already, in another window? If not, another program has this address: change 8080 to 8090 after TAPAL_ADDR in .env, and open Tapal with that number. The README shows how to open .env. (%w)", addr, err)
	}
	var files net.Listener
	if os.Getenv("TAPAL_MEDIA_URL") != "" { // without it, the files are under Tapal's own address
		if files, err = net.Listen("tcp", cmp.Or(os.Getenv("TAPAL_MEDIA_ADDR"), "127.0.0.1:8081")); err != nil {
			return err
		}
	}
	db, err := store.Open(filepath.Join(dir, "tapal.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.UseMode(mode); err != nil {
		return err
	}
	if err := store.AddAccounts(db); err != nil {
		return err
	}
	key := os.Getenv("TAPAL_SECRET_KEY")
	if key == "" {
		if key, err = db.OwnKey(filepath.Join(dir, "secret.key")); err != nil {
			return err
		}
	}
	vault, err := store.NewVault(key)
	if err != nil {
		return err
	}
	var xApp *x.App
	if hasX {
		xApp = x.New(xID, xSecret, db, vault)
	}
	var yt *youtube.App
	if hasYT {
		yt = youtube.New(ytID, ytSecret, db, vault)
	}
	var pub post.Publisher = schedule.Mock{}
	if mode == "live" {
		live := schedule.Live{}
		if li != nil {
			live["li"] = linkedin.NewPublisher(li, db, vault)
		}
		if page != nil {
			live["lp"] = linkedin.NewPublisher(page, db, vault)
		}
		if fb != nil {
			live["fb"] = meta.NewPublisher(fb, db, vault)
			live["ig"] = meta.NewInstagram(fb, db, vault, links)
		}
		if th != nil {
			live["th"] = meta.NewThreadsPublisher(th, db, vault, links)
		}
		if xApp != nil {
			live["x"] = x.NewPublisher(xApp)
		}
		if yt != nil {
			live["yt"] = youtube.NewPublisher(yt)
		}
		pub = live
	}
	pub = schedule.ByHand{Publisher: pub, Store: db}
	sched := &schedule.Scheduler{Store: db, Pub: pub, Now: time.Now, MediaDir: filepath.Join(dir, "media"), Alert: tell}
	if err := sched.Recover(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	site := &web.Web{Store: db, Password: password, MediaDir: filepath.Join(dir, "media"),
		Secure: strings.HasPrefix(base, "https://"),
		Base:   cmp.Or(base, fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port)),
		Live:   mode == "live", Guide: guide, LinkedIn: li, LinkedInPage: page, Facebook: fb, Threads: th, Links: links, Vault: vault, Alert: tell}
	site.Measures = func(platform string) bool { return schedule.Measures(pub, platform) != nil }
	site.AskNow = func(r context.Context, id int64) error {
		r, cancel := context.WithCancel(r)
		defer cancel()
		defer context.AfterFunc(ctx, cancel)() // never holds up a stop
		return sched.AskNow(r, id)
	}
	if xApp != nil { // a nil *x.App in there would not count as nil
		site.X = xApp
	}
	if yt != nil {
		site.YouTube = yt
	}
	srv := &http.Server{Handler: site.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web server: %v", err)
			stop()
		}
	}()
	if files != nil {
		// This one is open to the internet, so it does not wait long for anyone.
		media := &http.Server{Handler: links, ReadTimeout: 10 * time.Second, IdleTimeout: time.Minute}
		defer media.Close()
		go func() {
			if err := media.Serve(files); !errors.Is(err, http.ErrServerClosed) {
				log.Printf("public files: %v", err)
				stop()
			}
		}()
	}
	go func() {
		for hour := 0; ; hour++ {
			if err := store.CleanMedia(db, filepath.Join(dir, "media"), time.Now()); err != nil {
				log.Printf("cleaning up: %v", err)
			}
			if hour%24 == 0 {
				site.CheckLogins(ctx)
			}
			time.Sleep(time.Hour)
		}
	}()
	log.Printf("Tapal is running at http://%s (%s)", ln.Addr(), says)

	sched.Run(ctx) // returns after a stop signal, once posts being sent have finished
	end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(end)
}

// version comes from the Git tag, which Go puts into the program by itself.
func version(info *debug.BuildInfo) string {
	if info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "tapal, built without a version"
	}
	return "tapal " + info.Main.Version
}

// baseURL writes Tapal's own address the way browsers do, because it is compared with what they send.
func baseURL(s string) (string, error) {
	if s = strings.TrimSpace(s); s == "" {
		return "", nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.User != nil {
		return "", errors.New("TAPAL_BASE_URL has to be a whole address and nothing more, such as https://tapal.example.com")
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else {
		host = strings.TrimSuffix(host, ":80")
	}
	return u.Scheme + "://" + host, nil
}

// mediaURL is where platforms fetch files: an address of its own, or else Tapal's own.
// shortcut: of the private addresses only those of Tailscale are known, so with another one Instagram fails while posting; Check setup and the guide say how to be sure
func mediaURL(media, base string) string {
	u, err := url.Parse(base)
	if media != "" || err != nil || u.Scheme != "https" || strings.HasSuffix(u.Hostname(), ".ts.net") {
		return media
	}
	return strings.TrimRight(base, "/") + "/files"
}

// loadEnv reads KEY=value lines. Variables that are already set win.
func loadEnv(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 { // older Windows programs, and > in PowerShell
		return fmt.Errorf("%s is not saved as UTF-8: in Notepad, choose Save as, and UTF-8 as the encoding", path)
	}
	for line := range strings.Lines(strings.TrimPrefix(string(b), "\ufeff")) { // Notepad can add this mark
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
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
	return nil
}
