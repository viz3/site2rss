package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestServerRejectsUnknownRoute(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	response := httptest.NewRecorder()
	newServer(1, time.Second, false).ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("got status %d", response.Code)
	}
}

func TestAbsolutizeContentURLs(t *testing.T) {
	base, err := url.Parse("https://tacuslay.com/COOKING/FISHES/HERRING/HERRING.html")
	if err != nil {
		t.Fatal(err)
	}
	content := absolutizeContentURLs(`<img src="PHOTOA.JPG"><a href="../next.html">next</a>`, base)
	for _, want := range []string{`src="https://tacuslay.com/COOKING/FISHES/HERRING/PHOTOA.JPG"`, `href="https://tacuslay.com/COOKING/FISHES/next.html"`} {
		if !strings.Contains(content, want) {
			t.Errorf("content does not contain %q: %s", want, content)
		}
	}
}

const fixture = `<table style="float:left"><tr><td><th><font size="+2">新しい記事<br><font size="3">NEW ARTICLE<br></font></font><a href="COOKING/NEW.html"><img src="COOKING/NEW.JPG"></a></th></td></tr></table>
<table><tr><td><th><font>二番目<br>SECOND</font><a href="DIY/NEXT.html"><img src="DIY/NEXT.png"></a></th></td></tr></table>`

const articleFixture = `<section><article><h3><a href="./posts/first.html">最初の記事</a></h3><p class="date"><span>2026年11月24日</span></p><p>記事の要約です。</p></article><article><h2><a href="/posts/second.html">Second post</a></h2><p class="date">2026-11-22</p><p>Second summary.</p></article></section>`

func TestParsePageMetadata(t *testing.T) {
	metadata := parsePageMetadata([]byte(`<html><head><title> Example &amp; Site </title><meta content="A &amp; B" name="description"></head></html>`), "https://example.com/news")
	if metadata.Title != "Example & Site" || metadata.Description != "A & B" {
		t.Fatalf("unexpected metadata: %#v", metadata)
	}
}

func TestParseEntries(t *testing.T) {
	entries, err := parseEntries([]byte(fixture), "https://tacuslay.com/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries", len(entries))
	}
	if entries[0].Title != "新しい記事" || entries[0].EnglishTitle != "NEW ARTICLE" {
		t.Fatalf("unexpected first entry: %#v", entries[0])
	}
	if entries[0].Link != "https://tacuslay.com/COOKING/NEW.html" {
		t.Fatalf("unexpected link: %s", entries[0].Link)
	}
	if entries[1].Image != "https://tacuslay.com/DIY/NEXT.png" {
		t.Fatalf("unexpected image: %s", entries[1].Image)
	}
}

func TestParseArticleEntries(t *testing.T) {
	entries, err := parseEntries([]byte(articleFixture), "https://www.kinyuunikki.com/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries", len(entries))
	}
	if entries[0].Title != "最初の記事" || entries[0].Summary != "記事の要約です。" || entries[0].Link != "https://www.kinyuunikki.com/posts/first.html" {
		t.Fatalf("unexpected first entry: %#v", entries[0])
	}
	if got := entries[0].PublishedAt.Format("2006-01-02"); got != "2026-11-24" {
		t.Fatalf("unexpected published date: %s", got)
	}
}

func TestParseDateIgnoresSharingLinkText(t *testing.T) {
	date, err := parseKinyuunikkiDate("2026年11月24日 X")
	if err != nil {
		t.Fatal(err)
	}
	if got := date.Format("2006-01-02"); got != "2026-11-24" {
		t.Fatalf("unexpected date: %s", got)
	}
}

func TestParseEntriesRejectsUnknownSite(t *testing.T) {
	_, err := parseEntries([]byte(`<html></html>`), "https://example.com/")
	if err == nil || !strings.Contains(err.Error(), "no parser is registered") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMakeRSS(t *testing.T) {
	b, err := makeRSS([]entry{{Title: "A & B", Summary: "A summary", Link: "https://example.com/a", Image: "https://example.com/a.JPG", PublishedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60))}}, "https://example.com/", pageMetadata{Title: "Example Site", Description: "An example feed"}, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	xml := string(b)
	for _, want := range []string{"<rss version=\"2.0\" xmlns:content=", "<title>Example Site</title>", "<description>An example feed</description>", "A &amp; B", "<description>A summary</description>", "<pubDate>Fri, 02 Jan 2026 00:00:00 +0900</pubDate>", "<enclosure url=\"https://example.com/a.JPG\" length=\"0\" type=\"image/jpeg\"></enclosure>"} {
		if !strings.Contains(xml, want) {
			t.Errorf("RSS does not contain %q:\n%s", want, xml)
		}
	}
}
