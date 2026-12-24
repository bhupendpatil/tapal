package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/store"
)

var errNoPassword = errors.New("set TAPAL_PASSWORD in .env to at least 8 characters")

// findSettings makes the program's own folder the working folder, unless there are settings already: a double-clicked program starts in the home folder on a Mac.
// If that folder has no settings either, it asks for a password and writes them.
func findSettings(program string, args []string, in io.Reader, out io.Writer) error {
	if settingsHere() {
		return nil
	}
	dir := filepath.Dir(program)
	hasEnv, hasExample := there(filepath.Join(dir, ".env")), there(filepath.Join(dir, ".env.example"))
	if hasEnv || hasExample {
		if len(args) > 1 { // the zip of a backup is named from the folder we are leaving
			var err error
			if args[1], err = filepath.Abs(args[1]); err != nil {
				return err
			}
		}
		if err := os.Chdir(dir); err != nil {
			return err
		}
	}
	if hasEnv || len(args) > 0 {
		return nil
	}
	// "go run" puts the program in a temporary folder, so the example can also be in the working folder.
	// Windows can start a program inside a zip, from a temporary folder that is emptied later.
	if !there(".env.example") || insideZip.MatchString(dir) {
		return errors.New("Tapal has no settings here. Unpack the whole download, then start Tapal from the folder that comes out. On a server, set TAPAL_PASSWORD and the other settings in the environment")
	}
	return firstStart(in, out)
}

var insideZip, ourLine = regexp.MustCompile(`(?i)\\appdata\\local\\temp\\[^\\]*\.zip`), regexp.MustCompile(`(?m)^\s*TAPAL_`)

// settingsHere says whether the working folder is the one to use. An .env there can also belong to another program.
func settingsHere() bool {
	if os.Getenv("TAPAL_PASSWORD") != "" || os.Getenv("TAPAL_DATA_DIR") != "" {
		return true
	}
	env, err := os.ReadFile(".env")
	if err != nil {
		return !errors.Is(err, os.ErrNotExist) // loadEnv says what is wrong with it
	}
	return !utf8.Valid(env) || ourLine.Match(bytes.TrimPrefix(env, []byte("\ufeff")))
}

func there(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist) // when unsure it is there, so nothing gets a second copy
}

var emptyPassword, emptyKey = regexp.MustCompile(`(?m)^TAPAL_PASSWORD=\r?$`), regexp.MustCompile(`(?m)^TAPAL_SECRET_KEY=\r?$`)

// firstStart writes .env from .env.example, with a password it asks for and a new key.
func firstStart(in io.Reader, out io.Writer) error {
	example, err := os.ReadFile(".env.example")
	if err != nil {
		return err
	}
	if !emptyPassword.Match(example) || !emptyKey.Match(example) {
		return errors.New(".env.example is not the one that came with Tapal. Copy it to .env and fill in TAPAL_PASSWORD, or unpack the download again")
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if posts, _ := filepath.Glob("data*/tapal.db"); len(posts) > 0 { // a new .env would start an empty Tapal beside them
		return fmt.Errorf("your posts are in %s, but the file .env with your password and keys is missing. Its name starts with a dot, so it may have been left behind when the folder was moved. Put it back, then start Tapal again. If it is lost, copy .env.example to .env, fill in TAPAL_PASSWORD, and set TAPAL_DATA_DIR to the folder with your posts", dir)
	}
	fmt.Fprintf(out, "\nWelcome to Tapal. Your posts and settings will be kept in this folder:\n%s\n\nUsed Tapal before? Then close this window, and put the new program in your old folder instead.\n\n", dir)
	password, err := askPassword(in, out)
	if err != nil {
		return err
	}
	env := emptyPassword.ReplaceAllLiteralString(string(example), "TAPAL_PASSWORD="+password)
	env = emptyKey.ReplaceAllLiteralString(env, "TAPAL_SECRET_KEY="+store.NewKey())
	f, err := os.OpenFile(".env", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(env)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(".env") // half a file would stop the next start from asking again
		return err
	}
	fmt.Fprint(out, "\nSaved. Tapal starts now and runs in this window, so keep it open. Once it is running, it shows the address to open in your browser.\n\n")
	return nil
}

func askPassword(in io.Reader, out io.Writer) (string, error) {
	lines := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "Choose a password for Tapal, with at least 8 characters, and press Enter.\nYou can see it while you type: ")
		if !lines.Scan() { // nobody is there to answer, such as on a server
			fmt.Fprintln(out)
			return "", errors.Join(lines.Err(), errNoPassword)
		}
		password := strings.TrimSpace(lines.Text())
		switch {
		case len(password) < 8:
			fmt.Fprint(out, "\nThat is too short.\n")
		case strings.ContainsAny(password, "\"'\\") || strings.ContainsFunc(password, func(r rune) bool { return !unicode.IsPrint(r) || r == unicode.ReplacementChar }):
			// .env gives these a meaning of their own, and so does systemd. An arrow key types a sign you cannot see, and an old terminal may not send UTF-8.
			fmt.Fprint(out, "\nPlease leave out quotes, backslashes and arrow keys.\n")
		default:
			return password, nil
		}
	}
}

// keyboard is where a person can type an answer. Anything else counts as empty, so Tapal does not wait for an answer that never comes.
func keyboard() io.Reader {
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return strings.NewReader("")
	}
	return os.Stdin
}
