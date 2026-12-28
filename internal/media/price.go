package media

import (
	"fmt"
	"regexp"
	"strings"
)

// What X charges, in millionths of a dollar. See docs/api/x.md. limits.js works out the same estimate, and
// testdata/prices.json holds both to the same answers.
const (
	XPost    = 15_000
	XLink    = 200_000 // instead of XPost, for a post with a link in it
	XFile    = 15_000  // for each picture, GIF or video that is uploaded
	XAltText = 5_000   // for each picture
	XRead    = 5_000   // for each post that is read
	XLogin   = 10_000  // for asking who logged in
)

// X does not say what counts as a link, so any word with a dot and two letters after it does, such as youtu.be.
var maybeLink = regexp.MustCompile(`[\p{L}\p{M}\p{N}]\.[\p{L}\p{M}]{2,}`)

// XPrice is what X charges for making one post or reply.
func XPrice(text string) int64 {
	if linkPattern.MatchString(text) || maybeLink.MatchString(text) {
		return XLink
	}
	return XPost
}

// XCost is what a whole post costs, with its first reply.
func XCost(text, reply string, files, altTexts int) int64 {
	cost := XPrice(text) + XFile*int64(files) + XAltText*int64(altTexts)
	if strings.TrimSpace(reply) != "" {
		cost += XPrice(reply)
	}
	return cost
}

// Dollars writes an amount, with a third decimal only where it counts.
func Dollars(amount int64) string {
	return "$" + strings.TrimSuffix(fmt.Sprintf("%.3f", float64(amount)/1e6), "0")
}
