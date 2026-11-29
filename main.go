// site2rss generates an RSS 2.0 feed from entries found in an HTML page.
package main

import (
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const defaultURL = "https://tacuslay.com/index.html"

type entry struct {
	Title        string
	EnglishTitle string
	Summary      string
	Link         string
	Image        string
	PublishedAt  time.Time
	ContentHTML  string
}

type pageMetadata struct {
	Title       string
	Description string
}

type feed struct {
	XMLName          xml.Name `xml:"rss"`
	Version          string   `xml:"version,attr"`
	ContentNamespace string   `xml:"xmlns:content,attr"`
	Channel          channel  `xml:"channel"`
}

type channel struct {
	Title         string `xml:"title"`
	Link          string `xml:"link"`
	Description   string `xml:"description"`
	LastBuildDate string `xml:"lastBuildDate"`
	Items         []item `xml:"item"`
}

type item struct {
	Title       string     `xml:"title"`
	Link        string     `xml:"link"`
	GUID        guid       `xml:"guid"`
	Description string     `xml:"description,omitempty"`
	PubDate     string     `xml:"pubDate,omitempty"`
	ContentHTML string     `xml:"content:encoded,omitempty"`
	Enclosure   *enclosure `xml:"enclosure,omitempty"`
}

type guid struct {
	IsPermaLink string `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

type enclosure struct {
	URL    string `xml:"url,attr"`
	Length string `xml:"length,attr"`
	Type   string `xml:"type,attr"`
}

var (
	brRE    = regexp.MustCompile(`(?is)<br\s*/?>`)
	tagRE   = regexp.MustCompile(`(?is)<[^>]+>`)
	titleRE = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title\s*>`)
	metaRE  = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	attrRE  = regexp.MustCompile(`(?is)([^\s=/>]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>\x60]+))`)
)

func main() {
	source := flag.String("url", defaultURL, "top page URL to fetch")
	output := flag.String("output", "-", "output RSS file ('-' writes to stdout)")
	limit := flag.Int("limit", 20, "maximum number of newest entries (0 means all)")
	timeout := flag.Duration("timeout", 20*time.Second, "HTTP request timeout")
	withContent := flag.Bool("content", true, "fetch and include linked article content")
	serve := flag.Bool("serve", false, "serve configured feeds over HTTP")
	addr := flag.String("addr", "localhost:49567", "HTTP listen address when -serve is set")
	flag.Parse()

	if *limit < 0 {
		fatal(errors.New("limit must be zero or greater"))
	}
	if *serve {
		server := newServer(*limit, *timeout, *withContent)
		fmt.Fprintf(os.Stderr, "site2rss: serving http://%s/tacuslay and http://%s/kinyuunikki\n", *addr, *addr)
		fatal(http.ListenAndServe(*addr, server))
	}
	data, err := generateRSS(*source, *limit, *timeout, *withContent)
	if err != nil {
		fatal(err)
	}
	if err := writeOutput(*output, data); err != nil {
		fatal(err)
	}
}

func generateRSS(source string, limit int, timeout time.Duration, withContent bool) ([]byte, error) {
	body, err := fetch(source, timeout)
	if err != nil {
		return nil, err
	}
	metadata := parsePageMetadata(body, source)
	entries, err := parseEntries(body, source)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	if withContent {
		enrichEntries(entries, source, timeout)
	}
	return makeRSS(entries, source, metadata, time.Now())
}

func newServer(limit int, timeout time.Duration, withContent bool) http.Handler {
	sources := map[string]string{
		"/tacuslay":    "https://tacuslay.com/index.html",
		"/kinyuunikki": "https://www.kinyuunikki.com/",
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		source, ok := sources[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		data, err := generateRSS(source, limit, timeout, withContent)
		if err != nil {
			http.Error(w, "RSS generation failed", http.StatusBadGateway)
			fmt.Fprintf(os.Stderr, "site2rss: generate %s: %v\n", r.URL.Path, err)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		_, _ = w.Write(data)
	})
}

func fetch(source string, timeout time.Duration) ([]byte, error) {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, source, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "site2rss/1.0 (+https://github.com/viz3/site2rss)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", source, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("fetch %s: unexpected HTTP status %s", source, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return body, nil
}

func parsePageMetadata(body []byte, source string) pageMetadata {
	metadata := pageMetadata{}
	if m := titleRE.FindSubmatch(body); len(m) > 1 {
		metadata.Title = strings.Join(strings.Fields(visibleText(m[1])), " ")
	}
	for _, tag := range metaRE.FindAll(body, -1) {
		attrs := htmlAttributes(tag)
		if strings.EqualFold(attrs["name"], "description") {
			metadata.Description = html.UnescapeString(strings.TrimSpace(attrs["content"]))
			break
		}
	}
	if metadata.Title == "" {
		if u, err := url.Parse(source); err == nil {
			metadata.Title = u.Hostname()
		}
	}
	if metadata.Description == "" {
		metadata.Description = metadata.Title
	}
	return metadata
}

func htmlAttributes(tag []byte) map[string]string {
	attrs := make(map[string]string)
	for _, m := range attrRE.FindAllSubmatch(tag, -1) {
		value := ""
		for _, candidate := range m[2:] {
			if candidate != nil {
				value = string(candidate)
				break
			}
		}
		attrs[strings.ToLower(string(m[1]))] = value
	}
	return attrs
}

func firstMatch(re *regexp.Regexp, b []byte) string {
	m := re.FindSubmatch(b)
	if len(m) < 2 {
		return ""
	}
	return html.UnescapeString(strings.TrimSpace(string(m[1])))
}

func visibleText(b []byte) string {
	s := brRE.ReplaceAllString(string(b), "\n")
	s = tagRE.ReplaceAllString(s, "")
	return html.UnescapeString(s)
}

func nonEmptyLines(s string) []string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func resolve(base *url.URL, ref string) (string, error) {
	u, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	return base.ResolveReference(u).String(), nil
}

func makeRSS(entries []entry, source string, metadata pageMetadata, now time.Time) ([]byte, error) {
	items := make([]item, 0, len(entries))
	for _, e := range entries {
		description := e.Summary
		if description == "" {
			description = e.EnglishTitle
		}
		i := item{Title: e.Title, Link: e.Link, GUID: guid{IsPermaLink: "true", Value: e.Link}, Description: description, ContentHTML: e.ContentHTML}
		if !e.PublishedAt.IsZero() {
			i.PubDate = e.PublishedAt.Format(time.RFC1123Z)
		}
		if e.Image != "" {
			i.Enclosure = &enclosure{URL: e.Image, Length: "0", Type: imageType(e.Image)}
		}
		items = append(items, i)
	}
	f := feed{Version: "2.0", ContentNamespace: "http://purl.org/rss/1.0/modules/content/", Channel: channel{
		Title: metadata.Title, Link: source,
		Description: metadata.Description, LastBuildDate: now.UTC().Format(time.RFC1123Z), Items: items,
	}}
	data, err := xml.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal RSS: %w", err)
	}
	return append([]byte(xml.Header), append(data, '\n')...), nil
}

func imageType(u string) string {
	l := strings.ToLower(u)
	switch {
	case strings.HasSuffix(l, ".png"):
		return "image/png"
	case strings.HasSuffix(l, ".gif"):
		return "image/gif"
	case strings.HasSuffix(l, ".webp"):
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

func writeOutput(name string, data []byte) error {
	if name == "-" {
		_, err := os.Stdout.Write(data)
		return err
	}
	return os.WriteFile(name, data, 0644)
}

func fatal(err error) { fmt.Fprintln(os.Stderr, "site2rss:", err); os.Exit(1) }
