package fandom

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/perennialtech/breezewiki-go/internal/config"
)

func TestProxyAllowlist(t *testing.T) {
	for _, u := range []string{
		"https://static.wikia.nocookie.net/test/images/A.png",
		"https://minecraft.fandom.com/wiki/Dirt",
		"https://a-b.fandom.com/",
	} {
		if !AllowedProxyURL(u) {
			t.Errorf("should allow %q", u)
		}
	}
	for _, u := range []string{
		"http://minecraft.fandom.com/wiki/Dirt",
		"https://minecraft.fandom.com.evil.test/wiki/Dirt",
		"https://evil.test/?url=https://minecraft.fandom.com/",
		"https://other.test/a",
		"https://minecraft.fandom.com@evil.test/wiki/A",
	} {
		if AllowedProxyURL(u) {
			t.Errorf("should reject %q", u)
		}
	}
}
func TestAPIAndSiteInfoCache(t *testing.T) {
	var count atomic.Int32
	var theme string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		theme = r.Header.Get("Cookie")
		if r.URL.Query().Get("meta") == "siteinfo" {
			_, _ = io.WriteString(w, `{"query":{"general":{"sitename":"Example Wiki","base":"/wiki/Front_Page"},"rightsinfo":{"text":"CC","url":"https://example.test"}}}`)
			return
		}
		if r.URL.Query().Get("page") != "Foo & Bar" {
			t.Errorf("page query: %q", r.URL.Query().Get("page"))
		}
		_, _ = io.WriteString(w, `{"parse":{"title":"Foo & Bar","text":"hello"}}`)
	}))
	defer remote.Close()
	c := New(config.New(map[string]string{"log_outgoing": "false"}))
	c.HTTP = remote.Client()
	c.Origin = func(string) string { return remote.URL }
	ctx := context.Background()
	res, err := c.API(ctx, "test", "", []Param{{"action", "parse"}, {"page", "Foo & Bar"}}, "dark")
	if err != nil || res.Status != 200 || theme != "theme=dark" {
		t.Fatalf("API %v %+v theme=%q", err, res, theme)
	}
	info := c.SiteInfo(ctx, "test", "")
	name, base := General(info)
	if name != "Example Wiki" || base != "Front_Page" {
		t.Fatalf("siteinfo %s %s", name, base)
	}
	_ = c.SiteInfo(ctx, "test", "")
	if count.Load() != 2 {
		t.Fatalf("siteinfo wasn't cached: %d calls", count.Load())
	}
}
func TestLanguageAPIAndSiteInfoCache(t *testing.T) {
	var paths []string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Query().Get("meta") == "siteinfo" {
			_, _ = fmt.Fprintf(w, `{"query":{"general":{"sitename":%q,"base":%q}}}`, r.URL.Path, r.URL.Path)
			return
		}
		_, _ = io.WriteString(w, `{"parse":{"title":"Page"}}`)
	}))
	defer remote.Close()
	c := New(config.New(nil))
	c.HTTP = remote.Client()
	c.Origin = func(string) string { return remote.URL }
	ctx := context.Background()
	if _, err := c.API(ctx, "test", "es", []Param{{"action", "parse"}, {"page", "Page"}}, ""); err != nil {
		t.Fatal(err)
	}
	spanish := c.SiteInfo(ctx, "test", "es")
	english := c.SiteInfo(ctx, "test", "")
	_ = c.SiteInfo(ctx, "test", "es")
	if len(paths) != 3 || paths[0] != "/es/api.php" || paths[1] != "/es/api.php" || paths[2] != "/api.php" {
		t.Fatalf("API paths and cache separation: %v", paths)
	}
	if String(spanish, "query", "general", "sitename") == String(english, "query", "general", "sitename") {
		t.Fatal("language variants shared siteinfo cache")
	}
}

func TestRefusalBackoff(t *testing.T) {
	var count atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, "blocked")
	}))
	defer remote.Close()
	c := New(config.New(map[string]string{"log_outgoing": "false"}))
	c.HTTP = remote.Client()
	c.Origin = func(string) string { return remote.URL }
	ctx := context.Background()
	for _, wiki := range []string{"alpha", "beta"} {
		res, err := c.Get(ctx, wiki, "/wiki/Page", "")
		if err != nil || res.Status != 403 {
			t.Fatalf("refusal: %d %v", res.Status, err)
		}
	}
	if count.Load() != 1 {
		t.Errorf("expected cross-wiki 30-second refusal cache; got %d calls", count.Load())
	}
}

func TestFailedSiteInfoIsRetried(t *testing.T) {
	attempts := 0
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"query":{"general":{"sitename":"Recovered Wiki"},"namespaces":{"6":{"name":"Archivo","canonical":"File"}}}}`)
	}))
	defer remote.Close()
	c := New(config.New(map[string]string{"log_outgoing": "false"}))
	c.HTTP = remote.Client()
	c.Origin = func(string) string { return remote.URL }
	first := c.SiteInfo(context.Background(), "test", "es")
	second := c.SiteInfo(context.Background(), "test", "es")
	if attempts != 2 || String(first, "query", "general", "sitename") == "Recovered Wiki" || String(second, "query", "general", "sitename") != "Recovered Wiki" {
		t.Fatalf("failed siteinfo permanently cached: attempts %d, first %v, second %v", attempts, first, second)
	}
}

func TestResolveAlias(t *testing.T) {
	var headCalls atomic.Int32
	var failOnce atomic.Bool
	failOnce.Store(true)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead {
			headCalls.Add(1)
			switch r.URL.Path {
			case "/bfdi/api.php":
				w.Header().Set("Location", "https://battlefordreamisland.fandom.com/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/wookieepedia/api.php":
				w.Header().Set("Location", "https://starwars.fandom.com/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/communaute/api.php":
				w.Header().Set("Location", "https://communaute.fandom.com/fr/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/wwwredir/api.php":
				w.Header().Set("Location", "https://www.fandom.com/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/extredir/api.php":
				w.Header().Set("Location", "https://example.org/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/notvalid/api.php":
				w.Header().Set("Location", "https://community.fandom.com/wiki/Community_Central:Not_a_valid_community")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/canonical/api.php":
				w.WriteHeader(http.StatusOK)
			case "/missing/api.php":
				w.WriteHeader(http.StatusNotFound)
			case "/flaky/api.php":
				if failOnce.Swap(false) {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				w.Header().Set("Location", "https://recovered.fandom.com/api.php")
				w.WriteHeader(http.StatusMovedPermanently)
			case "/denied/api.php":
				w.WriteHeader(http.StatusForbidden)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		_, _ = io.WriteString(w, `{"query":{"general":{"sitename":"Known"}}}`)
	}))
	defer remote.Close()

	c := New(config.New(map[string]string{"log_outgoing": "false"}))
	c.HTTP = remote.Client()
	c.Origin = func(wiki string) string { return remote.URL + "/" + wiki }
	ctx := context.Background()

	if got := c.ResolveAlias(ctx, "bfdi"); got != "battlefordreamisland" {
		t.Fatalf("bfdi -> %q, want battlefordreamisland", got)
	}
	before := headCalls.Load()
	if got := c.ResolveAlias(ctx, "BFDI"); got != "battlefordreamisland" || headCalls.Load() != before {
		t.Fatalf("cached alias lookup failed: got %q, calls %d -> %d", got, before, headCalls.Load())
	}
	if got := c.ResolveAlias(ctx, "wookieepedia"); got != "starwars" {
		t.Fatalf("wookieepedia -> %q, want starwars", got)
	}
	if got := c.ResolveAlias(ctx, "canonical"); got != "" {
		t.Fatalf("canonical -> %q, want empty", got)
	}
	before = headCalls.Load()
	if got := c.ResolveAlias(ctx, "canonical"); got != "" || headCalls.Load() != before {
		t.Fatalf("canonical wiki was not cached: got %q, calls %d -> %d", got, before, headCalls.Load())
	}
	if got := c.ResolveAlias(ctx, "communaute"); got != "" {
		t.Fatalf("same-host redirect -> %q, want empty", got)
	}
	for _, wiki := range []string{"wwwredir", "extredir", "notvalid", "missing"} {
		if got := c.ResolveAlias(ctx, wiki); got != "" {
			t.Fatalf("%s -> %q, want empty", wiki, got)
		}
	}
	if got := c.ResolveAlias(ctx, "flaky"); got != "" {
		t.Fatalf("first flaky call -> %q, want empty", got)
	}
	if got := c.ResolveAlias(ctx, "flaky"); got != "recovered" {
		t.Fatalf("retried flaky call -> %q, want recovered", got)
	}
	if got := c.ResolveAlias(ctx, "denied"); got != "" {
		t.Fatalf("denied call -> %q, want empty", got)
	}
	// A 403 on an alias probe must not trigger the 30-second Get deny cache.
	if res, err := c.Get(ctx, "alreadyfetched", "/api.php", ""); err != nil || res.Status != 200 {
		t.Fatalf("Get after alias 403: %d %v", res.Status, err)
	}
	// A successful same-host Get marks the wiki canonical so ResolveAlias makes no HEAD call.
	before = headCalls.Load()
	if got := c.ResolveAlias(ctx, "alreadyfetched"); got != "" || headCalls.Load() != before {
		t.Fatalf("alreadyfetched should be cached canonical: got %q, calls %d -> %d", got, before, headCalls.Load())
	}
}
