// Package folder reads ideas from folders on disk.
package folder

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Idea is one idea read from a folder with a subfolder for each platform. See PLAN.md, section 6.
type Idea struct {
	Folder string     `json:"folder"`
	Name   string     `json:"name"`
	Notes  string     `json:"notes"`
	Posts  []IdeaPost `json:"posts"`
	Left   []string   `json:"left"` // what was not used, so nothing is lost silently
}

type IdeaPost struct {
	Platform string            `json:"platform"` // fb, ig, th, li, lp, x or yt
	Kind     string            `json:"kind"`     // post, reel or story
	At       time.Time         `json:"at"`
	HasTime  bool              `json:"hasTime"` // false: only the day is known
	Text     string            `json:"text"`
	Comment  string            `json:"comment"`
	Files    []string          `json:"files"` // paths inside the folder, in order
	Cover    string            `json:"cover"`
	Alt      map[string]string `json:"alt"` // by file
	Title    string            `json:"title"`
	Topic    string            `json:"topic"`
}

var (
	platformFolders = [][2]string{{"linkedin", "li"}, {"linkedin-page", "lp"}, {"instagram", "ig"}, {"facebook", "fb"}, {"threads", "th"}, {"x", "x"}, {"youtube", "yt"}}

	headingLine = regexp.MustCompile(`^#{1,6}\s+(.*)`)
	pageHeading = regexp.MustCompile(`(?i)^company page`)
	labelLine   = regexp.MustCompile(`^\*\*([^*]+?):?\*\*:?\s*(.*)$|^(?i:(first comment|reply|alt text)):\s*(.*)$`)
	listItem    = regexp.MustCompile(`^[-*]\s+(?:\*\*)?([^:*]{1,60}):(?:\*\*)?\s*(.*)`)
	lastNumber  = regexp.MustCompile(`(\d+)$`)
	folderDate  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[-_ ]*(.*)`)
	tableRow    = regexp.MustCompile(`^\|\s*\**(\d{1,2}:\d{2}(?:\s*[AaPp]\.?[Mm]\.?)?)\**\s*\|\s*\**([^|*]+?)\**\s*\|(.*)`)
	whenLine    = regexp.MustCompile(`When:\s*(?:[A-Za-z]{3,9},?\s+)?(?:(\d{1,2})\s+([A-Za-z]{3})[a-z]*,?\s+)?(\d{1,2}:\d{2}(?:\s*[AaPp]\.?[Mm]\b)?)`)
	titleText   = regexp.MustCompile(`(?m)Title:\s*["“]([^"”]+)["”]|^(?:[-*]\s+)?\**Title:\**[ \t]*([^"“\s].*)$`)
	topicText   = regexp.MustCompile(`(?i)topic(?: tag)?:\s*\**([^*.\n]{1,50})`)
	isVideo     = regexp.MustCompile(`(?i)\.(mp4|mov|webm)$`)
	isImage     = regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp)$`)
)

// titleIn finds a title, with or without quotes.
func titleIn(text string) string {
	t := titleText.FindStringSubmatch(text)
	if t == nil {
		return ""
	}
	return strings.TrimSpace(cmp.Or(t[1], strings.TrimRight(t[2], "* ")))
}

// ReadIdea reads the folder dir of fsys. It changes nothing.
func ReadIdea(fsys fs.FS, dir string, loc *time.Location) (*Idea, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	m := folderDate.FindStringSubmatch(path.Base(dir))
	if m == nil {
		return nil, fmt.Errorf("%s does not start with a date, such as 2027-01-15", path.Base(dir))
	}
	day, err := time.ParseInLocation(time.DateOnly, m[1], loc)
	if err != nil {
		return nil, fmt.Errorf("%s does not start with a real date", path.Base(dir))
	}
	idea := &Idea{Folder: path.Base(dir), Posts: []IdeaPost{}, Left: []string{}, Name: strings.ReplaceAll(m[2], "-", " ")}
	folders := map[string]bool{}
	for _, e := range entries {
		known := slices.ContainsFunc(platformFolders, func(f [2]string) bool { return f[0] == e.Name() })
		folders[e.Name()] = e.IsDir() && known
		if !folders[e.Name()] && e.Name() != "post.md" && !strings.HasPrefix(e.Name(), ".") {
			idea.Left = append(idea.Left, e.Name())
		}
	}

	times, title := map[string]string{}, ""
	if data, err := fs.ReadFile(fsys, path.Join(dir, "post.md")); err == nil {
		notes := false
		for i, line := range splitLines(bytes.TrimLeft(data, "\ufeff \r\n")) {
			if h := headingLine.FindStringSubmatch(line); h != nil {
				if i == 0 {
					idea.Name = h[1]
				}
				notes = strings.HasPrefix(strings.ToLower(h[1]), "before posting")
			} else if notes {
				idea.Notes += line + "\n"
			}
			if row := tableRow.FindStringSubmatch(line); row != nil {
				p := platformNamed(row[2])
				if p == "" {
					idea.Left = append(idea.Left, row[1]+" "+row[2])
				} else if times[p] == "" {
					times[p] = row[1]
				}
				if t := titleText.FindStringSubmatch(row[3]); t != nil && p == "li" {
					title = t[1]
				}
			}
		}
		idea.Notes = strings.TrimSpace(idea.Notes)
	}

	for _, f := range platformFolders {
		if !folders[f[0]] {
			continue
		}
		base, left, err := readFiles(fsys, path.Join(dir, f[0]), f[1])
		if err != nil {
			return nil, err
		}
		for _, l := range left {
			idea.Left = append(idea.Left, f[0]+"/"+l)
		}
		data, err := fs.ReadFile(fsys, path.Join(dir, f[0], "caption.md"))
		if err != nil {
			data = nil // a Story needs no caption
		}
		own, page := splitPage(splitLines(data))
		type section struct {
			platform string
			lines    []string
		}
		sections := []section{{f[1], own}}
		if f[1] == "li" && page != nil && !folders["linkedin-page"] {
			sections = append(sections, section{"lp", page})
		}
		ownAlt, pageAlt := readAlt(own, base.Files), readAlt(page, base.Files)
		for _, s := range sections {
			p := base
			p.Platform = s.platform
			p.Text, p.Comment = readCaption(s.lines)
			if p.Text == "" && (len(sections) > 1 || len(p.Files) == 0) {
				continue // the words are only for the company page, or there is nothing at all
			}
			p.Alt = ownAlt
			if len(ownAlt) == 0 || s.platform == "lp" && len(pageAlt) > 0 {
				p.Alt = pageAlt
			}
			// Quoted lines are the post itself, where "When:" can be about an event.
			all := strings.Join(slices.DeleteFunc(slices.Clone(s.lines), func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), ">") }), "\n")
			if t := topicText.FindStringSubmatch(all); t != nil && p.Platform == "th" {
				p.Topic = strings.TrimSpace(t[1])
			}
			if len(p.Files) == 1 && strings.HasSuffix(strings.ToLower(p.Files[0]), ".pdf") {
				title = cmp.Or(titleIn(all), title)
				p.Title = title
			}
			if p.Platform == "yt" {
				p.Title = cmp.Or(titleIn(all), idea.Name)
			}
			p.At, p.HasTime = when(all, times[p.Platform], day)
			idea.Posts = append(idea.Posts, p)
		}
	}
	borrowVideoAlt(idea.Posts)
	return idea, nil
}

func splitLines(data []byte) []string {
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func platformNamed(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(s, "linkedin") && strings.Contains(s, "page"):
		return "lp"
	case strings.HasPrefix(s, "linkedin"):
		return "li"
	case strings.HasPrefix(s, "instagram"):
		return "ig"
	case strings.HasPrefix(s, "facebook"):
		return "fb"
	case strings.HasPrefix(s, "threads"):
		return "th"
	case strings.HasPrefix(s, "youtube"):
		return "yt"
	case s == "x" || strings.HasPrefix(s, "x "):
		return "x"
	}
	return ""
}

// readFiles sorts out what is attached: covers, Stories, and pictures that belong elsewhere.
func readFiles(fsys fs.FS, dir, platform string) (p IdeaPost, left []string, err error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return p, nil, err
	}
	var files, stories []string
	video := ""
	for _, e := range entries {
		name := e.Name()
		ext := strings.ToLower(path.Ext(name))
		switch {
		case name == "caption.md" || strings.HasPrefix(name, "."):
		case e.IsDir() || !isVideo.MatchString(name) && !isImage.MatchString(name) && ext != ".pdf":
			left = append(left, name)
		case strings.HasPrefix(name, "story"):
			stories = append(stories, name)
		default:
			files = append(files, name)
			if isVideo.MatchString(name) && video == "" {
				video = name
			}
		}
	}
	p.Kind = "post"
	if len(files) == 0 && len(stories) > 0 && (platform == "ig" || platform == "fb") {
		p.Kind, files = "story", stories
	} else {
		left = append(left, stories...)
	}
	isCover := func(f string) bool { return isImage.MatchString(f) && strings.Contains(strings.ToLower(f), "cover") }
	slices.SortStableFunc(files, func(a, b string) int {
		if isCover(a) != isCover(b) {
			if isCover(a) {
				return -1
			}
			return 1
		}
		return naturalOrder(a, b)
	})
	if video != "" {
		if i := slices.IndexFunc(files, isCover); i >= 0 {
			p.Cover = path.Join(dir, files[i])
			files = slices.Delete(files, i, i+1)
		}
		if len(files) == 1 && p.Kind == "post" && (platform == "ig" || platform == "fb") {
			p.Kind = "reel"
		}
	}
	for _, f := range files {
		p.Files = append(p.Files, path.Join(dir, f))
	}
	return p, left, nil
}

// naturalOrder puts slide-2 before slide-10.
func naturalOrder(a, b string) int {
	na, nb := strings.TrimSuffix(a, path.Ext(a)), strings.TrimSuffix(b, path.Ext(b))
	da, db := lastNumber.FindString(na), lastNumber.FindString(nb)
	if da != "" && db != "" && strings.TrimSuffix(na, da) == strings.TrimSuffix(nb, db) {
		x, _ := strconv.Atoi(da)
		y, _ := strconv.Atoi(db)
		if x != y {
			return cmp.Compare(x, y)
		}
	}
	return strings.Compare(a, b)
}

// splitPage separates the words for a LinkedIn Page from the ones for the profile.
func splitPage(lines []string) (own, page []string) {
	for i, line := range lines {
		if h := headingLine.FindStringSubmatch(line); h != nil && pageHeading.MatchString(h[1]) {
			return lines[:i], lines[i:]
		}
	}
	return lines, nil
}

func label(line string) (name, rest string, ok bool) {
	m := labelLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return strings.ToLower(m[1] + m[3]), strings.TrimSpace(m[2] + m[4]), true
}

// readCaption returns the first quoted block, or without quotes the words before the first heading or label.
func readCaption(lines []string) (text, comment string) {
	text = firstQuote(lines)
	if text == "" {
		var plain []string
		for i, line := range lines {
			_, _, isLabel := label(line)
			if isLabel || headingLine.MatchString(line) {
				if i == 0 || strings.TrimSpace(strings.Join(plain, "")) == "" && !isLabel {
					continue // the title of the file
				}
				break
			}
			if !whenLine.MatchString(line) && !topicText.MatchString(line) && !titleText.MatchString(line) {
				plain = append(plain, line)
			}
		}
		// A company page section or a heading's instructions are not a caption.
		if len(lines) > 0 && !headingLine.MatchString(lines[0]) {
			text = strings.TrimSpace(strings.Join(plain, "\n"))
		}
	}
	for i, line := range lines {
		name, rest, ok := label(line)
		if ok && (strings.Contains(name, "comment") || strings.Contains(name, "reply")) && !strings.Contains(name, "no first comment") {
			if rest == "" {
				rest = firstQuote(lines[i+1:])
			}
			return text, rest
		}
	}
	return text, ""
}

// firstQuote joins the first lines that start with ">". A gap inside the quote is kept as an empty line.
func firstQuote(lines []string) string {
	var out []string
	for _, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, ">"):
			out = append(out, strings.TrimSpace(strings.TrimPrefix(t, ">")))
		case t == "" && len(out) > 0:
			out = append(out, "")
		case len(out) > 0:
			return strings.TrimSpace(strings.Join(out, "\n"))
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// readAlt reads the first alt text section: a list with one entry per file, or one paragraph.
func readAlt(lines []string, files []string) map[string]string {
	start, first := -1, ""
	for i, line := range lines {
		name, rest, ok := label(line)
		if h := headingLine.FindStringSubmatch(line); h != nil {
			name, ok = strings.ToLower(h[1]), true
		}
		if ok && strings.HasPrefix(name, "alt text") {
			start, first = i+1, rest
			break
		}
	}
	if start < 0 {
		return nil
	}
	var entries [][2]string // name of the file or slide, description
	if first != "" {
		entries = append(entries, [2]string{"", first})
	}
	for _, line := range lines[start:] {
		if _, _, isLabel := label(line); isLabel || headingLine.MatchString(line) || strings.HasPrefix(line, ">") {
			break
		}
		if m := listItem.FindStringSubmatch(line); m != nil {
			entries = append(entries, [2]string{m[1], m[2]})
		} else if t := strings.TrimSpace(line); t != "" {
			if len(entries) == 0 {
				entries = append(entries, [2]string{})
			}
			e := &entries[len(entries)-1]
			e[1] = strings.TrimSpace(e[1] + " " + t)
		}
	}
	out := map[string]string{}
	for i, e := range entries {
		at := slices.IndexFunc(files, func(f string) bool { return e[0] != "" && path.Base(f) == strings.Trim(e[0], "` ") })
		if n := lastNumber.FindString(e[0]); at < 0 && n != "" {
			at, _ = strconv.Atoi(n)
			at--
		} else if at < 0 {
			at = i
		}
		if at >= 0 && at < len(files) && e[1] != "" {
			out[files[at]] = e[1]
		}
	}
	return out
}

func when(caption, table string, day time.Time) (time.Time, bool) {
	clock, d := table, day
	if m := whenLine.FindStringSubmatch(caption); m != nil {
		clock = m[3]
		if month, err := time.Parse("Jan", m[2]); m[1] != "" && err == nil {
			n, _ := strconv.Atoi(m[1])
			d = time.Date(day.Year(), month.Month(), n, 0, 0, 0, 0, day.Location())
			if d.Before(day.AddDate(0, -6, 0)) {
				d = d.AddDate(1, 0, 0) // "2 Jan" in a December folder
			} else if d.After(day.AddDate(0, 6, 0)) {
				d = d.AddDate(-1, 0, 0) // "30 Dec" in a January folder
			}
		}
	}
	clock = strings.ToUpper(strings.NewReplacer(" ", "", ".", "").Replace(clock))
	t, err := time.Parse("15:04", clock)
	if err != nil {
		t, err = time.Parse("3:04PM", clock)
	}
	if err != nil {
		return d, false
	}
	return time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, day.Location()), true
}

// borrowVideoAlt gives a Threads video the description written for the same film elsewhere.
func borrowVideoAlt(posts []IdeaPost) {
	lone := func(p IdeaPost) bool { return len(p.Files) == 1 && isVideo.MatchString(p.Files[0]) }
	from := slices.IndexFunc(posts, func(p IdeaPost) bool { return lone(p) && len(p.Alt) == 1 })
	for i, p := range posts {
		if from >= 0 && p.Platform == "th" && lone(p) && len(p.Alt) == 0 {
			posts[i].Alt = map[string]string{p.Files[0]: posts[from].Alt[posts[from].Files[0]]}
		}
	}
}
