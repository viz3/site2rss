package main

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	kinyuunikkiArticleRE   = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article\s*>`)
	kinyuunikkiHeadingRE   = regexp.MustCompile(`(?is)<h[1-6]\b[^>]*>(.*?)</h[1-6]\s*>`)
	kinyuunikkiLinkRE      = regexp.MustCompile(`(?is)<a\s+[^>]*href\s*=\s*["']?([^"'\s>]+)`)
	kinyuunikkiParagraphRE = regexp.MustCompile(`(?is)<p\b([^>]*)>(.*?)</p\s*>`)
	kinyuunikkiDateClassRE = regexp.MustCompile(`(?is)\bclass\s*=\s*["'][^"']*\bdate\b`)
	kinyuunikkiDateValueRE = regexp.MustCompile(`\d{4}年\d{1,2}月\d{1,2}日|\d{4}-\d{1,2}-\d{1,2}`)
	kinyuunikkiContentRE   = regexp.MustCompile(`(?is)<div\s+class="article-page-content"[^>]*>(.*?)</div>\s*</div>`)
)

type kinyuunikkiParser struct{}

func init() { registerParser(kinyuunikkiParser{}) }

func (kinyuunikkiParser) Matches(source *url.URL) bool {
	return matchesHost(source, "kinyuunikki.com")
}

func (kinyuunikkiParser) ParseContent(body []byte, base *url.URL) (string, error) {
	m := kinyuunikkiContentRE.FindSubmatch(body)
	if len(m) < 2 {
		return "", errors.New("article content not found")
	}
	return absolutizeContentURLs(string(m[1]), base), nil
}

func (kinyuunikkiParser) Parse(body []byte, base *url.URL) ([]entry, error) {
	var entries []entry
	for _, article := range kinyuunikkiArticleRE.FindAllSubmatch(body, -1) {
		heading := kinyuunikkiHeadingRE.FindSubmatch(article[1])
		if len(heading) < 2 {
			continue
		}
		link := firstMatch(kinyuunikkiLinkRE, heading[1])
		if link == "" {
			continue
		}
		resolvedLink, err := resolve(base, link)
		if err != nil {
			continue
		}
		title := strings.Join(strings.Fields(visibleText(heading[1])), " ")
		if title == "" {
			continue
		}
		e := entry{Title: title, Link: resolvedLink}
		for _, paragraph := range kinyuunikkiParagraphRE.FindAllSubmatch(article[1], -1) {
			text := strings.Join(strings.Fields(visibleText(paragraph[2])), " ")
			if text == "" {
				continue
			}
			if kinyuunikkiDateClassRE.Match(paragraph[1]) {
				e.PublishedAt, _ = parseKinyuunikkiDate(text)
				continue
			}
			if e.Summary == "" {
				e.Summary = text
			}
		}
		entries = append(entries, e)
	}
	return requireEntries(entries)
}

func parseKinyuunikkiDate(value string) (time.Time, error) {
	if match := kinyuunikkiDateValueRE.FindString(value); match != "" {
		value = match
	}
	location := time.FixedZone("JST", 9*60*60)
	for _, layout := range []string{"2006年1月2日", "2006-01-02", time.RFC3339} {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date: %q", value)
}
