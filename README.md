# reader

A self-hosted reading tool that fetches any article, strips the page down to its text, and returns clean readable HTML — fast.

## Why

Most paywall-bypass proxies work by rewriting every asset URL so that images, scripts, and stylesheets all route back through the server. The result is hundreds of sub-requests per page load. It works, but it's slow enough to be annoying in practice.

This does one thing: fetch the article HTML, extract the content with [go-readability](https://github.com/go-shiori/go-readability), and return a self-contained page. Images load directly from the source CDN — the server touches them once to find the lead image, that's it. A typical article returns in under a second, including network round-trip.

## How it works

- Fetches as Googlebot (user-agent + `X-Forwarded-For`), which bypasses soft paywalls on many news sites
- Extracts article content with go-readability (Go port of Mozilla's Readability.js)
- Pulls the title from `og:title` before falling back to `<title>` — more reliable than DOM extraction for complex pages
- Promotes lazy-loaded images (`data-src` → `src`) so readability doesn't drop them
- Injects the `og:image` as a lead image when readability finds no images in the body

The output is clean HTML with a dark-mode-aware stylesheet and no JavaScript.

## Usage

Paste a URL directly into the path:

```
http://your-server:8080/https://example.com/article
```

Or use the home page form at `http://your-server:8080/`.

The `?url=` query parameter also works:

```
http://your-server:8080/?url=https://example.com/article
```

## Self-hosting

**Docker:**

```bash
docker run -p 8080:8080 ghcr.io/your-username/reader
```

**Docker Compose:**

```yaml
services:
  reader:
    image: ghcr.io/your-username/reader
    container_name: reader
    restart: unless-stopped
    ports:
      - "8080:8080"
```

**Build from source:**

```bash
git clone https://github.com/your-username/reader
cd reader
docker build -t reader .
docker run -p 8080:8080 reader
```

Go 1.23+ required if building without Docker.

## Remote access

The server has no authentication. Run it on a private network (LAN or VPN) rather than exposing it publicly.

[Tailscale](https://tailscale.com) is the easiest way to access it from anywhere — install on your server and your phone, and you can reach `http://your-tailscale-ip:8080/` from any network with no port forwarding or firewall changes.

## iOS Shortcut

1. Create a new Shortcut
2. Add the **Get URLs from Input** action (Share Sheet input)
3. Add **Open URLs** and set the URL to:
   ```
   http://your-server:8080/[URL]
   ```
   where `[URL]` is the output of the previous action
4. Set the Share Sheet to accept **Safari web pages**

Share any article from Safari and it opens in reader instantly.

## Configuration

One environment variable:

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT`   | `8080`  | Port to listen on |

## Stack

- Go standard library (`net/http`)
- [go-shiori/go-readability](https://github.com/go-shiori/go-readability)

## License

MIT
