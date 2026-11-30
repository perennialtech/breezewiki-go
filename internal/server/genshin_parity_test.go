package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestGenshinNavigationAndLanguages(t *testing.T) {
	nav := map[string]any{"query": map[string]any{"allmessages": []any{map[string]any{
		"content": "*Character|Characters\n**Character/List|Character list\n**|Guides\n***Guide/Part #Details|A & B",
	}}}}
	article := map[string]any{"parse": map[string]any{
		"title": "Genshin Impact Wiki", "text": `<p>Home content</p>`,
		"langlinks": []map[string]string{
			{"autonym": "日本語", "url": "https://genshin-impact.fandom.com/ja/wiki/"},
			{"autonym": "Italiano", "url": "https://genshinimpact.fandom.com/it/wiki/"},
		},
	}}
	info := map[string]any{"query": map[string]any{"general": map[string]string{
		"base": "https://genshin-impact.fandom.com/wiki/Genshin_Impact_Wiki",
	}}}
	for _, jsonp := range []bool{false, true} {
		mode := "false"
		if jsonp {
			mode = "true"
		}
		t.Run(mode, func(t *testing.T) {
			s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": mode}, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Query().Get("meta") {
				case "allmessages":
					_ = json.NewEncoder(w).Encode(nav)
				case "siteinfo":
					_ = json.NewEncoder(w).Encode(info)
				default:
					_ = json.NewEncoder(w).Encode(article)
				}
			})
			const path = "/genshin-impact/wiki/Genshin_Impact_Wiki"
			res := response(s, "GET", path, nil, nil)
			if jsonp {
				if !strings.Contains(res.Body.String(), "callback=proxy.navigation") {
					t.Fatal("navigation is missing from the JSONP dependencies")
				}
				post := jsonString(map[string]any{"wikiname": "genshin-impact", "path": "Genshin_Impact_Wiki",
					"wikipage": article, "siteinfo": info, "navigation": nav})
				res = response(s, "POST", path, strings.NewReader(post), map[string]string{"Origin": "https://example.com"})
			}
			for _, want := range []string{
				`/genshin-impact/wiki/Character/List`, `/genshin-impact/wiki/Guide/Part#Details`, `A &amp; B`,
				`/genshin-impact/ja/wiki/`, `/genshinimpact/it/wiki/`, `/genshin-impact/f`,
				`/genshin-impact/wiki/Genshin_Impact_Wiki?action=raw`, `Home content`,
			} {
				if res.Code != 200 || !strings.Contains(res.Body.String(), want) {
					t.Errorf("status %d missing %q", res.Code, want)
				}
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(res.Body.String()))
			if err != nil {
				t.Fatal(err)
			}
			if doc.Find("header.bw-header #bw-wiki-navigation .bw-wiki-navigation").Length() != 1 ||
				doc.Find("#content .bw-wiki-navigation, header.bw-header h1").Length() != 0 {
				t.Fatal("the wiki navigation should be inside the toolbar and the article title should be outside it")
			}
			if doc.Find("html[lang=en] header > a[href='#bw-main']").Length() != 1 ||
				doc.Find("main#bw-main[tabindex='-1']").Length() != 1 {
				t.Fatal("the wiki page should declare a language and provide a focusable skip target")
			}
		})
	}
}

func TestHomepageReadViews(t *testing.T) {
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/wiki/Special:NewPages":
			_, _ = io.WriteString(w, `<h1 class="page-header__title">New pages</h1><div id="mw-content-text">
			<form action="/wiki/Special:NewPages" method="get"><input name="limit"></form>
			<a href="/index.php?title=Special%3ANewPages&amp;offset=next">More</a>
			<a href="/wiki/Quest">Quest</a><script>excluded-script</script>
			<img src="https://static.wikia.nocookie.net/image.png" onerror="excluded-handler">
			<a href="javascript:excluded-url">Unsafe</a></div>`)
		case r.URL.Path == "/f":
			_, _ = io.WriteString(w, `<main class="home-page-desktop__main"><article class="standard-post">
				<section><a href="/f/p/123">A wiki discussion</a></section><footer>Excluded footer</footer>
			</article></main>`)
		case q.Get("action") == "compare":
			if q.Get("fromrev") != "100" || q.Get("torev") != "200" {
				t.Errorf("comparison received %s", q.Encode())
			}
			_, _ = io.WriteString(w, `{"compare":{"fromtitle":"Quest","totitle":"Quest","fromrevid":100,"torevid":200,"body":"<tr><td>Earlier</td><td>Later</td></tr>"}}`)
		case q.Get("list") == "recentchanges":
			_, _ = io.WriteString(w, `{"continue":{"rccontinue":"next|1"},"query":{"recentchanges":[{"title":"Quest","revid":200,"old_revid":100,"timestamp":"2026-11-18T08:00:00Z","user":"Editor"}]}}`)
		default:
			upstreamAPI(w, r)
		}
	})
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/wiki/Special:NewPages", []string{`action="/genshin-impact/wiki/Special:NewPages"`, `href="/genshin-impact/wiki/Special:NewPages?offset=next"`, `href="/genshin-impact/wiki/Quest"`}},
		{"/f", []string{`href="/genshin-impact/f/p/123"`, "A wiki discussion"}},
		{"/wiki/Quest?oldid=100&diff=200", []string{`Quest?oldid=100"`, `<tr><td>Earlier</td><td>Later</td></tr>`}},
		{"/wiki/Special:RecentChanges", []string{`Quest?oldid=100&amp;diff=200"`, `?rccontinue=next%7C1"`, `Special:Contributions/Editor"`}},
	} {
		res := response(s, "GET", "/genshin-impact"+tc.path, nil, nil)
		for _, text := range tc.want {
			if res.Code != 200 || !strings.Contains(res.Body.String(), text) {
				t.Errorf("%s status %d missing %q", tc.path, res.Code, text)
			}
		}
		for _, text := range []string{"excluded-script", "excluded-handler", "excluded-url", "Excluded footer"} {
			if strings.Contains(res.Body.String(), text) {
				t.Errorf("%s retained %q", tc.path, text)
			}
		}
	}
	res := response(s, "GET", "/genshin-impact/wiki/Quest?action=edit&section=2", nil, nil)
	if res.Code != http.StatusFound || res.Header().Get("Location") != "https://genshin-impact.fandom.com/wiki/Quest?action=edit&section=2" {
		t.Fatalf("edit handoff %d %s", res.Code, res.Header().Get("Location"))
	}
}

func TestReadViewNavigationAndMediaWikiViews(t *testing.T) {
	nav := map[string]any{"query": map[string]any{"allmessages": []any{map[string]any{
		"content": "*Character|Characters",
	}}}}
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("meta") == "allmessages":
			_ = json.NewEncoder(w).Encode(nav)
		case q.Get("action") == "parse" && q.Get("oldid") == "2216140":
			_, _ = io.WriteString(w, `{"parse":{"title":"Quest","text":"<p>Archived quest revision</p>"}}`)
		case q.Get("action") == "compare":
			if q.Get("fromrev") == "2216140" && q.Get("torelative") == "prev" {
				_, _ = io.WriteString(w, `{"compare":{"fromtitle":"Quest","totitle":"Quest","fromrevid":2216139,"torevid":2216140,"body":"<tr><td>Old</td><td>New</td></tr>"}}`)
				return
			}
			if q.Get("fromrev") == "100" && q.Get("torev") == "200" {
				_, _ = io.WriteString(w, `{"compare":{"fromtitle":"Quest","totitle":"Quest","fromrevid":100,"torevid":200,"body":"<tr><td>A</td><td>B</td></tr>"}}`)
				return
			}
			t.Errorf("unexpected compare query: %s", q.Encode())
		case q.Get("prop") == "info|revisions|categories|langlinks":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"pageid":42,"ns":0,"title":"Genshin Impact Wiki","contentmodel":"wikitext","pagelanguage":"en","length":1234,"displaytitle":"Genshin Impact Wiki","protection":[{"type":"edit","level":"sysop","expiry":"infinity"}],"revisions":[{"revid":999,"timestamp":"2026-11-30T10:00:00Z","user":"Editor"}],"categories":[{"title":"Category:Genshin Impact Wiki"}]}]}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	perm := response(s, "GET", "/genshin-impact/wiki/Special:PermanentLink/2216140", nil, nil)
	for _, want := range []string{"Archived quest revision", "Revision 2216140", `<ul class="bw-wiki-navigation">`, `/genshin-impact/wiki/Character`} {
		if perm.Code != 200 || !strings.Contains(perm.Body.String(), want) {
			t.Errorf("PermanentLink %d missing %q", perm.Code, want)
		}
	}

	diff1 := response(s, "GET", "/genshin-impact/wiki/Special:Diff/2216140", nil, nil)
	for _, want := range []string{"Changes to Quest", "<tr><td>Old</td><td>New</td></tr>", `<ul class="bw-wiki-navigation">`} {
		if diff1.Code != 200 || !strings.Contains(diff1.Body.String(), want) {
			t.Errorf("Special:Diff single %d missing %q", diff1.Code, want)
		}
	}

	diff2 := response(s, "GET", "/genshin-impact/wiki/Special:Diff/100/200", nil, nil)
	if diff2.Code != 200 || !strings.Contains(diff2.Body.String(), "<tr><td>A</td><td>B</td></tr>") {
		t.Errorf("Special:Diff range %d", diff2.Code)
	}

	info := response(s, "GET", "/genshin-impact/wiki/Genshin_Impact_Wiki?action=info", nil, nil)
	for _, want := range []string{"Information for Genshin Impact Wiki", "Page ID", "42", "edit: sysop", `href="/genshin-impact/wiki/User:Editor"`, `href="/genshin-impact/wiki/Category:Genshin_Impact_Wiki"`, `<ul class="bw-wiki-navigation">`} {
		if info.Code != 200 || !strings.Contains(info.Body.String(), want) {
			t.Errorf("action=info %d missing %q", info.Code, want)
		}
	}
}

func TestMessageWallAndUserNavigation(t *testing.T) {
	s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("list") == "users" && q.Get("ususers") == "MartinZ02":
			_, _ = io.WriteString(w, `{"query":{"users":[{"userid":29389294,"name":"MartinZ02"}]}}`)
		case q.Get("controller") == "MessageWall" && q.Get("method") == "getThreads" && q.Get("wallOwnerId") == "29389294":
			_, _ = io.WriteString(w, `{"_links":{"next":[{"href":"/next"}]},"_embedded":{"threads":[{"id":"4400000000000534956","title":"Edit discussion","postCount":2,"createdBy":{"name":"ErielVanya"},"creationDate":{"epochSecond":1783527836},"jsonModel":"{\"type\":\"doc\",\"content\":[{\"type\":\"paragraph\",\"content\":[{\"type\":\"text\",\"text\":\"Hello from wall\"}]}]}"}]}}`)
		case q.Get("controller") == "MessageWall" && q.Get("method") == "getThread" && q.Get("threadId") == "4400000000000534956":
			_, _ = io.WriteString(w, `{"id":"4400000000000534956","firstPostId":"10","title":"Edit discussion","createdBy":{"name":"ErielVanya"},"creationDate":{"epochSecond":1783527836},"jsonModel":"{\"type\":\"doc\",\"content\":[{\"type\":\"paragraph\",\"content\":[{\"type\":\"text\",\"text\":\"Opening post\"}]}]}","_embedded":{"doc:posts":[{"id":"10","createdBy":{"name":"ErielVanya"},"jsonModel":"{}"},{"id":"11","createdBy":{"name":"MartinZ02"},"creationDate":{"epochSecond":1783528000},"jsonModel":"{\"type\":\"doc\",\"content\":[{\"type\":\"paragraph\",\"content\":[{\"type\":\"text\",\"text\":\"Reply text\"}]}]}"}]}}`)
		case q.Get("action") == "parse" && q.Get("page") == "User:MartinZ02":
			_, _ = io.WriteString(w, `{"parse":{"title":"User:MartinZ02","text":"<p>Bio text</p>"}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	wall := response(s, "GET", "/genshin-impact/wiki/Message_Wall:MartinZ02", nil, nil)
	for _, want := range []string{
		"Message Wall:MartinZ02", "Edit discussion", "Hello from wall", "ErielVanya",
		`href="/genshin-impact/wiki/Message_Wall:MartinZ02?threadId=4400000000000534956"`,
		`href="/genshin-impact/wiki/Message_Wall:MartinZ02?page=1"`,
		`href="/genshin-impact/wiki/User:MartinZ02"`,
		`href="/genshin-impact/wiki/Special:Contributions/MartinZ02"`,
	} {
		if wall.Code != 200 || !strings.Contains(wall.Body.String(), want) {
			t.Errorf("Message_Wall list %d missing %q", wall.Code, want)
		}
	}

	thread := response(s, "GET", "/genshin-impact/wiki/Message_Wall:MartinZ02?threadId=4400000000000534956", nil, nil)
	for _, want := range []string{"Opening post", "Reply text", "All messages on MartinZ02&#39;s wall"} {
		if thread.Code != 200 || !strings.Contains(thread.Body.String(), want) {
			t.Errorf("Message_Wall thread %d missing %q", thread.Code, want)
		}
	}

	userPage := response(s, "GET", "/genshin-impact/wiki/User:MartinZ02", nil, nil)
	for _, want := range []string{"Bio text", `class="bw-user-nav"`, `href="/genshin-impact/wiki/Message_Wall:MartinZ02"`} {
		if userPage.Code != 200 || !strings.Contains(userPage.Body.String(), want) {
			t.Errorf("User page %d missing %q", userPage.Code, want)
		}
	}
}

func TestInteractiveMapView(t *testing.T) {
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("prop") == "revisions" && q.Get("titles") == "Map:Enkanomiya":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"title":"Map:Enkanomiya","revisions":[{"slots":{"main":{"content":"{\"mapImage\":\"Enkanomiya Map.png\",\"description\":\"Underground region\",\"coordinateOrder\":\"xy\",\"origin\":\"bottom-left\",\"mapBounds\":[[0,0],[3400,3400]],\"pageCategories\":[\"Interactive Maps\"],\"categories\":[{\"id\":\"2\",\"name\":\"Area\",\"color\":\"#FFC500\"}],\"markers\":[{\"id\":\"1\",\"categoryId\":\"2\",\"position\":[1360,1576],\"popup\":{\"title\":\"Enkanomiya\",\"image\":\"File:Enkanomiya.png\",\"link\":{\"label\":\"Enkanomiya\",\"url\":\"Enkanomiya\"}}}]}"}}}]}]}}`)
		case q.Get("prop") == "imageinfo":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"title":"File:Enkanomiya Map.png","imageinfo":[{"url":"https://static.wikia.nocookie.net/gensin-impact/images/e/e0/Enkanomiya_Map.png","width":3400,"height":3400}]},{"title":"File:Enkanomiya.png","imageinfo":[{"thumburl":"https://static.wikia.nocookie.net/gensin-impact/images/e/e1/Enkanomiya.png","url":"https://static.wikia.nocookie.net/gensin-impact/images/e/e1/Enkanomiya.png","width":640,"height":360}]}]}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	res := response(s, "GET", "/genshin-impact/wiki/Map:Enkanomiya", nil, nil)
	for _, want := range []string{
		"Enkanomiya", "Underground region", `class="bw-map"`, `class="bw-map-data"`,
		"Enkanomiya_Map.png", `/genshin-impact/wiki/Enkanomiya`,
		`/genshin-impact/wiki/Special:AllMaps`, `/genshin-impact/wiki/Category:Interactive_Maps`,
	} {
		if res.Code != 200 || !strings.Contains(res.Body.String(), want) {
			t.Errorf("Map:Enkanomiya %d missing %q", res.Code, want)
		}
	}
}

func TestAllPagesCategoryAndSearchParity(t *testing.T) {
	var seenNS, seenPrefix, seenOffset string
	s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("list") {
		case "allpages":
			seenNS = q.Get("apnamespace")
			seenPrefix = q.Get("apprefix")
			_, _ = io.WriteString(w, `{"query":{"allpages":[{"title":"Category:Food"}]},"continue":{"apcontinue":"Category:Gems"}}`)
		case "categorymembers":
			_, _ = io.WriteString(w, `{"query":{"categorymembers":[{"title":"Category:Dishes","type":"subcat"},{"title":"Sweet Madame","type":"page"},{"title":"File:Item Sweet Madame.png","type":"file"}]}}`)
		case "search":
			seenOffset = q.Get("sroffset")
			_, _ = io.WriteString(w, `{"query":{"searchinfo":{"totalhits":120},"search":[{"title":"Furina","snippet":"Hydro <span class=\"searchmatch\">Furina</span> <script>x</script>","timestamp":"2026-11-30T00:00:00Z","wordcount":500,"size":4200}]},"continue":{"sroffset":50}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	all := response(s, "GET", "/genshin-impact/wiki/Special:AllPages?namespace=14&prefix=F", nil, nil)
	if all.Code != 200 || seenNS != "14" || seenPrefix != "F" ||
		!strings.Contains(all.Body.String(), `class="bw-allpages-form"`) ||
		!strings.Contains(all.Body.String(), `namespace=14&amp;prefix=F`) {
		t.Fatalf("AllPages filter: %d ns=%q prefix=%q", all.Code, seenNS, seenPrefix)
	}

	cat := response(s, "GET", "/genshin-impact/wiki/Category:Consumables", nil, nil)
	for _, want := range []string{"Subcategories (1)", "Pages (1)", "Media (1)", "Category:Dishes", "Sweet Madame", "File:Item Sweet Madame.png"} {
		if cat.Code != 200 || !strings.Contains(cat.Body.String(), want) {
			t.Errorf("Category grouping %d missing %q", cat.Code, want)
		}
	}

	search := response(s, "GET", "/genshin-impact/search?q=Furina&offset=50", nil, nil)
	for _, want := range []string{"1 results shown (120 total)", `<mark class="searchmatch">Furina</mark>`, "Previous results", "More results"} {
		if search.Code != 200 || !strings.Contains(search.Body.String(), want) {
			t.Errorf("Search parity %d missing %q", search.Code, want)
		}
	}
	if seenOffset != "50" || strings.Contains(search.Body.String(), "<script>x</script>") {
		t.Fatalf("Search offset=%q or unsafe snippet", seenOffset)
	}
}

func TestDiscussionCategoriesSortingAndPagination(t *testing.T) {
	var seenForum, seenSort, seenPage string
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("controller") == "DiscussionThread" && q.Get("method") == "getThreads" {
			seenForum = q.Get("forumId")
			seenSort = q.Get("sortKey")
			seenPage = q.Get("page")
			_, _ = io.WriteString(w, `{"_links":{"next":[{"href":"/next"}]},"_embedded":{"forums":[{"id":"1","name":"Root Forum"},{"id":"2025468","name":"General"},{"id":"4400000000000011204","name":"Lore & Theories"}],"threads":[{"id":"999","title":"Snezhnaya Lore","forumId":"4400000000000011204","forumName":"Lore & Theories","postCount":4,"upvoteCount":12,"createdBy":{"name":"Alice"},"creationDate":{"epochSecond":1783527836},"jsonModel":"{\"type\":\"doc\",\"content\":[{\"type\":\"paragraph\",\"content\":[{\"type\":\"text\",\"text\":\"Deep lore\"}]}]}"}]}}`)
			return
		}
		upstreamAPI(w, r)
	})

	res := response(s, "GET", "/genshin-impact/f?catId=4400000000000011204&sort=trending&page=1", nil, nil)
	for _, want := range []string{"Snezhnaya Lore", "Deep lore", "Lore &amp; Theories", "General", "Newer posts", "Older posts", `/genshin-impact/f/p/999`} {
		if res.Code != 200 || !strings.Contains(res.Body.String(), want) {
			t.Errorf("discussion feed %d missing %q", res.Code, want)
		}
	}
	if seenForum != "4400000000000011204" || seenSort != "trending" || seenPage != "1" {
		t.Fatalf("unexpected query params forum=%q sort=%q page=%q", seenForum, seenSort, seenPage)
	}
}

func TestFilePathRandomInCategoryAndRecentChangesFilters(t *testing.T) {
	var seenRCNS, seenRCShow, seenRCLimit string
	s, _ := mockServer(t, nil, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("prop") == "imageinfo" && q.Get("titles") == "File:Genshin-Impact-Logo.png":
			_, _ = io.WriteString(w, `{"query":{"pages":[{"title":"File:Genshin-Impact-Logo.png","imageinfo":[{"url":"https://static.wikia.nocookie.net/gensin-impact/images/2/2a/Genshin-Impact-Logo.png","thumburl":"https://static.wikia.nocookie.net/gensin-impact/images/2/2a/Genshin-Impact-Logo.png/revision/latest/scale-to-width-down/200"}]}]}}`)
		case q.Get("list") == "categorymembers" && q.Get("cmtitle") == "Category:Playable_Characters":
			_, _ = io.WriteString(w, `{"query":{"categorymembers":[{"title":"Furina"}]}}`)
		case q.Get("list") == "recentchanges":
			seenRCNS = q.Get("rcnamespace")
			seenRCShow = q.Get("rcshow")
			seenRCLimit = q.Get("rclimit")
			_, _ = io.WriteString(w, `{"query":{"recentchanges":[{"title":"Furina","revid":10,"old_revid":9,"timestamp":"2026-11-30T10:00:00Z","user":"Editor"}]}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	fp := response(s, "GET", "/genshin-impact/wiki/Special:FilePath/Genshin-Impact-Logo.png?width=200", nil, nil)
	if fp.Code != 302 || !strings.Contains(fp.Header().Get("Location"), "scale-to-width-down/200") {
		t.Fatalf("Special:FilePath %d -> %q", fp.Code, fp.Header().Get("Location"))
	}

	ric := response(s, "GET", "/genshin-impact/wiki/Special:RandomInCategory/Playable_Characters", nil, nil)
	if ric.Code != 302 || ric.Header().Get("Location") != "/genshin-impact/wiki/Furina" {
		t.Fatalf("Special:RandomInCategory %d -> %q", ric.Code, ric.Header().Get("Location"))
	}

	rc := response(s, "GET", "/genshin-impact/wiki/Special:RecentChanges?namespace=0&hideminor=1&hidebots=1&limit=100", nil, nil)
	if rc.Code != 200 || seenRCNS != "0" || seenRCShow != "!minor|!bot" || seenRCLimit != "100" ||
		!strings.Contains(rc.Body.String(), `name="hideminor"`) {
		t.Fatalf("RecentChanges filter %d ns=%q show=%q limit=%q", rc.Code, seenRCNS, seenRCShow, seenRCLimit)
	}
}

func TestUniversalWikiNavigationAndDiscussionPolls(t *testing.T) {
	nav := map[string]any{"query": map[string]any{"allmessages": []any{map[string]any{
		"content": "*Characters|Characters\n**Weapons|Weapons",
	}}}}
	s, _ := mockServer(t, map[string]string{"feature_jsonp::enabled": "false"}, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("meta") == "allmessages":
			_ = json.NewEncoder(w).Encode(nav)
		case q.Get("controller") == "DiscussionThread" && q.Get("method") == "getThreads":
			_, _ = io.WriteString(w, `{"_embedded":{"forums":[],"threads":[{"id":"500","title":"Poll thread","forumName":"General","postCount":1,"upvoteCount":3,"createdBy":{"name":"Alice"},"jsonModel":"{}","_embedded":{"attachments":[{"polls":[{"question":"Best element?","totalVotes":10,"answers":[{"text":"Hydro","votes":7},{"text":"Cryo","votes":3}]}]}]}}]}}`)
		default:
			upstreamAPI(w, r)
		}
	})

	// Non-Genshin wiki should also receive its MediaWiki:Wiki-navigation automatically.
	other := response(s, "GET", "/starwars/wiki/Sample_Page", nil, nil)
	for _, want := range []string{`<ul class="bw-wiki-navigation">`, `/starwars/wiki/Characters`, `/starwars/wiki/Weapons`} {
		if other.Code != 200 || !strings.Contains(other.Body.String(), want) {
			t.Errorf("universal nav on starwars %d missing %q", other.Code, want)
		}
	}

	poll := response(s, "GET", "/starwars/f?sort=trending", nil, nil)
	for _, want := range []string{`class="bw-poll"`, "Best element?", "Hydro", "70% (7)", "30% (3)", "10 votes"} {
		if poll.Code != 200 || !strings.Contains(poll.Body.String(), want) {
			t.Errorf("discussion poll %d missing %q", poll.Code, want)
		}
	}
}
