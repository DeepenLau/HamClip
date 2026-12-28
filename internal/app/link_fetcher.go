package app

import (
	"bytes"
	"context"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/DeepenLau/HamClip/internal/domain"
	"github.com/DeepenLau/HamClip/internal/storage"
)

const (
	defaultLinkFetchTimeout = 5 * time.Second
	maxLinkRedirects        = 5
	maxLinkHTMLBytes        = 512 * 1024
	maxLinkAssetBytes       = 2 * 1024 * 1024
	defaultLinkFetchWorkers = 4
	defaultLinkFetchQueue   = 64
	linkFetcherUserAgent    = "HamClip/0.1 (+https://github.com/DeepenLau/HamClip)"
)

var (
	ErrInvalidLinkURL   = errors.New("app: invalid link url")
	ErrTooManyRedirects = errors.New("app: too many redirects")
)

type LinkFetcherConfig struct {
	Store      *storage.Store
	HTTPClient *http.Client
	Enabled    func() bool
	OnUpdated  func(domain.ClipItemID)
	MaxWorkers int
	MaxQueue   int
}

type LinkMetaFetcher struct {
	store     *storage.Store
	client    *http.Client
	enabled   func() bool
	onUpdated func(domain.ClipItemID)

	sem      chan struct{}
	maxQueue int

	mu      sync.Mutex
	pending int
	closed  bool
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewLinkMetaFetcher(cfg LinkFetcherConfig) *LinkMetaFetcher {
	workers := cfg.MaxWorkers
	if workers <= 0 {
		workers = defaultLinkFetchWorkers
	}
	maxQueue := cfg.MaxQueue
	if maxQueue <= 0 {
		maxQueue = defaultLinkFetchQueue
	}

	client := &http.Client{Timeout: defaultLinkFetchTimeout}
	if cfg.HTTPClient != nil {
		cp := *cfg.HTTPClient
		if cp.Timeout <= 0 {
			cp.Timeout = defaultLinkFetchTimeout
		}
		client = &cp
	}
	userCheckRedirect := client.CheckRedirect
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxLinkRedirects {
			return ErrTooManyRedirects
		}
		if !isAllowedHTTPURL(req.URL) {
			return ErrInvalidLinkURL
		}
		if userCheckRedirect != nil {
			return userCheckRedirect(req, via)
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &LinkMetaFetcher{
		store:     cfg.Store,
		client:    client,
		enabled:   cfg.Enabled,
		onUpdated: cfg.OnUpdated,
		sem:       make(chan struct{}, workers),
		maxQueue:  maxQueue,
		ctx:       ctx,
		cancel:    cancel,
	}
}

func (f *LinkMetaFetcher) isEnabled() bool {
	if f == nil {
		return false
	}
	if f.enabled == nil {
		return true
	}
	return f.enabled()
}

func (f *LinkMetaFetcher) Enqueue(itemID domain.ClipItemID, rawURL string) bool {
	if f == nil || !f.isEnabled() {
		return false
	}
	if _, err := domain.ParseClipItemID(string(itemID)); err != nil {
		return false
	}
	if _, err := parseAllowedHTTPURL(rawURL); err != nil {
		return false
	}

	f.mu.Lock()
	if f.closed || f.pending >= f.maxQueue {
		f.mu.Unlock()
		return false
	}
	f.pending++
	f.wg.Add(1)
	f.mu.Unlock()

	go func() {
		defer f.wg.Done()
		defer func() {
			f.mu.Lock()
			f.pending--
			f.mu.Unlock()
		}()

		select {
		case f.sem <- struct{}{}:
			defer func() { <-f.sem }()
		case <-f.ctx.Done():
			return
		}

		if !f.isEnabled() {
			return
		}
		_ = f.FetchSync(f.ctx, itemID, rawURL)
	}()

	return true
}

func (f *LinkMetaFetcher) Wait() {
	if f == nil {
		return
	}
	f.wg.Wait()
}

func (f *LinkMetaFetcher) Close() {
	if f == nil {
		return
	}
	f.mu.Lock()
	if !f.closed {
		f.closed = true
		f.cancel()
	}
	f.mu.Unlock()
	f.wg.Wait()
}

func (f *LinkMetaFetcher) FetchSync(ctx context.Context, itemID domain.ClipItemID, rawURL string) error {
	if f == nil || !f.isEnabled() {
		return nil
	}
	parsedID, err := domain.ParseClipItemID(string(itemID))
	if err != nil {
		return err
	}
	parsedURL, err := parseAllowedHTTPURL(rawURL)
	if err != nil {
		return err
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, f.client.Timeout)
		defer cancel()
	}

	htmlBody, finalURL, err := f.fetchHTML(ctx, parsedURL.String())
	if err != nil {
		return err
	}
	if finalURL == nil {
		finalURL = parsedURL
	}

	parsed := parseHTMLMetadata(htmlBody)
	title := parsed.ogTitle
	if title == "" {
		title = parsed.title
	}

	meta := domain.LinkMeta{
		URL:       strings.TrimSpace(rawURL),
		Host:      strings.ToLower(parsedURL.Host),
		PageTitle: title,
	}

	var extraRefs []storage.BlobRefEntry
	if f.store != nil {
		defer f.store.Blobs().Hold()()
		if favURL, ok := resolveSafeAssetURL(finalURL, parsed.faviconRef); ok {
			if data, err := f.fetchImageAsset(ctx, favURL); err == nil {
				if hash, putErr := f.store.Blobs().PutBlob(data); putErr == nil {
					meta.FaviconHash = hash
					extraRefs = append(extraRefs, storage.BlobRefEntry{
						Hash: hash,
						Kind: domain.BlobRefFavicon,
					})
				}
			}
		}

		if imgURL, ok := resolveSafeAssetURL(finalURL, parsed.ogImageRef); ok {
			if data, err := f.fetchImageAsset(ctx, imgURL); err == nil {
				if hash, putErr := f.store.Blobs().PutBlob(data); putErr == nil {
					meta.PreviewImageHash = hash
					extraRefs = append(extraRefs, storage.BlobRefEntry{
						Hash: hash,
						Kind: domain.BlobRefLinkPreview,
					})
				}
			}
		}
	}

	if meta.PageTitle == "" && meta.FaviconHash == "" && meta.PreviewImageHash == "" {
		return nil
	}

	if f.store != nil {
		if err := f.store.UpdateClipLinkMeta(ctx, parsedID, meta, extraRefs); err != nil {
			return err
		}
	}

	if f.onUpdated != nil {
		f.onUpdated(parsedID)
	}
	return nil
}

func (f *LinkMetaFetcher) fetchHTML(ctx context.Context, targetURL string) ([]byte, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", linkFetcherUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, errors.New("app: unexpected status code")
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if contentType != "" && !strings.Contains(contentType, "text/html") && !strings.Contains(contentType, "application/xhtml") {
		return nil, resp.Request.URL, nil
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxLinkHTMLBytes))
	if err != nil {
		return nil, nil, err
	}
	return body, resp.Request.URL, nil
}

func (f *LinkMetaFetcher) fetchImageAsset(ctx context.Context, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", linkFetcherUserAgent)
	req.Header.Set("Accept", "image/*,*/*;q=0.1")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("app: asset status not ok")
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLinkAssetBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxLinkAssetBytes {
		return nil, errors.New("app: asset empty or too large")
	}

	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if !strings.HasPrefix(contentType, "image/") && !looksLikeImageAsset(data) {
		return nil, errors.New("app: response is not an image")
	}
	return data, nil
}

func parseAllowedHTTPURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return nil, ErrInvalidLinkURL
	}
	u, err := url.Parse(trimmed)
	if err != nil || !isAllowedHTTPURL(u) {
		return nil, ErrInvalidLinkURL
	}
	return u, nil
}

func isAllowedHTTPURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	return u.Host != "" && u.Hostname() != ""
}

func resolveSafeAssetURL(base *url.URL, rawRef string) (string, bool) {
	trimmed := strings.TrimSpace(rawRef)
	if trimmed == "" || base == nil {
		return "", false
	}
	ref, err := url.Parse(trimmed)
	if err != nil {
		return "", false
	}
	resolved := base.ResolveReference(ref)
	if !isAllowedHTTPURL(resolved) {
		return "", false
	}
	return resolved.String(), true
}

func looksLikeImageAsset(data []byte) bool {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}):
		return true
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return true
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return true
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return true
	case len(data) >= 4 && (bytes.Equal(data[:4], []byte{0x00, 0x00, 0x01, 0x00}) || bytes.Equal(data[:4], []byte{0x00, 0x00, 0x02, 0x00})):
		return true
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return true
	default:
		trimmed := bytes.TrimSpace(data)
		lower := strings.ToLower(string(trimmed[:min(len(trimmed), 256)]))
		return strings.Contains(lower, "<svg")
	}
}

type parsedHTMLMeta struct {
	title      string
	ogTitle    string
	ogImageRef string
	faviconRef string
}

func parseHTMLMetadata(raw []byte) parsedHTMLMeta {
	s := string(raw)
	n := len(s)
	var out parsedHTMLMeta
	faviconPriority := 0

	i := 0
	for i < n {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			break
		}
		i += lt

		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}

		tagEnd := findHTMLTagEnd(s, i+1)
		if tagEnd < 0 {
			break
		}
		tagBody := strings.TrimSpace(s[i+1 : tagEnd])
		i = tagEnd + 1
		if tagBody == "" {
			continue
		}

		tagName, closing, rest := splitHTMLTagName(tagBody)
		if closing {
			if tagName == "head" {
				break
			}
			continue
		}

		switch tagName {
		case "script", "style":
			closeIdx := findClosingHTMLTag(s, i, tagName)
			if closeIdx < 0 {
				return out
			}
			i = closeIdx
		case "title":
			closeIdx := findClosingHTMLTagStart(s, i, "title")
			if closeIdx < 0 {
				continue
			}
			if out.title == "" {
				out.title = cleanHTMLText(s[i:closeIdx])
			}
			endTag := findHTMLTagEnd(s, closeIdx+1)
			if endTag < 0 {
				return out
			}
			i = endTag + 1
		case "meta":
			attrs := parseHTMLAttrs(rest)
			key := strings.ToLower(strings.TrimSpace(attrs["property"]))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(attrs["name"]))
			}
			content := cleanHTMLText(attrs["content"])
			if content == "" {
				continue
			}
			switch key {
			case "og:title":
				if out.ogTitle == "" {
					out.ogTitle = content
				}
			case "og:image", "og:image:url", "og:image:secure_url":
				if out.ogImageRef == "" {
					out.ogImageRef = content
				}
			case "twitter:image":
				if out.ogImageRef == "" {
					out.ogImageRef = content
				}
			}
		case "link":
			attrs := parseHTMLAttrs(rest)
			href := strings.TrimSpace(html.UnescapeString(attrs["href"]))
			if href == "" {
				continue
			}
			prio := iconRelPriority(attrs["rel"])
			if prio > faviconPriority {
				faviconPriority = prio
				out.faviconRef = href
			}
		}
	}

	return out
}

func iconRelPriority(rel string) int {
	tokens := strings.Fields(strings.ToLower(rel))
	for _, tok := range tokens {
		if tok == "icon" {
			return 2
		}
	}
	for _, tok := range tokens {
		if tok == "apple-touch-icon" || tok == "apple-touch-icon-precomposed" {
			return 1
		}
	}
	return 0
}

func cleanHTMLText(raw string) string {
	unescaped := html.UnescapeString(raw)
	return strings.Join(strings.Fields(unescaped), " ")
}

func findHTMLTagEnd(s string, start int) int {
	var quote byte
	for i := start; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

func splitHTMLTagName(tagBody string) (name string, closing bool, rest string) {
	s := strings.TrimSpace(tagBody)
	if strings.HasPrefix(s, "/") {
		closing = true
		s = strings.TrimSpace(s[1:])
	}
	end := 0
	for end < len(s) {
		c := s[end]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '/' {
			break
		}
		end++
	}
	name = strings.ToLower(s[:end])
	rest = strings.TrimSpace(s[end:])
	rest = strings.TrimSuffix(rest, "/")
	return name, closing, strings.TrimSpace(rest)
}

func findClosingHTMLTagStart(s string, start int, tagName string) int {
	lower := strings.ToLower(s[start:])
	needle := "</" + tagName
	offset := 0
	for {
		idx := strings.Index(lower[offset:], needle)
		if idx < 0 {
			return -1
		}
		abs := start + offset + idx
		after := abs + len(needle)
		if after >= len(s) || s[after] == '>' || s[after] == ' ' || s[after] == '\t' || s[after] == '\n' || s[after] == '\r' {
			return abs
		}
		offset += idx + len(needle)
	}
}

func findClosingHTMLTag(s string, start int, tagName string) int {
	closeStart := findClosingHTMLTagStart(s, start, tagName)
	if closeStart < 0 {
		return -1
	}
	end := findHTMLTagEnd(s, closeStart+1)
	if end < 0 {
		return -1
	}
	return end + 1
}

func parseHTMLAttrs(s string) map[string]string {
	attrs := make(map[string]string)
	i := 0
	n := len(s)
	for i < n {
		for i < n && isHTMLSpace(s[i]) {
			i++
		}
		if i >= n {
			break
		}
		nameStart := i
		for i < n && !isHTMLSpace(s[i]) && s[i] != '=' && s[i] != '/' {
			i++
		}
		name := strings.ToLower(s[nameStart:i])
		for i < n && isHTMLSpace(s[i]) {
			i++
		}
		if name == "" {
			i++
			continue
		}
		if i >= n || s[i] != '=' {
			attrs[name] = ""
			continue
		}
		i++
		for i < n && isHTMLSpace(s[i]) {
			i++
		}
		if i >= n {
			attrs[name] = ""
			break
		}
		var val string
		if s[i] == '"' || s[i] == '\'' {
			q := s[i]
			i++
			valStart := i
			for i < n && s[i] != q {
				i++
			}
			val = s[valStart:i]
			if i < n {
				i++
			}
		} else {
			valStart := i
			for i < n && !isHTMLSpace(s[i]) {
				i++
			}
			val = s[valStart:i]
		}
		attrs[name] = val
	}
	return attrs
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
