package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

// Parser is a site-specific plugin that extracts article entries from a page.
// Add a parser in parser_<site>.go and call registerParser from its init function.
type Parser interface {
	Matches(*url.URL) bool
	Parse([]byte, *url.URL) ([]entry, error)
	ParseContent([]byte, *url.URL) (string, error)
}

func enrichEntries(entries []entry, source string, timeout time.Duration) {
	base, err := url.Parse(source)
	if err != nil {
		return
	}
	for _, parser := range registeredParsers {
		if !parser.Matches(base) {
			continue
		}
		for i := range entries {
			body, err := fetch(entries[i].Link, timeout)
			if err != nil {
				fmt.Fprintf(os.Stderr, "site2rss: fetch article: %v\n", err)
				continue
			}
			articleURL, _ := url.Parse(entries[i].Link)
			content, err := parser.ParseContent(body, articleURL)
			if err != nil {
				fmt.Fprintf(os.Stderr, "site2rss: parse article: %v\n", err)
				continue
			}
			entries[i].ContentHTML = content
		}
		return
	}
}

var registeredParsers []Parser

func registerParser(parser Parser) {
	registeredParsers = append(registeredParsers, parser)
}

func parseEntries(body []byte, source string) ([]entry, error) {
	base, err := url.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("parse source URL: %w", err)
	}
	for _, parser := range registeredParsers {
		if parser.Matches(base) {
			return parser.Parse(body, base)
		}
	}
	return nil, fmt.Errorf("no parser is registered for %q", base.Hostname())
}

func requireEntries(entries []entry) ([]entry, error) {
	if len(entries) == 0 {
		return nil, errors.New("no entries found; the page structure may have changed")
	}
	return entries, nil
}

func matchesHost(u *url.URL, host string) bool {
	return strings.EqualFold(strings.TrimPrefix(u.Hostname(), "www."), host)
}
