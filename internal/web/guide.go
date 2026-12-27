package web

import (
	"html"
	"regexp"
	"strings"
)

var (
	codeMark  = regexp.MustCompile("`([^`]+)`")
	boldMark  = regexp.MustCompile(`\*\*(.+?)\*\*`)
	linkMark  = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	fileLink  = regexp.MustCompile(`href="([A-Z]+\.md)`)
	notInSlug = regexp.MustCompile(`[^a-z0-9 -]`)
	partMark  = regexp.MustCompile(`<(h[23]) id="([^"]+)">(.*)</h[23]>`)
	numbered  = regexp.MustCompile(`^\d+\. `)
)

// guideHTML turns GUIDE.md into a web page, so there is one guide to keep up to date.
// shortcut: only the Markdown that GUIDE.md uses, each paragraph and list item on one line; use a library if it needs more
func guideHTML(md string) string {
	var out strings.Builder
	open := "" // the list, table or code block we are in
	enter := func(tag, start string) {
		if open == tag {
			return
		}
		if open != "" {
			out.WriteString("</" + open + ">\n")
		}
		open = tag
		out.WriteString(start)
	}
	for line := range strings.Lines(md) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "```") {
			if open == "pre" {
				enter("", "")
			} else {
				enter("pre", `<pre tabindex="0">`)
			}
			continue
		}
		if open == "pre" {
			out.WriteString(html.EscapeString(line) + "\n")
			continue
		}
		hashes := len(line) - len(strings.TrimLeft(line, "#"))
		switch {
		case line == "":
			enter("", "")
		case hashes > 0:
			enter("", "")
			tag, title := "h"+string(rune('0'+hashes)), strings.TrimSpace(line[hashes:])
			if hashes > 3 { // small headings can share a name, and nothing links to them
				out.WriteString("<" + tag + ">" + inline(title) + "</" + tag + ">\n")
				continue
			}
			slug := strings.ReplaceAll(notInSlug.ReplaceAllString(strings.ToLower(title), ""), " ", "-") // as GitHub does
			out.WriteString("<" + tag + ` id="` + slug + `">` + inline(title) + "</" + tag + ">\n")
		case strings.HasPrefix(line, "- [ ] "):
			enter("ul", "<ul>\n")
			out.WriteString(`<li class="tick"><label><input type="checkbox"> ` + inline(line[6:]) + "</label></li>\n")
		case strings.HasPrefix(line, "- "):
			enter("ul", "<ul>\n")
			out.WriteString("<li>" + inline(line[2:]) + "</li>\n")
		case numbered.MatchString(line):
			enter("ol", "<ol>\n")
			out.WriteString("<li>" + inline(numbered.ReplaceAllString(line, "")) + "</li>\n")
		case strings.HasPrefix(line, "|---"):
		case strings.HasPrefix(line, "|"):
			cell := "td"
			if open != "table" {
				cell = "th"
			}
			enter("table", `<table tabindex="0">`+"\n")
			out.WriteString("<tr>")
			for _, c := range strings.Split(strings.Trim(line, "|"), "|") {
				out.WriteString("<" + cell + ">" + inline(strings.TrimSpace(c)) + "</" + cell + ">")
			}
			out.WriteString("</tr>\n")
		default:
			enter("", "")
			out.WriteString("<p>" + inline(line) + "</p>\n")
		}
	}
	enter("", "")
	return out.String()
}

// contents lists the chapters and their parts, to show beside the guide.
func contents(page string) string {
	var out strings.Builder
	for _, m := range partMark.FindAllStringSubmatch(page, -1) {
		out.WriteString(`<li class="` + m[1] + `"><a href="#` + m[2] + `">` + m[3] + "</a></li>\n")
	}
	return "<ul>\n" + out.String() + "</ul>"
}

func inline(s string) string {
	s = codeMark.ReplaceAllString(html.EscapeString(s), "<code>$1</code>")
	s = linkMark.ReplaceAllString(s, `<a href="$2">$1</a>`)
	s = boldMark.ReplaceAllString(s, "<strong>$1</strong>")
	s = fileLink.ReplaceAllString(s, `href="https://github.com/bhupendpatil/tapal/blob/HEAD/$1`)
	return strings.ReplaceAll(s, `<a href="http`, `<a target="_blank" rel="noopener" href="http`) // an installed app has no back button
}
