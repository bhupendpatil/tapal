package media

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/bhupendpatil/tapal/internal/post"
)

var igName = regexp.MustCompile(`^[A-Za-z0-9._]{1,30}$`)

// pollLimits: how long a choice can be, by platform. A platform that is missing has no polls that Tapal can make.
var pollLimits = map[string]int{"th": 25, "li": 30, "lp": 30}

// extras checks a link preview, a poll and the people on Instagram. limits.js says the same while the user writes.
func extras(platform string, o post.Options, text string, files []post.File) string {
	name, linkedIn := Platforms[platform].Name, platform == "li" || platform == "lp"
	if o.Link != "" && (linkedIn || platform == "fb") {
		u, err := url.Parse(o.Link)
		switch {
		case err != nil || u.Scheme != "https" && u.Scheme != "http" || !strings.Contains(u.Hostname(), ".") || u.User != nil:
			return "The link needs a whole web address, such as https://example.com."
		case len(files) > 0:
			return name + " shows either files or a link preview. Remove one of them."
		case linkedIn && o.Poll != nil:
			return "LinkedIn shows either a poll or a link preview. Remove one of them."
		case linkedIn && strings.TrimSpace(o.Title) == "":
			return "LinkedIn needs a title for the link."
		case linkedIn && utf8.RuneCountInString(strings.TrimSpace(o.Title)) > 399:
			return "The title of a LinkedIn link can have at most 399 characters."
		}
	}
	if o.Poll != nil {
		if why := pollProblem(platform, name, *o.Poll, text, files); why != "" {
			return why
		}
	}
	if platform != "ig" {
		return ""
	}
	switch {
	case len(o.Collaborators) > 3:
		return "Instagram takes at most 3 collaborators."
	case len(o.Collaborators) > 0 && o.Kind == "story":
		return "An Instagram Story cannot have collaborators. Remove them, or make it a normal post."
	case len(o.People) > 20:
		return "Instagram takes at most 20 tagged people."
	}
	for _, who := range slices.Concat(o.Collaborators, o.People) {
		if !igName.MatchString(who) {
			return fmt.Sprintf("%q is not an Instagram name. Use the name after the @.", who)
		}
	}
	return ""
}

func pollProblem(platform, name string, p post.Poll, text string, files []post.File) string {
	most, ok := pollLimits[platform]
	if !ok {
		return "Tapal can make polls only on Threads and LinkedIn. Leave out " + name + ", or give it its own version."
	}
	seen := map[string]bool{}
	for _, c := range p.Choices {
		c = strings.TrimSpace(c)
		long := utf8.RuneCountInString(c)
		if platform == "th" {
			long = len(c) // Threads counts an emoji, or a letter outside English, as several
		}
		switch {
		case c == "":
			return "A choice of the poll is empty."
		case long > most:
			return fmt.Sprintf("A choice of the poll can have at most %d characters on %s.", most, name)
		case seen[strings.ToLower(c)]:
			return "Two choices of the poll are the same."
		}
		seen[strings.ToLower(c)] = true
	}
	switch {
	case len(p.Choices) < 2 || len(p.Choices) > 4:
		return "A poll needs 2 to 4 choices."
	case len(files) > 0:
		return name + " takes a poll only without files. Remove one of them."
	case platform == "th":
		if strings.TrimSpace(text) == "" {
			return "Write the question of the poll as the text of the post."
		}
	case strings.TrimSpace(p.Question) == "":
		return "LinkedIn needs a question for the poll."
	case utf8.RuneCountInString(strings.TrimSpace(p.Question)) > 140:
		return "The question of a LinkedIn poll can have at most 140 characters."
	case !slices.Contains([]int{1, 3, 7, 14}, p.Days):
		return "Choose how long the LinkedIn poll runs."
	}
	return ""
}
