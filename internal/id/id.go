package id

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// New returns a compact, time-ordered unique identifier with a readable prefix.
func New(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	ts := time.Now().UTC().UnixMilli()
	if prefix == "" {
		return fmt.Sprintf("%x%s", ts, hex.EncodeToString(b[:]))
	}
	return fmt.Sprintf("%s_%x_%s", prefix, ts, hex.EncodeToString(b[:]))
}

// Slugify converts a display title into a clean URL slug.
func Slugify(input string) string {
	s := strings.ToLower(strings.TrimSpace(input))
	s = nonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "event"
	}
	return s
}
