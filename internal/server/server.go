// Package server serves BreezeWiki's HTTP routes and static assets.
package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/perennialtech/breezewiki-go"
	"github.com/perennialtech/breezewiki-go/internal/config"
	"github.com/perennialtech/breezewiki-go/internal/fandom"
	"github.com/perennialtech/breezewiki-go/internal/render"
)

var wikiPath = regexp.MustCompile(`^/([a-zA-Z0-9-]{1,50})(?:/(.*))?$`)
var languagePath = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9-]*)/(wiki(?:/.*)?|search|comments)$`)
var redirectMessage = regexp.MustCompile(`(?is)<[^>]*class=["'][^"']*\bredirectMsg\b[^"']*["'][^>]*>.*?<a\b[^>]*href=["']([^"']+)["']`)

type Server struct {
	Config       *config.Config
	Fandom       *fandom.Client
	StaticDir    string
	genericCache genericCache
	navigation   sync.Map
}

// New serves embedded assets by default. Set StaticDir to override them from disk.
func New(cfg *config.Config, client *fandom.Client) *Server {
	if cfg == nil {
		cfg = config.New(nil)
	}
	if client == nil {
		client = fandom.New(cfg)
	}
	return &Server{Config: cfg, Fandom: client}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.Config.True("access_log::enabled") {
		log.Printf("%s %s %s", r.RemoteAddr, r.Method, r.URL.RequestURI())
	}
	s.serve(w, r)
}
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	pasted := ""
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		pasted = pastedFandomTarget(r.URL)
	}
	if s.subdomain(w, r, pasted) {
		return
	}
	if pasted != "" {
		s.redirect(w, pasted)
		return
	}
	uri := r.URL.Path
	// Upstream fixes semicolon parsing, treating each semicolon as page text.
	if uri == "/buddyfight/wiki/It_Doesn't_Work!!" && r.URL.Query().Has("b") {
		s.redirect(w, "/stampylongnose/wiki/It_Works")
		return
	}
	if uri == "/" {
		s.home(w)
		return
	}
	if uri == "/robots.txt" || strings.HasPrefix(uri, "/static/") {
		s.static(w, r, uri)
		return
	}
	switch uri {
	case "/proxy":
		s.proxy(w, r)
		return
	case "/search":
		s.globalSearch(w, r)
		return
	case "/set-user-settings":
		s.setUserSettings(w, r)
		return
	}
	if m := wikiPath.FindStringSubmatch(uri); m != nil {
		wiki, rest := m[1], m[2]
		var canonical string
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			canonical = s.Fandom.ResolveAlias(r.Context(), wiki)
		}
		if canonical != "" {
			escaped := r.URL.EscapedPath()
			suffix := strings.TrimPrefix(escaped, "/")
			i := 0
			for n := 0; n < len(wiki); n++ {
				if suffix[i] == '%' {
					i += 3
				} else {
					i++
				}
			}
			suffix = suffix[i:]
			target := "/" + canonical + suffix + querySuffix(r.URL)
			s.redirect(w, target)
			return
		}
		lang := ""
		if language := languagePath.FindStringSubmatch(rest); language != nil && language[1] != "wiki" {
			lang, rest = language[1], language[2]
		}
		if page, ok := strings.CutPrefix(rest, "wiki/"); ok && page != "" &&
			(r.Method == http.MethodGet || r.Method == http.MethodHead) && s.readView(w, r, wiki, lang, page) {
			return
		}
		switch {
		case rest == "wiki/Special:Random":
			s.randomPage(w, r, wiki, lang)
			return
		case rest == "wiki/Special:AllPages":
			s.article(w, r, wiki, lang, "Special:AllPages", "allpages")
			return
		case strings.HasPrefix(rest, "wiki/Category:") && len(rest) > len("wiki/Category:"):
			s.article(w, r, wiki, lang, strings.TrimPrefix(rest, "wiki/"), "category")
			return
		case strings.HasPrefix(rest, "wiki/File:") && len(rest) > len("wiki/File:"):
			s.article(w, r, wiki, lang, strings.TrimPrefix(rest, "wiki/"), "file")
			return
		case strings.HasPrefix(rest, "wiki/") && len(rest) > len("wiki/"):
			page := strings.TrimPrefix(rest, "wiki/")
			kind := "wiki"
			if lang != "" && strings.Contains(page, ":") && !s.Config.True("feature_jsonp::enabled") {
				siteinfo := s.Fandom.SiteInfo(r.Context(), wiki, lang)
				switch specialPageKind(siteinfo, page) {
				case "random":
					s.randomPage(w, r, wiki, lang)
					return
				case "allpages":
					s.article(w, r, wiki, lang, "Special:AllPages", "allpages")
					return
				}
				kind = namespaceKind(siteinfo, page)
			}
			s.article(w, r, wiki, lang, page, kind)
			return
		case rest == "f" || strings.HasPrefix(rest, "f/"):
			s.discussion(w, r, wiki, rest)
			return
		case rest == "comments":
			s.comments(w, r, wiki, lang)
			return
		case rest == "search":
			s.article(w, r, wiki, lang, "", "search")
			return
		case rest == "" || rest == "wiki" || rest == "wiki/":
			s.redirect(w, s.wikiHome(r, wiki, lang)+querySuffix(r.URL))
			return
		}
	}
	s.notFound(w, r)
}
func specialPageKind(info map[string]any, page string) string {
	prefix, name, ok := strings.Cut(page, ":")
	if !ok {
		return ""
	}
	normalize := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", " ")) }
	ns := fandom.String(info, "query", "namespaces", "-1", "name")
	canonical := fandom.String(info, "query", "namespaces", "-1", "canonical")
	specialNS := strings.EqualFold(prefix, "Special") || ns != "" && strings.EqualFold(prefix, ns) || canonical != "" && strings.EqualFold(prefix, canonical)
	aliases, _ := fandom.Value(info, "query", "namespacealiases").([]any)
	for _, alias := range aliases {
		id, _ := fandom.Value(alias, "id").(float64)
		if id == -1 && strings.EqualFold(prefix, fandom.String(alias, "alias")) {
			specialNS = true
		}
	}
	if !specialNS {
		return ""
	}
	pages, _ := fandom.Value(info, "query", "specialpagealiases").([]any)
	for _, pageAlias := range pages {
		realName := fandom.String(pageAlias, "realname")
		kind := ""
		switch strings.ToLower(realName) {
		case "randompage":
			kind = "random"
		case "allpages":
			kind = "allpages"
		}
		if kind == "" {
			continue
		}
		if normalize(name) == normalize(realName) {
			return kind
		}
		names, _ := fandom.Value(pageAlias, "aliases").([]any)
		for _, alias := range names {
			value, _ := alias.(string)
			if normalize(name) == normalize(value) {
				return kind
			}
		}
	}
	return ""
}

func namespaceKind(info map[string]any, page string) string {
	prefix, _, _ := strings.Cut(page, ":")
	for _, namespace := range []struct {
		id   int
		kind string
	}{{6, "file"}, {14, "category"}} {
		name := fandom.String(info, "query", "namespaces", strconv.Itoa(namespace.id), "name")
		if name != "" && strings.EqualFold(prefix, name) ||
			strings.EqualFold(prefix, fandom.String(info, "query", "namespaces", strconv.Itoa(namespace.id), "canonical")) {
			return namespace.kind
		}
		aliases, _ := fandom.Value(info, "query", "namespacealiases").([]any)
		for _, alias := range aliases {
			id, _ := fandom.Value(alias, "id").(float64)
			if int(id) == namespace.id && strings.EqualFold(prefix, fandom.String(alias, "alias")) {
				return namespace.kind
			}
		}
	}
	return "wiki"
}

func (s *Server) common(w http.ResponseWriter) {
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Link", fmt.Sprintf("<%s>; rel=preload; as=style, <%s>; rel=preload; as=script, <%s>; rel=preload; as=font; crossorigin; type=font/woff2",
		s.staticURL("main.css"), s.staticURL("preact.js"),
		s.staticURL("source-sans-pro-v21-vietnamese_latin-ext_latin_greek-ext_greek_cyrillic-ext_cyrillic-regular.woff2")))
}
func (s *Server) staticURL(name string) string {
	if s.StaticDir != "" {
		p := filepath.Join(s.StaticDir, name)
		if st, err := os.Stat(p); err == nil {
			return "/static/" + name + "?t=" + strconv.FormatInt(st.ModTime().Unix(), 10)
		}
		return "/static/" + name
	}
	data, err := fs.ReadFile(breezewiki.StaticFiles(), name)
	if err != nil {
		return "/static/" + name
	}
	digest := sha256.Sum256(data)
	return fmt.Sprintf("/static/%s?t=%x", name, digest[:8])
}
func (s *Server) html(w http.ResponseWriter, status int, body string) {
	s.common(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}
func (s *Server) internalError(w http.ResponseWriter, err error) {
	log.Printf("server error: %v", err)
	s.html(w, 500, "<!doctype html><html><body><h1>Internal server error</h1><pre>"+html.EscapeString(err.Error())+"</pre></body></html>")
}
func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.html(w, 404, "<html><body><h1>Not found.</h1><pre>"+html.EscapeString(r.Method+" "+r.URL.RequestURI())+"</pre></body></html>")
}
func (s *Server) redirect(w http.ResponseWriter, dest string) {
	s.common(w)
	w.Header().Set("Location", dest)
	s.html(w, 302, "<html><head><title>Redirecting...</title></head><body>Redirecting to <a href=\""+html.EscapeString(dest)+"\">"+html.EscapeString(dest)+"</a>...</body></html>")
}
func (s *Server) subdomain(w http.ResponseWriter, r *http.Request, target string) bool {
	origin := r.Header.Get("X-Canonical-Origin")
	if origin == "" {
		origin = s.Config.Get("canonical_origin")
	}
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := r.Host
	if strings.HasSuffix(host, "."+u.Hostname()) {
		wiki := strings.TrimSuffix(host, "."+u.Hostname())
		if !strings.Contains(wiki, ".") && wiki != "" {
			if target == "" {
				target = "/" + wiki + r.URL.EscapedPath() + querySuffix(r.URL)
			}
			s.redirect(w, strings.TrimRight(origin, "/")+target)
			return true
		}
	}
	return false
}
func (s *Server) wikiHome(r *http.Request, wiki, lang string) string {
	info := s.Fandom.SiteInfo(r.Context(), wiki, lang)
	_, base := fandom.General(info)
	return linkTo(wiki, lang, base)
}
func (s *Server) globalSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	wiki := q.Get("wikiname")
	if wiki == "" {
		s.common(w)
		http.Error(w, "Requires wikiname and q parameters.", 400)
		return
	}
	if !fandom.ValidWiki(wiki) {
		s.notFound(w, r)
		return
	}
	if canonical := s.Fandom.ResolveAlias(r.Context(), wiki); canonical != "" {
		wiki = canonical
	}
	if q.Get("q") == "" {
		s.redirect(w, s.wikiHome(r, wiki, ""))
		return
	}
	s.redirect(w, "/"+wiki+"/search?q="+url.QueryEscape(q.Get("q")))
}
func (s *Server) page(w http.ResponseWriter, r *http.Request, wiki, lang, title, source, raw, head string, siteinfo map[string]any) {
	rewritten, err := rewriteContent(raw, wiki, lang, s.Config.True("strict_proxy"))
	if err != nil {
		s.internalError(w, err)
		return
	}
	navigation := ""
	if hasWikiNavigation(wiki, lang) {
		var err error
		navigation, err = rewriteContent(articleNavigation(wiki, lang, title, siteinfo, s.loadNavigation(r, wiki, lang), nil), wiki, lang, false)
		if err != nil {
			s.internalError(w, err)
			return
		}
	}
	s.layout(w, r, wiki, lang, title, source, rewritten, head, navigation, siteinfo)
}
func (s *Server) layout(w http.ResponseWriter, r *http.Request, wiki, lang, title, source, content, head, navigation string, siteinfo map[string]any) {
	out, err := s.pageHTML(r, wiki, lang, title, source, content, head, navigation, siteinfo)
	if err != nil {
		s.internalError(w, err)
		return
	}
	if r.Method != http.MethodPost && r.URL.Query().Get("redirect") != "no" {
		if m := redirectMessage.FindStringSubmatch(out); m != nil {
			s.redirect(w, html.UnescapeString(m[1]))
			return
		}
	}
	s.html(w, 200, out)
}
func (s *Server) pageHTML(r *http.Request, wiki, lang, title, source, content, head, navigation string, siteinfo map[string]any) (string, error) {
	if siteinfo == nil {
		siteinfo = fandom.DefaultSiteInfo
	}
	origin := s.Config.Get("canonical_origin")
	out, err := render.Page(content, render.Options{Wiki: wiki, Lang: lang, Title: title, SourceURL: source,
		CanonicalOrigin: origin, ApplicationName: s.Config.Get("application_name"),
		Theme: theme(r), SiteInfo: siteinfo, HeadHTML: head, Path: r.URL.Path, EscapedPath: r.URL.EscapedPath(),
		CurrentURL: r.URL.RequestURI(), Notices: notices(r),
		ExternalNoticeHTML:       s.genericNotice(r.Context(), wiki, title),
		WikiNavigationHTML:       navigation,
		DisableSearchSuggestions: !s.Config.True("feature_search_suggestions"),
		StaticURL:                s.staticURL})
	if err != nil {
		return "", err
	}
	return s.adjustPageAssets(out, r, wiki, lang), nil
}
func rewriteContent(raw, wiki, lang string, strict bool) (string, error) {
	if strict {
		return render.RewriteWithProxy(raw, wiki, lang, true)
	}
	return render.Rewrite(raw, wiki, lang)
}
func theme(r *http.Request) string {
	c, err := r.Cookie("theme")
	if err != nil {
		return "default"
	}
	switch c.Value {
	case "light", "dark", "default":
		return c.Value
	}
	return "default"
}
func notices(r *http.Request) []string {
	cookie, err := r.Cookie("notices")
	if err != nil || cookie.Value == "" {
		return nil
	}
	return strings.Split(cookie.Value, "|")
}

func (s *Server) static(w http.ResponseWriter, r *http.Request, uri string) {
	root := s.StaticDir
	rel := ""
	if uri == "/robots.txt" {
		rel = "robots.txt"
	} else if strings.HasPrefix(uri, "/static/") {
		rel = strings.TrimPrefix(uri, "/static/")
	} else {
		s.notFound(w, r)
		return
	}
	if rel == "" || strings.Contains(rel, "\\") || strings.Contains(rel, "..") {
		s.notFound(w, r)
		return
	}
	var embedded fs.FS
	if root == "" {
		embedded = breezewiki.StaticFiles()
		info, err := fs.Stat(embedded, rel)
		if err != nil || !info.Mode().IsRegular() {
			s.notFound(w, r)
			return
		}
	} else {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !info.Mode().IsRegular() {
			s.notFound(w, r)
			return
		}
	}
	s.common(w)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Referrer-Policy", "same-origin")
	if s.Config.True("debug") {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	}
	if ct := assetMIME(rel); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if embedded != nil {
		http.ServeFileFS(w, r, embedded, rel)
	} else {
		http.ServeFile(w, r, filepath.Join(root, filepath.FromSlash(rel)))
	}
}

func assetMIME(filename string) string {
	switch filepath.Ext(filename) {
	case ".css":
		return "text/css"
	case ".js":
		return "text/javascript"
	case ".txt":
		return "text/plain"
	case ".woff2":
		return "font/woff2"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	}
	return mime.TypeByExtension(filepath.Ext(filename))
}
func sourceURL(wiki, lang, page string) string {
	return "https://" + wiki + ".fandom.com" + strings.TrimPrefix(linkTo(wiki, lang, page), "/"+wiki)
}
func quote(v string) string { return html.EscapeString(v) }
func linkTo(wiki, lang, title string) string {
	// MediaWiki page titles encode slashes as path separators.
	p := strings.ReplaceAll(title, " ", "_")
	segments := strings.Split(p, "/")
	for i, seg := range segments {
		segments[i] = pathEscape(seg)
	}
	prefix := "/" + wiki
	if lang != "" {
		prefix += "/" + lang
	}
	return prefix + "/wiki/" + strings.Join(segments, "/")
}
func pathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c <= 0x1f || c > 0x7e || strings.ContainsRune("%;?`{} \"#<>", rune(c)) {
			fmt.Fprintf(&b, "%%%02X", c)
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
func jsonString(v any) string                         { b, _ := json.Marshal(v); return string(b) }
func requestParam(r *http.Request, key string) string { return r.URL.Query().Get(key) }
func wrapError(where string, err error) error         { return fmt.Errorf("%s: %w", where, err) }
