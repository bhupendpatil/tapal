package web

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bhupendpatil/tapal/internal/media"
	"github.com/bhupendpatil/tapal/internal/post"
	"github.com/bhupendpatil/tapal/internal/store"
)

// postedLog sends everything that went out as a table, newest first. It is built from what was
// really sent, because the post itself can be edited later.
func (w *Web) postedLog(rw http.ResponseWriter, r *http.Request) error {
	st, err := w.state()
	if err != nil {
		return err
	}
	place, zone := time.Local, "time zone of the computer running Tapal"
	if st.Zone != "" {
		if place, err = time.LoadLocation(st.Zone); err != nil {
			return err
		}
		zone = st.Zone
	}
	head, file := []string{"Date", "Time (" + zone + ")", "Idea", "Platform", "Kind", "Text", "Files", "Link", "First comment", "Is the comment out?", "Note", "Views", "Likes", "Comments", "Shares", "Saves", "Counted on"}, "tapal-posted-"
	if !w.Live {
		head, file = append(head, "Practice mode"), "tapal-practice-posts-"
	}
	var b bytes.Buffer
	b.WriteString("\ufeff") // without it, Excel gets everything but plain English letters wrong
	out := csv.NewWriter(&b)
	if err := out.Write(head); err != nil {
		return err
	}
	for _, row := range logRows(st, place) {
		if !w.Live {
			row = append(row, "Practice post, not really posted")
		}
		for i := range row {
			row[i] = safeCell(row[i])
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return err
	}
	rw.Header().Set("Content-Type", "text/csv; charset=utf-8")
	rw.Header().Set("Content-Disposition", `attachment; filename="`+file+time.Now().In(place).Format(time.DateOnly)+`.csv"`)
	_, err = rw.Write(b.Bytes())
	return ignoreClosed(err)
}

// safeCell stops a spreadsheet from running a text as a formula.
// shortcut: Excel holds 32,767 characters in a cell, split longer Facebook texts if anyone writes them
func safeCell(s string) string {
	if t := strings.TrimSpace(s); strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0]) {
		return "'" + s
	}
	return s
}

func logRows(st *State, place *time.Location) [][]string {
	platforms, ideas, files := map[string]string{}, map[int64]string{}, map[int64]Media{}
	for _, a := range st.Accounts {
		platforms[a.ID] = a.Platform
	}
	for _, i := range st.Ideas {
		ideas[i.ID] = i.Name
	}
	for _, m := range st.Media {
		files[m.ID] = m
	}
	type entry struct {
		at  time.Time
		row []string
	}
	var all []entry
	for _, p := range st.Posts {
		for _, acc := range p.Acc {
			t := p.Targets[acc]
			if t.Sent == nil && t.Status != store.Published {
				continue
			}
			if t.Sent == nil { // the user said it was there, before Tapal kept a copy then
				t.Sent = &post.Sent{At: p.Date, Text: p.Parts(acc, platforms[acc])[0].Text, Media: p.Media, Comment: p.Comment, Options: p.Options, More: p.Parts(acc, platforms[acc])[1:]}
				t.Error = strings.TrimSpace("Tapal kept no copy of what was sent, so this is the post as it is now. " + t.Error)
			}
			if t.Sent.At.After(time.Now().Add(time.Minute)) {
				continue // it waits in the scheduler of X
			}
			s, platform, at := *t.Sent, platforms[acc], t.Sent.At.In(place)
			parts, note := s.Parts(), t.Error
			var texts, names []string
			for _, part := range parts {
				texts = append(texts, part.Text)
				for _, id := range part.Media {
					names = append(names, cmp.Or(files[id].Name, "a deleted file"))
				}
			}
			kind := kindSent(platform, s, files)
			if t.Status != store.Published {
				total := len(p.Parts(acc, platform))
				kind = fmt.Sprintf("Chain, %d of %d parts", len(parts), total)
				note = strings.TrimSpace(fmt.Sprintf("Only the first %d of %d parts went out so far. %s", len(parts), total, note))
			}
			text, comment, there := strings.Join(texts, "\n\n"), s.Comment, ""
			if kind == "Story" {
				text, comment = "", "" // a Story has neither
			}
			if comment != "" {
				there = map[string]string{store.Published: "Yes", store.Failed: "No", store.Unknown: "Not sure"}[t.Comment]
				there = cmp.Or(there, "Not yet")
			}
			name := map[string]string{"li": "LinkedIn profile", "lp": "LinkedIn Page"}[platform]
			all = append(all, entry{s.At, append([]string{at.Format(time.DateOnly), at.Format("15:04"), ideas[p.Idea], cmp.Or(name, media.Platforms[platform].Name),
				kind, text, strings.Join(names, ", "), t.URL, comment, there, note}, results(t, place)...)})
		}
	}
	slices.SortStableFunc(all, func(a, b entry) int { return b.at.Compare(a.at) })
	rows := [][]string{}
	for _, e := range all {
		rows = append(rows, e.row)
	}
	return rows
}

// results leaves a cell empty where the platform does not tell.
func results(t post.Target, place *time.Location) []string {
	cells := make([]string, 6)
	for i, name := range []string{post.Views, post.Likes, post.Comments, post.Shares, post.Saves} {
		if n, ok := t.Stats[name]; ok {
			cells[i] = strconv.FormatInt(n, 10)
		}
	}
	if t.StatsAt > 0 {
		cells[5] = time.UnixMilli(t.StatsAt).In(place).Format(time.DateOnly)
	}
	return cells
}

func kindSent(platform string, s post.Sent, files map[int64]Media) string {
	var list []post.File
	for _, id := range s.Media {
		list = append(list, post.File{Kind: files[id].Kind, Ext: filepath.Ext(files[id].URL)})
	}
	if platform == "yt" {
		return "Video"
	}
	meta := platform == "fb" || platform == "ig"
	switch {
	case len(s.More) > 0:
		return fmt.Sprintf("Chain, %d parts", len(s.More)+1)
	case meta && s.Options.Kind == "story":
		return "Story"
	case meta && s.Options.Kind == "reel", platform == "ig" && len(list) == 1 && list[0].Kind == "video": // Instagram makes every lone video a Reel
		return "Reel"
	case (platform == "ig" || platform == "th") && len(list) > 1, media.IsCarousel(platform, s.Options, list):
		return "Carousel"
	}
	return "Post"
}
