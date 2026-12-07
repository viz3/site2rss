# site2rss

site2rss is a Go CLI that fetches article listings from HTML pages and generates RSS 2.0 feeds. It supports table-based cards and article listings using `article` elements with heading links, dates, and summaries. Channel `title` and `description` are read from the source HTML's `<title>` and `meta name="description"`, respectively. When an article does not expose a publication date, its RSS item omits `pubDate`; the feed generation time is stored in `lastBuildDate`.

## Usage

Requires Go 1.27.4 or later. No external libraries are used.

```sh
go run . -output tacuslay.xml
```

To write the feed to standard output:

```sh
go run .
```

Common options:

```sh
go run . -limit 30 -timeout 30s -output feed.xml
go run . -url https://tacuslay.com/index.html -output tacuslay.xml
go run . -url https://www.kinyuunikki.com/ -output kinyuu.xml
```

Use `-limit 0` to include every detected article. Listings are expected to be ordered newest first, so the first entries are included when a limit is set. Article content is fetched and included by default; use `-content=false` to generate feeds with listing summaries only.

## HTTP server

Start the local HTTP server with:

```sh
go run . -serve
```

RSS feeds are then available at:

- `http://localhost:49567/tacuslay`
- `http://localhost:49567/kinyuunikki`

Use `-addr localhost:9090` to change the listening address. Normal CLI usage is unchanged.

## Docker

Build the image:

```sh
docker build -t site2rss .
```

Run the HTTP server and publish it on port 49567:

```sh
docker run --rm -p 49567:49567 site2rss
```

The same feeds are available from the host at `http://localhost:49567/tacuslay` and `http://localhost:49567/kinyuunikki`. To pass different server options, append them to `docker run`; for example:

```sh
docker run --rm -p 49567:49567 site2rss -limit 5 -content=false
```

## Cloudflare Tunnel

`compose.yaml` runs site2rss alongside `cloudflared`. It uses a remotely-managed Cloudflare Tunnel token, which keeps the token out of the repository.

1. In the Cloudflare dashboard, create a tunnel under **Networking > Tunnels** and select the Docker connector. Copy its token.
2. Add a published application route for your public hostname. Set its service URL to `http://site2rss:49567` because `cloudflared` connects to the application over the Docker Compose network.
3. Create the local environment file and set the token:

   ```sh
   cp .env.example .env
   # Edit .env and set TUNNEL_TOKEN to the token copied from Cloudflare.
   ```

4. Start both containers:

   ```sh
   docker compose up -d --build
   ```

Your published hostname can then serve `/tacuslay` and `/kinyuunikki`. Do not commit `.env`; it is ignored by Git.

## Site-specific parsers

Because article listing markup varies by site, extraction is split into site-specific parsers. `parser_tacuslay.go` and `parser_kinyuunikki.go` are the current implementations. To support another site, add `parser_<site>.go`, implement the `Parser` interface (`Matches`, `Parse`, and `ParseContent`), and call `registerParser` from `init`. Only the parser matching the URL host is selected; unsupported sites return an error.

## Tests

```sh
go test ./...
```
