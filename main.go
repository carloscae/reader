package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	readability "github.com/go-shiori/go-readability"
)

const userAgent = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
const forwardedFor = "66.249.66.1"
const fetchTimeout = 20 * time.Second

var (
	reOGTitle    = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']+)["']`)
	reOGTitleAlt = regexp.MustCompile(`(?i)<meta[^>]+content=["']([^"']+)["'][^>]+property=["']og:title["']`)
	reHTMLTitle  = regexp.MustCompile(`(?i)<title[^>]*>([^<]+)</title>`)
	reOGImage    = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:image["'][^>]+content=["']([^"']+)["']`)
	reOGImageAlt = regexp.MustCompile(`(?i)<meta[^>]+content=["']([^"']+)["'][^>]+property=["']og:image["']`)
	// match data-src="..." (or data-lazy-src etc.) inside img tags and promote to src
	reDataSrc = regexp.MustCompile(`(?i)<img([^>]*?)\s+data-(?:lazy-)?src=["']([^"']+)["']`)
	reHasImg   = regexp.MustCompile(`(?i)<img\s`)
)

const articlePage = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>%s</title>
<style>
  :root { color-scheme: light dark; }
  * { box-sizing: border-box; }
  body {
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Georgia, serif;
    font-size: 19px;
    line-height: 1.75;
    max-width: 680px;
    margin: 0 auto;
    padding: 32px 20px 80px;
    color: #1c1c1e;
    background: #fff;
  }
  @media (prefers-color-scheme: dark) {
    body { background: #1c1c1e; color: #f2f2f7; }
    a { color: #5ac8fa; }
    .meta, .source { border-color: #3a3a3c; }
    blockquote { border-color: #3a3a3c; color: #98989d; }
    pre, code { background: #2c2c2e; }
  }
  h1 { font-size: 1.65em; line-height: 1.25; margin: 0 0 8px; }
  h2 { font-size: 1.2em; margin-top: 2em; }
  h3 { font-size: 1.05em; margin-top: 1.5em; }
  .meta {
    color: #6e6e73; font-size: 0.82em;
    margin-bottom: 2em; padding-bottom: 1.2em;
    border-bottom: 1px solid #e5e5ea;
  }
  /* Demote h1 tags inside article body — sites like Folha use h1 for bylines */
  .article-body h1 { font-size: 1.1em; font-weight: 600; margin-top: 1.5em; }
  .article-body h2 { font-size: 1.05em; }
  img { max-width: 100%%; height: auto; border-radius: 6px; display: block; margin: 0 auto; }
  figure { margin: 1.8em 0; }
  figcaption { font-size: 0.82em; color: #6e6e73; margin-top: 6px; text-align: center; }
  blockquote {
    border-left: 3px solid #e5e5ea; margin: 1.5em 0;
    padding: 4px 16px; color: #6e6e73; font-style: italic;
  }
  pre { background: #f2f2f7; padding: 14px; overflow-x: auto; border-radius: 6px; font-size: 0.84em; }
  code { background: #f2f2f7; padding: 2px 5px; border-radius: 4px; font-size: 0.88em; }
  pre code { background: none; padding: 0; }
  .source {
    font-size: 0.78em; color: #8e8e93; margin-top: 2.5em;
    padding-top: 1em; border-top: 1px solid #e5e5ea; word-break: break-all;
  }
</style>
</head>
<body>
<h1>%s</h1>
<div class="meta">%s</div>
%s<div class="article-body">%s</div>
<div class="source">Original: <a href="%s">%s</a></div>
</body>
</html>`

const homePage = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Reader</title>
<style>
  :root { color-scheme: light dark; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; max-width: 560px; margin: 100px auto; padding: 0 20px; color: #1c1c1e; background: #fff; }
  @media (prefers-color-scheme: dark) { body { background: #1c1c1e; color: #f2f2f7; } input { background: #2c2c2e; color: #f2f2f7; border-color: #3a3a3c; } }
  h1 { font-size: 1.4em; margin-bottom: 24px; }
  input[type=text] { width: 100%%; padding: 13px 14px; font-size: 16px; border: 1px solid #c7c7cc; border-radius: 10px; outline: none; }
  input[type=text]:focus { border-color: #007aff; }
  button { margin-top: 10px; width: 100%%; padding: 13px; font-size: 16px; font-weight: 600; background: #007aff; color: white; border: none; border-radius: 10px; cursor: pointer; }
</style>
</head>
<body>
<h1>Reader</h1>
<form onsubmit="go(event)">
  <input type="text" id="u" placeholder="https://..." autofocus autocapitalize="off" autocorrect="off">
  <button type="submit">Read</button>
</form>
<script>
function go(e) {
  e.preventDefault();
  var u = document.getElementById('u').value.trim();
  if (u) window.location.href = '/' + u;
}
</script>
</body>
</html>`

// bestImage extracts og:image from raw HTML.
func bestImage(body []byte) string {
	if m := reOGImage.FindSubmatch(body); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	if m := reOGImageAlt.FindSubmatch(body); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

// bestTitle extracts og:title → <title> → readability title, in that order.
func bestTitle(body []byte, fallback string) string {
	if m := reOGTitle.FindSubmatch(body); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	if m := reOGTitleAlt.FindSubmatch(body); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	if m := reHTMLTitle.FindSubmatch(body); m != nil {
		t := strings.TrimSpace(string(m[1]))
		// strip common site suffixes like " - Folha de S.Paulo"
		if i := strings.LastIndex(t, " - "); i > 20 {
			t = t[:i]
		}
		if i := strings.LastIndex(t, " | "); i > 20 {
			t = t[:i]
		}
		return t
	}
	return fallback
}

// promoteLazyImages converts data-src / data-lazy-src etc. to src so
// go-readability keeps the images rather than dropping them.
func promoteLazyImages(html string) string {
	// Replace <img ... data-src="URL" with <img ... src="URL"
	// Preserves any existing src (loading placeholder) by removing it first.
	result := reDataSrc.ReplaceAllStringFunc(html, func(match string) string {
		// Extract the data-src URL
		sub := reDataSrc.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		attrs := sub[1]
		imgURL := sub[2]
		// Remove any existing src="..." (usually a placeholder gif)
		attrs = regexp.MustCompile(`(?i)\s+src=["'][^"']*["']`).ReplaceAllString(attrs, "")
		return fmt.Sprintf(`<img%s src="%s"`, attrs, imgURL)
	})
	return result
}

func fetchArticle(rawURL string) ([]byte, error) {
	client := &http.Client{Timeout: fetchTimeout}
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("X-Forwarded-For", forwardedFor)
	req.Header.Set("Referer", rawURL)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func extractURL(r *http.Request) string {
	if u := r.URL.Query().Get("url"); u != "" {
		return u
	}
	raw := strings.TrimPrefix(r.RequestURI, "/")
	if decoded, err := url.QueryUnescape(raw); err == nil {
		raw = decoded
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	return raw
}

type handler struct{}

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.RequestURI == "/favicon.ico" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.RequestURI == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, homePage)
		return
	}

	rawURL := extractURL(r)
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Host == "" {
		http.Error(w, "Invalid URL: "+rawURL, http.StatusBadRequest)
		return
	}

	log.Printf("fetch %s", rawURL)

	body, err := fetchArticle(rawURL)
	if err != nil {
		http.Error(w, "Fetch failed: "+err.Error(), http.StatusBadGateway)
		return
	}

	// Promote lazy-loaded images before readability strips them
	processed := promoteLazyImages(string(body))

	article, err := readability.FromReader(strings.NewReader(processed), parsedURL)
	if err != nil {
		http.Error(w, "Parse failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	title := bestTitle(body, article.Title)

	meta := article.Byline
	if article.SiteName != "" && article.Byline != "" {
		meta = article.Byline + " &mdash; " + article.SiteName
	} else if article.SiteName != "" {
		meta = article.SiteName
	}

	// Inject og:image as lead image if readability didn't extract any images
	leadImage := ""
	if !reHasImg.MatchString(article.Content) {
		if imgURL := bestImage(body); imgURL != "" {
			leadImage = fmt.Sprintf("<figure><img src=\"%s\" alt=\"\"></figure>\n", imgURL)
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, articlePage,
		title, title, meta, leadImage, article.Content,
		rawURL, parsedURL.Host,
	)
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:    ":" + port,
		Handler: handler{},
	}
	log.Printf("reader listening on :%s", port)
	log.Fatal(server.ListenAndServe())
}
