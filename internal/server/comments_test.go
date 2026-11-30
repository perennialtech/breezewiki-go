package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/perennialtech/breezewiki-go/internal/fandom"
)

func commentFixture() map[string]any {
	post := func(name, model string) map[string]any {
		return map[string]any{
			"createdBy":    map[string]any{"name": name},
			"creationDate": map[string]any{"epochSecond": 1731100000},
			"jsonModel":    model,
		}
	}
	return map[string]any{
		"totalCount": 21,
		"links":      map[string]any{"next": "https://test.fandom.com/wikia.php?page=2"},
		"threads": []any{map[string]any{
			"firstPost": post("Alice", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello <script>alert(1)</script>","marks":[{"type":"strong"}]}]}]}`),
			"posts":     []any{post("Bob", `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Reply with link","marks":[{"type":"link","attrs":{"href":"javascript:alert(1)"}}]}]}]}`)},
		}},
	}
}

func TestPublicArticleCommentsAndPagination(t *testing.T) {
	calls := 0
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wikia.php" {
			upstreamAPI(w, r)
			return
		}
		calls++
		q := r.URL.Query()
		if q.Get("controller") != "ArticleCommentsController" || q.Get("method") != "getComments" || q.Get("title") != "Page & Title" || q.Get("namespace") != "0" || q.Get("page") != "0" {
			t.Errorf("comment request: %s", r.URL)
		}
		_ = json.NewEncoder(w).Encode(commentFixture())
	})
	got := response(s, "GET", "/test/comments?title=Page+%26+Title", nil, nil)
	if got.Code != 200 {
		t.Fatalf("HTTP %d: %s", got.Code, got.Body.String())
	}
	for _, needle := range []string{"21 comments", "Alice", "Bob", "Reply with link", "<strong>Hello &lt;script&gt;alert(1)&lt;/script&gt;</strong>", `data-comments-page="1"`} {
		if !strings.Contains(got.Body.String(), needle) {
			t.Errorf("missing %q", needle)
		}
	}
	if strings.Contains(got.Body.String(), "href=\"javascript:") || calls != 1 {
		t.Fatalf("unsafe link or wrong call count: %d", calls)
	}
}

func TestArticleCommentsAppearAfterJSONPPost(t *testing.T) {
	s, _ := mockServer(t, nil, upstreamAPI)
	initial := response(s, "GET", "/test/wiki/Example", nil, nil)
	if !strings.Contains(initial.Body.String(), "comments.js") {
		t.Fatal("comments script not loaded on article page")
	}
	posted := map[string]any{"wikiname": "test", "path": "Example", "wikipage": map[string]any{"parse": map[string]any{"title": "Example", "text": "<p>Body</p>"}}, "siteinfo": fandom.DefaultSiteInfo}
	body, _ := json.Marshal(posted)
	got := response(s, "POST", "/test/wiki/Example", bytes.NewReader(body), map[string]string{"Origin": "https://example.com"})
	if got.Code != 200 || !strings.Contains(got.Body.String(), `id="comments"`) || !strings.Contains(got.Body.String(), `data-comments-url="/test/comments?title=Example"`) {
		t.Fatalf("JSONP POST comment placeholder: %d %s", got.Code, got.Body.String())
	}
	direct, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, upstreamAPI)
	shown := response(direct, "GET", "/test/wiki/Example", nil, nil)
	if shown.Code != 200 || !strings.Contains(shown.Body.String(), `id="comments"`) {
		t.Fatalf("direct page missing comments: %d", shown.Code)
	}
}

func TestCommentsFailureDoesNotBreakArticle(t *testing.T) {
	s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wikia.php" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, "blocked")
			return
		}
		upstreamAPI(w, r)
	})
	got := response(s, "GET", "/test/comments?title=Example", nil, nil)
	if got.Code == 200 {
		t.Fatalf("blocked comments reported success: %s", got.Body.String())
	}
	article := response(s, "GET", "/test/wiki/Example", nil, nil)
	if article.Code != 200 {
		t.Fatalf("comment fetch failure broke articles: HTTP %d", article.Code)
	}
}

func TestCommentImageUsesStrictProxyAndCodeBlock(t *testing.T) {
	imageURL := "https://static.wikia.nocookie.net/test-image"
	s, _ := mockServer(t, map[string]string{"strict_proxy": "true"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wikia.php" {
			upstreamAPI(w, r)
			return
		}
		data := commentFixture()
		thread := data["threads"].([]any)[0].(map[string]any)
		post := thread["firstPost"].(map[string]any)
		post["jsonModel"] = `{"type":"doc","content":[{"type":"code_block","content":[{"type":"text","text":"first\n  second"}]},{"type":"image","attrs":{"id":0}}]}`
		post["attachments"] = map[string]any{"contentImages": []any{map[string]any{"id": 210, "position": 0, "url": imageURL}}}
		_ = json.NewEncoder(w).Encode(data)
	})
	got := response(s, "GET", "/test/comments?title=Page", nil, nil)
	if got.Code != 200 {
		t.Fatalf("HTTP %d", got.Code)
	}
	for _, want := range []string{`src="/proxy?dest=https%3A%2F%2Fstatic.wikia.nocookie.net%2Ftest-image"`, "<pre>first\n  second</pre>"} {
		if !strings.Contains(got.Body.String(), want) {
			t.Errorf("missing %q in %s", want, got.Body.String())
		}
	}
	if strings.Contains(got.Body.String(), `src="https://static.wikia.nocookie.net`) {
		t.Fatal("image bypassed strict proxy")
	}
}

func TestCommentsUseZeroBasedPages(t *testing.T) {
	var requested string
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.Query().Get("page")
		page := commentFixture()
		page["links"] = map[string]any{"prev": "https://example.invalid/page=0"}
		_ = json.NewEncoder(w).Encode(page)
	})
	got := response(s, "GET", "/test/comments?title=Page&page=0", nil, nil)
	if got.Code != 200 || requested != "0" {
		t.Fatalf("page zero %d %q", got.Code, requested)
	}
	older := response(s, "GET", "/test/comments?title=Page&page=1", nil, nil)
	if older.Code != 200 || requested != "1" || !strings.Contains(older.Body.String(), `data-comments-page="0"`) {
		t.Fatalf("newer comments link missing at page one: %d %q", older.Code, requested)
	}
}

func TestCommentNamespaceAndDeepLinks(t *testing.T) {
	var requestedNS, requestedTitle string
	s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/wikia.php":
			requestedNS = q.Get("namespace")
			requestedTitle = q.Get("title")
			data := commentFixture()
			thread := data["threads"].([]any)[0].(map[string]any)
			thread["id"] = "4400000000000551120"
			thread["posts"].([]any)[0].(map[string]any)["id"] = "4400000000002491913"
			_ = json.NewEncoder(w).Encode(data)
		case q.Get("action") == "parse" && strings.HasPrefix(q.Get("page"), "User_blog:"):
			_, _ = io.WriteString(w, `{"parse":{"title":"User blog:Alice/Post","text":"<p>Blog body</p>"}}`)
		case q.Get("action") == "parse" && strings.HasPrefix(q.Get("page"), "User:"):
			_, _ = io.WriteString(w, `{"parse":{"title":"User:Alice","text":"<p>User body</p>"}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	blog := response(s, "GET", "/test/wiki/User_blog:Alice/Post", nil, nil)
	if blog.Code != 200 || !strings.Contains(blog.Body.String(), `data-comments-url="/test/comments?title=Alice%2FPost&amp;namespace=500"`) {
		t.Fatalf("User_blog comments placeholder: %d %s", blog.Code, blog.Body.String())
	}

	user := response(s, "GET", "/test/wiki/User:Alice", nil, nil)
	if user.Code != 200 || strings.Contains(user.Body.String(), `id="comments"`) {
		t.Fatalf("User page should not include article comments: %d", user.Code)
	}

	deep := response(s, "GET", "/test/wiki/Example?commentId=4400000000000551120", nil, nil)
	if deep.Code != 200 || !strings.Contains(deep.Body.String(), `id="comments"`) {
		t.Fatalf("commentId deep link should render locally, got %d", deep.Code)
	}

	got := response(s, "GET", "/test/comments?title=Alice%2FPost&namespace=500", nil, nil)
	if got.Code != 200 || requestedNS != "500" || requestedTitle != "Alice/Post" ||
		!strings.Contains(got.Body.String(), `id="comment-4400000000000551120"`) ||
		!strings.Contains(got.Body.String(), `id="reply-4400000000002491913"`) {
		t.Fatalf("blog comment fetch: %d ns=%q title=%q body=%s", got.Code, requestedNS, requestedTitle, got.Body.String())
	}
}

func TestCommentRewritesFandomWikiLinksLocally(t *testing.T) {
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		data := commentFixture()
		thread := data["threads"].([]any)[0].(map[string]any)
		post := thread["firstPost"].(map[string]any)
		post["jsonModel"] = `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Neuvillette","marks":[{"type":"link","attrs":{"href":"https://genshin-impact.fandom.com/wiki/Neuvillette#Lore"}}]},{"type":"text","text":" and "},{"type":"text","text":"Forum","marks":[{"type":"link","attrs":{"href":"https://genshin-impact.fandom.com/f/p/123"}}]}]}]}`
		_ = json.NewEncoder(w).Encode(data)
	})
	got := response(s, "GET", "/genshin-impact/comments?title=Enkanomiya", nil, nil)
	for _, want := range []string{`href="/genshin-impact/wiki/Neuvillette#Lore"`, `href="/genshin-impact/f/p/123"`} {
		if got.Code != 200 || !strings.Contains(got.Body.String(), want) {
			t.Errorf("comment link rewrite %d missing %q in %s", got.Code, want, got.Body.String())
		}
	}
	if strings.Contains(got.Body.String(), "genshin-impact.fandom.com") {
		t.Fatalf("comment leaked raw Fandom link: %s", got.Body.String())
	}
}
