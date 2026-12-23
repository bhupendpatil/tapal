package media

import "strings"

// What X charges, in millionths of a dollar. See docs/api/x.md. composer.js shows the same estimate.
// X does not say what counts as a link, so everything that looks like one does.
const (
	XPost    = 15_000
	XLink    = 200_000 // instead of XPost, for a post with a link in it
	XAltText = 5_000   // for each picture
	XRead    = 5_000   // for each post that is read
)

// XPrice is what X charges for making one post or reply.
func XPrice(text string) int64 {
	if linkPattern.MatchString(text) {
		return XLink
	}
	return XPost
}

// XCost is what a whole post costs, with its first reply.
func XCost(text, reply string, altTexts int) int64 {
	cost := XPrice(text) + XAltText*int64(altTexts)
	if strings.TrimSpace(reply) != "" {
		cost += XPrice(reply)
	}
	return cost
}
