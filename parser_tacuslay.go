package main

import (
	"errors"
	"net/url"
	"regexp"
)

var (
	tacuslayTableRE   = regexp.MustCompile(`(?is)<table\b[^>]*>.*?</table\s*>`)
	tacuslayLinkRE    = regexp.MustCompile(`(?is)<a\s+[^>]*href\s*=\s*["']?([^"'\s>]+)`)
	tacuslayImageRE   = regexp.MustCompile(`(?is)<img\s+[^>]*src\s*=\s*["']?([^"'\s>]+)`)
	tacuslayContentRE = regexp.MustCompile(`(?is)<div\s+align="center"[^>]*>(.*?)<form\b`)
)

type tacuslayParser struct{}

func init() { registerParser(tacuslayParser{}) }

func (tacuslayParser) Matches(source *url.URL) bool {
	return matchesHost(source, "tacuslay.com")
}

func (tacuslayParser) ParseContent(body []byte, base *url.URL) (string, error) {
	m := tacuslayContentRE.FindSubmatch(body)
	if len(m) < 2 {
		return "", errors.New("article content not found")
	}
	return absolutizeContentURLs(string(m[1]), base), nil
}

func (tacuslayParser) Parse(body []byte, base *url.URL) ([]entry, error) {
	var entries []entry
	for _, table := range tacuslayTableRE.FindAll(body, -1) {
		link := firstMatch(tacuslayLinkRE, table)
		if link == "" {
			continue
		}
		lines := nonEmptyLines(visibleText(table))
		if len(lines) == 0 {
			continue
		}
		resolvedLink, err := resolve(base, link)
		if err != nil {
			continue
		}
		e := entry{Title: lines[0], Link: resolvedLink}
		if len(lines) > 1 {
			e.EnglishTitle = lines[1]
		}
		if image := firstMatch(tacuslayImageRE, table); image != "" {
			e.Image, _ = resolve(base, image)
		}
		entries = append(entries, e)
	}
	return requireEntries(entries)
}
