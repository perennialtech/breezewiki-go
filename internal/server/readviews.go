package server

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/perennialtech/breezewiki-go/internal/fandom"
)

// readView handles destinations that an ordinary action=parse cannot render.
func (s *Server) readView(w http.ResponseWriter, r *http.Request, wiki, lang, page string) bool {
	q := r.URL.Query()
	source := sourceURL(wiki, lang, page)
	if r.URL.RawQuery != "" {
		source += "?" + r.URL.RawQuery
	}
	special, subpage, hasSubpage := strings.Cut(page, "/")
	switch {
	case special == "Special:FilePath" && hasSubpage && subpage != "":
		s.specialFilePath(w, r, wiki, lang, subpage, source)
	case special == "Special:RandomInCategory" && hasSubpage && subpage != "":
		s.randomInCategory(w, r, wiki, lang, subpage, source)
	case special == "Special:PermanentLink" && hasSubpage && subpage != "":
		s.revisionViewWithID(w, r, wiki, lang, page, source, subpage, false)
	case special == "Special:Diff" && hasSubpage && subpage != "":
		from, to, hasTwo := strings.Cut(subpage, "/")
		if hasTwo && to != "" {
			s.revisionDiffRange(w, r, wiki, lang, page, source, from, to)
		} else {
			s.revisionDiffRange(w, r, wiki, lang, page, source, "", from)
		}
	case q.Get("diff") != "":
		s.revisionDiffRange(w, r, wiki, lang, page, source, requestParam(r, "oldid"), requestParam(r, "diff"))
	case q.Get("action") == "history":
		s.revisionList(w, r, wiki, lang, page, source, "revisions")
	case q.Get("action") == "info":
		s.pageInfo(w, r, wiki, lang, page, source)
	case q.Get("action") == "raw" || q.Get("oldid") != "" && (q.Get("action") == "" || q.Get("action") == "view"):
		s.revisionViewWithID(w, r, wiki, lang, page, source, requestParam(r, "oldid"), requestParam(r, "action") == "raw")
	case strings.HasPrefix(page, "Message_Wall:"):
		s.messageWall(w, r, wiki, lang, page, source)
	case strings.HasPrefix(page, "Map:"):
		s.interactiveMap(w, r, wiki, lang, page, source)
	case q.Get("action") != "" && q.Get("action") != "view",
		special == "Special:UserLogin",
		special == "Special:CreateAccount", special == "Special:Preferences",
		special == "Special:CreatePage":
		s.redirect(w, source)
	case special == "Special:RecentChanges":
		s.revisionList(w, r, wiki, lang, page, source, "recentchanges")
	case strings.HasPrefix(page, "Special:Contributions/"):
		s.revisionList(w, r, wiki, lang, page, source, "usercontribs")
	case special == "Special:Search":
		query := q.Get("query")
		if query == "" {
			query = q.Get("search")
		}
		s.redirect(w, wikiPrefix(wiki, lang)+"/search?q="+url.QueryEscape(query))
	case strings.HasPrefix(page, "Special:") && special != "Special:AllPages" && special != "Special:Random":
		// Localized special-page aliases must still be resolved by the usual router.
		if lang != "" {
			return false
		}
		s.specialContent(w, r, wiki, lang, page, source)
	default:
		return false
	}
	return true
}

func wikiPrefix(wiki, lang string) string {
	prefix := "/" + wiki
	if lang != "" {
		prefix += "/" + lang
	}
	return prefix
}

func (s *Server) readAPI(r *http.Request, wiki, lang string, params ...fandom.Param) map[string]any {
	params = append(params, param("format", "json"), param("formatversion", "2"))
	result, err := s.Fandom.API(r.Context(), wiki, lang, params, theme(r))
	if err != nil || result.Status != http.StatusOK {
		return nil
	}
	data, err := result.JSON()
	if err != nil || fandom.ErrorCode(data) != "" {
		return nil
	}
	return data
}

func (s *Server) readUnavailable(w http.ResponseWriter, r *http.Request, wiki, lang, page, source string) {
	content := `<p>This view is available <a href="` + quote(source) + `">on Fandom</a>.</p>`
	out, err := s.pageHTML(r, wiki, lang, strings.ReplaceAll(page, "_", " "), source, content, "", "", nil)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.html(w, http.StatusBadGateway, out)
}

func (s *Server) revisionViewWithID(w http.ResponseWriter, r *http.Request, wiki, lang, page, source, oldid string, raw bool) {
	if raw {
		params := []fandom.Param{param("action", "query"), param("prop", "revisions"),
			param("rvprop", "content"), param("rvslots", "main")}
		if oldid != "" {
			params = append(params, param("revids", oldid))
		} else {
			params = append(params, param("titles", page))
		}
		data := s.readAPI(r, wiki, lang, params...)
		revs := revisions(data)
		if len(revs) == 0 {
			s.readUnavailable(w, r, wiki, lang, page, source)
			return
		}
		code := fandom.String(revs[0], "slots", "main", "content")
		s.page(w, r, wiki, lang, "Source for "+strings.ReplaceAll(page, "_", " "), source,
			`<pre class="bw-page-source">`+quote(code)+`</pre>`,
			"", s.Fandom.SiteInfo(r.Context(), wiki, lang))
		return
	}
	data := s.readAPI(r, wiki, lang, param("action", "parse"), param("oldid", oldid),
		param("prop", "text|headhtml"))
	title := fandom.String(data, "parse", "title")
	if title == "" {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	content := `<p>Revision ` + quote(oldid) + ` · <a href="` + quote(linkTo(wiki, lang, title)) +
		`">Current version</a></p>` + fandom.ParseText(data)
	s.page(w, r, wiki, lang, title, source, content, fandom.String(data, "parse", "headhtml"),
		s.Fandom.SiteInfo(r.Context(), wiki, lang))
}

func revisions(data map[string]any) []any {
	pages := asList(fandom.Value(data, "query", "pages"))
	if len(pages) == 0 {
		return nil
	}
	return asList(fandom.Value(pages[0], "revisions"))
}

func revisionID(item any, key string) string {
	if n, ok := fandom.Value(item, key).(float64); ok && n > 0 {
		return fmt.Sprintf("%.0f", n)
	}
	return ""
}

func (s *Server) revisionDiffRange(w http.ResponseWriter, r *http.Request, wiki, lang, page, source, from, to string) {
	params := []fandom.Param{param("action", "compare"), param("prop", "title|ids|diff")}
	if from == "" {
		params = append(params, param("fromrev", to), param("torelative", "prev"))
	} else {
		params = append(params, param("fromrev", from))
		switch to {
		case "prev", "next", "cur":
			params = append(params, param("torelative", to))
		default:
			params = append(params, param("torev", to))
		}
	}
	data := s.readAPI(r, wiki, lang, params...)
	diff, ok := fandom.Value(data, "compare", "body").(string)
	if !ok {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	comparison := fandom.Value(data, "compare")
	fromLink := linkTo(wiki, lang, fandom.String(comparison, "fromtitle")) + "?oldid=" + revisionID(comparison, "fromrevid")
	toLink := linkTo(wiki, lang, fandom.String(comparison, "totitle")) + "?oldid=" + revisionID(comparison, "torevid")
	// The MediaWiki API returns table rows. A table wrapper preserves their structure.
	content := `<div class="table-scroller" role="region" aria-label="Scrollable revision comparison" tabindex="0"><table class="diff wikitable"><thead><tr><th scope="colgroup" colspan="2"><a href="` +
		quote(fromLink) + `">Earlier revision</a></th><th scope="colgroup" colspan="2"><a href="` + quote(toLink) +
		`">Later revision</a></th></tr></thead><tbody>` + diff + `</tbody></table></div>`
	if diff == "" {
		content += "<p>No changes between these revisions.</p>"
	}
	diffTitle := fandom.String(comparison, "totitle")
	if diffTitle == "" {
		diffTitle = strings.ReplaceAll(page, "_", " ")
	}
	s.page(w, r, wiki, lang, "Changes to "+diffTitle, source, content, "",
		s.Fandom.SiteInfo(r.Context(), wiki, lang))
}

func (s *Server) revisionList(w http.ResponseWriter, r *http.Request, wiki, lang, page, source, mode string) {
	title := "Recent changes"
	cursor, parentKey := "rccontinue", "old_revid"
	limit := "50"
	if rawLim := requestParam(r, "limit"); rawLim != "" {
		if n, err := strconv.Atoi(rawLim); err == nil && n > 0 && n <= 250 {
			limit = strconv.Itoa(n)
		}
	}
	nsFilter := ""
	if rawNS := requestParam(r, "namespace"); rawNS != "" {
		if n, err := strconv.Atoi(rawNS); err == nil && n >= 0 {
			nsFilter = strconv.Itoa(n)
		}
	}
	hideMinor := requestParam(r, "hideminor") == "1"
	hideBots := requestParam(r, "hidebots") == "1"

	params := []fandom.Param{param("action", "query")}
	switch mode {
	case "revisions":
		title = "History of " + strings.ReplaceAll(page, "_", " ")
		cursor, parentKey = "rvcontinue", "parentid"
		params = append(params, param("titles", page), param("prop", mode),
			param("rvlimit", limit), param("rvprop", "ids|timestamp|user|comment"))
	case "usercontribs":
		user := strings.ReplaceAll(strings.TrimPrefix(page, "Special:Contributions/"), "_", " ")
		title = "Contributions by " + user
		cursor, parentKey = "uccontinue", "parentid"
		params = append(params, param("list", mode), param("ucuser", user), param("uclimit", limit),
			param("ucprop", "ids|title|timestamp|comment"))
		if nsFilter != "" {
			params = append(params, param("ucnamespace", nsFilter))
		}
	default:
		params = append(params, param("list", mode), param("rclimit", limit), param("rctype", "edit|new"),
			param("rcprop", "ids|title|timestamp|user|comment"))
		if nsFilter != "" {
			params = append(params, param("rcnamespace", nsFilter))
		}
		var rcShow []string
		if hideMinor {
			rcShow = append(rcShow, "!minor")
		}
		if hideBots {
			rcShow = append(rcShow, "!bot")
		}
		if len(rcShow) > 0 {
			params = append(params, param("rcshow", strings.Join(rcShow, "|")))
		}
	}
	if next := requestParam(r, cursor); next != "" {
		params = append(params, param(cursor, next))
	}
	data := s.readAPI(r, wiki, lang, params...)
	if data == nil {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	list := asList(fandom.Value(data, "query", mode))
	if mode == "revisions" {
		list = revisions(data)
	}
	siteinfo := s.Fandom.SiteInfo(r.Context(), wiki, lang)
	var b strings.Builder
	if mode == "usercontribs" {
		user := strings.ReplaceAll(strings.TrimPrefix(page, "Special:Contributions/"), "_", " ")
		b.WriteString(userNavHTML(wiki, lang, user, "contribs"))
	}
	if mode == "recentchanges" || mode == "usercontribs" {
		fmt.Fprintf(&b, `<form class="bw-allpages-form" method="get" action="%s">`, quote(linkTo(wiki, lang, page)))
		b.WriteString(`<label>Namespace <select name="namespace"><option value="">All namespaces</option>`)
		type nsOpt struct {
			id   int
			name string
		}
		var nsOpts []nsOpt
		if nsMap, ok := fandom.Value(siteinfo, "query", "namespaces").(map[string]any); ok {
			for idStr, raw := range nsMap {
				id, err := strconv.Atoi(idStr)
				if err != nil || id < 0 {
					continue
				}
				name := fandom.String(raw, "name")
				if id == 0 && name == "" {
					name = "(Main)"
				}
				if name != "" {
					nsOpts = append(nsOpts, nsOpt{id: id, name: name})
				}
			}
		}
		sort.Slice(nsOpts, func(i, j int) bool { return nsOpts[i].id < nsOpts[j].id })
		for _, opt := range nsOpts {
			sel := ""
			if strconv.Itoa(opt.id) == nsFilter {
				sel = ` selected`
			}
			fmt.Fprintf(&b, `<option value="%d"%s>%s</option>`, opt.id, sel, quote(opt.name))
		}
		b.WriteString(`</select></label> `)
		b.WriteString(`<label>Limit <select name="limit">`)
		for _, opt := range []string{"50", "100", "250"} {
			sel := ""
			if opt == limit {
				sel = ` selected`
			}
			fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, opt, sel, opt)
		}
		b.WriteString(`</select></label> `)
		if mode == "recentchanges" {
			chk := func(v bool) string {
				if v {
					return ` checked`
				}
				return ""
			}
			fmt.Fprintf(&b, `<label><input type="checkbox" name="hideminor" value="1"%s> Hide minor</label> `, chk(hideMinor))
			fmt.Fprintf(&b, `<label><input type="checkbox" name="hidebots" value="1"%s> Hide bots</label> `, chk(hideBots))
		}
		b.WriteString(`<button type="submit">Filter</button></form>`)
	}
	b.WriteString(`<ul class="bw-revisions">`)
	for _, item := range list {
		name := fandom.String(item, "title")
		if name == "" {
			name = strings.ReplaceAll(page, "_", " ")
		}
		href := linkTo(wiki, lang, name)
		id, prev := revisionID(item, "revid"), revisionID(item, parentKey)
		fmt.Fprintf(&b, `<li><a href="%s">%s</a>`, quote(href), quote(name))
		if stamp := fandom.String(item, "timestamp"); id != "" && stamp != "" {
			fmt.Fprintf(&b, ` · <a href="%s"><time datetime="%s">%s</time></a>`,
				quote(href+"?oldid="+id), quote(stamp), quote(strings.ReplaceAll(strings.TrimSuffix(stamp, "Z"), "T", " ")+" UTC"))
		}
		if prev != "" && id != "" {
			fmt.Fprintf(&b, ` · <a href="%s">diff</a>`, quote(href+"?oldid="+prev+"&diff="+id))
		}
		if user := fandom.String(item, "user"); user != "" {
			fmt.Fprintf(&b, ` · <a href="%s">%s</a> (<a href="%s">contributions</a>)`,
				quote(linkTo(wiki, lang, "User:"+user)), quote(user), quote(linkTo(wiki, lang, "Special:Contributions/"+user)))
		}
		if comment := fandom.String(item, "comment"); comment != "" {
			b.WriteString(" · " + quote(comment))
		}
		b.WriteString("</li>")
	}
	b.WriteString("</ul>")
	if len(list) == 0 {
		b.WriteString("<p>No revisions found.</p>")
	}
	if next := fandom.String(data, "continue", cursor); next != "" {
		query := r.URL.Query()
		query.Set(cursor, next)
		fmt.Fprintf(&b, `<p><a href="?%s">Older entries</a></p>`, quote(query.Encode()))
	}
	s.page(w, r, wiki, lang, title, source, b.String(), "", siteinfo)
}

// specialContent keeps Fandom's public list and form markup with the platform
// shell and executable markup removed. GET forms and pagination stay local.
func (s *Server) specialContent(w http.ResponseWriter, r *http.Request, wiki, lang, page, source string) {
	path := strings.TrimPrefix(source, "https://"+wiki+".fandom.com")
	result, err := s.Fandom.GetWithoutDenyCache(r.Context(), wiki, path, theme(r))
	if err != nil || result.Status != http.StatusOK {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(result.Body)))
	if err != nil || doc.Find("#mw-content-text").Length() != 1 {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	body := doc.Find("#mw-content-text")
	cleanReadView(body, wikiPrefix(wiki, lang))
	body.Find(`.mw-widget-sizeFilterWidget input[name="size"]:not([aria-label], [aria-labelledby])`).
		SetAttr("aria-label", "Page size in bytes")
	content, err := body.Html()
	if err != nil {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	title := strings.TrimSpace(doc.Find("h1.page-header__title").First().Text())
	if title == "" {
		title = strings.ReplaceAll(page, "_", " ")
	}
	head, _ := doc.Find("body").First().Attr("class")
	s.page(w, r, wiki, lang, title, source, `<div class="mw-parser-output bw-special-content">`+content+`</div>`,
		`<body class="`+quote(head)+`">`, s.Fandom.SiteInfo(r.Context(), wiki, lang))
}

// cleanReadView retains only inert content and local GET forms.
func cleanReadView(body *goquery.Selection, prefix string) {
	body.Find("script,style,link,meta,base,noscript,iframe,object,embed,svg,.fandom-ad-placeholder").Remove()
	body.Find("form").Each(func(_ int, form *goquery.Selection) {
		method, _ := form.Attr("method")
		action, _ := form.Attr("action")
		if method != "" && !strings.EqualFold(method, "get") || action != "" && !strings.HasPrefix(action, "/wiki/Special:") {
			form.Remove()
		} else if action != "" {
			form.SetAttr("action", prefix+action)
		}
	})
	body.Find("*").Each(func(_ int, sel *goquery.Selection) {
		for _, attribute := range sel.Nodes[0].Attr {
			key := attribute.Key
			if strings.HasPrefix(key, "on") || key == "srcdoc" || key == "contenteditable" || strings.HasPrefix(key, "form") {
				sel.RemoveAttr(key)
				continue
			}
			if key == "href" || key == "src" || key == "poster" {
				u, err := url.Parse(strings.TrimSpace(attribute.Val))
				if err != nil || u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "mailto" {
					sel.RemoveAttr(key)
				}
			}
		}
	})
}

func (s *Server) pageInfo(w http.ResponseWriter, r *http.Request, wiki, lang, page, source string) {
	data := s.readAPI(r, wiki, lang,
		param("action", "query"),
		param("titles", page),
		param("prop", "info|revisions|categories|langlinks"),
		param("inprop", "protection|talkid|subjectid|displaytitle"),
		param("rvprop", "ids|timestamp|user|size"),
		param("cllimit", "max"),
		param("lllimit", "max"),
	)
	pages := asList(fandom.Value(data, "query", "pages"))
	if len(pages) == 0 {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	item, _ := pages[0].(map[string]any)
	if missing, _ := item["missing"].(bool); missing {
		s.notFound(w, r)
		return
	}
	title := fandom.String(item, "title")
	if title == "" {
		title = strings.ReplaceAll(page, "_", " ")
	}
	pageLink := linkTo(wiki, lang, title)
	var b strings.Builder
	b.WriteString(`<div class="mw-parser-output">`)
	fmt.Fprintf(&b, `<p><a href="%s">Read page</a> · <a href="%s?action=history">History</a> · <a href="%s?action=raw">View source</a> · <a href="%s">What links here</a></p>`,
		quote(pageLink), quote(pageLink), quote(pageLink), quote(linkTo(wiki, lang, "Special:WhatLinksHere/"+title)))
	b.WriteString(`<h2>Basic information</h2><table class="wikitable mw-page-info"><tbody>`)
	writeRow := func(label, val string) {
		if val != "" {
			fmt.Fprintf(&b, `<tr><th scope="row">%s</th><td>%s</td></tr>`, quote(label), val)
		}
	}
	displayTitle := fandom.String(item, "displaytitle")
	if displayTitle == "" {
		displayTitle = title
	}
	writeRow("Display title", quote(displayTitle))
	if pid, ok := item["pageid"].(float64); ok && pid > 0 {
		writeRow("Page ID", fmt.Sprintf("%.0f", pid))
	}
	if ns, ok := item["ns"].(float64); ok {
		writeRow("Namespace ID", fmt.Sprintf("%.0f", ns))
	}
	writeRow("Content model", quote(fandom.String(item, "contentmodel")))
	writeRow("Page content language", quote(fandom.String(item, "pagelanguage")))
	if length, ok := item["length"].(float64); ok {
		writeRow("Page length (in bytes)", fmt.Sprintf("%.0f", length))
	}
	revs := asList(item["revisions"])
	if len(revs) > 0 {
		rev := revs[0]
		if revID := revisionID(rev, "revid"); revID != "" {
			writeRow("Latest revision", fmt.Sprintf(`<a href="%s?oldid=%s">%s</a>`, quote(pageLink), quote(revID), quote(revID)))
		}
		if ts := fandom.String(rev, "timestamp"); ts != "" {
			writeRow("Latest edit date", fmt.Sprintf(`<time datetime="%s">%s</time>`, quote(ts), quote(strings.ReplaceAll(strings.TrimSuffix(ts, "Z"), "T", " ")+" UTC")))
		}
		if user := fandom.String(rev, "user"); user != "" {
			writeRow("Latest editor", fmt.Sprintf(`<a href="%s">%s</a>`, quote(linkTo(wiki, lang, "User:"+user)), quote(user)))
		}
	}
	protections := asList(item["protection"])
	if len(protections) > 0 {
		var parts []string
		for _, prot := range protections {
			pt := fandom.String(prot, "type")
			level := fandom.String(prot, "level")
			expiry := fandom.String(prot, "expiry")
			if pt != "" && level != "" {
				entry := pt + ": " + level
				if expiry != "" && expiry != "infinity" {
					entry += " (expires " + expiry + ")"
				}
				parts = append(parts, quote(entry))
			}
		}
		writeRow("Page protection", strings.Join(parts, ", "))
	}
	b.WriteString(`</tbody></table>`)
	if cats := asList(item["categories"]); len(cats) > 0 {
		fmt.Fprintf(&b, `<h2>Categories (%d)</h2><ul>`, len(cats))
		for _, c := range cats {
			ct := fandom.String(c, "title")
			if ct != "" {
				fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, quote(linkTo(wiki, lang, ct)), quote(strings.TrimPrefix(ct, "Category:")))
			}
		}
		b.WriteString(`</ul>`)
	}
	if lls := asList(item["langlinks"]); len(lls) > 0 {
		fmt.Fprintf(&b, `<h2>Other languages (%d)</h2><ul>`, len(lls))
		for _, ll := range lls {
			llLang := fandom.String(ll, "lang")
			llTitle := fandom.String(ll, "title")
			if llLang != "" {
				fmt.Fprintf(&b, `<li>%s: %s</li>`, quote(llLang), quote(llTitle))
			}
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`</div>`)
	s.page(w, r, wiki, lang, "Information for "+title, source, b.String(), "", s.Fandom.SiteInfo(r.Context(), wiki, lang))
}

func (s *Server) specialFilePath(w http.ResponseWriter, r *http.Request, wiki, lang, filename, source string) {
	params := []fandom.Param{
		param("action", "query"),
		param("titles", normalizeFileTitle(filename)),
		param("prop", "imageinfo"),
		param("iiprop", "url"),
	}
	width := 0
	if rawW := requestParam(r, "width"); rawW != "" {
		if n, err := strconv.Atoi(rawW); err == nil && n > 0 {
			width = n
			params = append(params, param("iiurlwidth", strconv.Itoa(n)))
		}
	}
	data := s.readAPI(r, wiki, lang, params...)
	pages := asList(fandom.Value(data, "query", "pages"))
	if len(pages) == 0 {
		s.notFound(w, r)
		return
	}
	infos := asList(fandom.Value(pages[0], "imageinfo"))
	if len(infos) == 0 {
		s.notFound(w, r)
		return
	}
	dest := ""
	if width > 0 {
		dest = fandom.String(infos[0], "thumburl")
	}
	if dest == "" {
		dest = fandom.String(infos[0], "url")
	}
	if dest == "" {
		s.readUnavailable(w, r, wiki, lang, "Special:FilePath/"+filename, source)
		return
	}
	if s.Config.True("strict_proxy") && fandom.AllowedProxyURL(dest) {
		dest = "/proxy?dest=" + url.QueryEscape(dest)
	}
	s.redirect(w, dest)
}

func (s *Server) randomInCategory(w http.ResponseWriter, r *http.Request, wiki, lang, category, source string) {
	catTitle := category
	if !strings.HasPrefix(strings.ToLower(catTitle), "category:") {
		catTitle = "Category:" + catTitle
	}
	data := s.readAPI(r, wiki, lang,
		param("action", "query"),
		param("list", "categorymembers"),
		param("cmtitle", catTitle),
		param("cmlimit", "500"),
	)
	members := asList(fandom.Value(data, "query", "categorymembers"))
	if len(members) == 0 {
		s.notFound(w, r)
		return
	}
	pick := members[rand.IntN(len(members))]
	title := fandom.String(pick, "title")
	if title == "" {
		s.notFound(w, r)
		return
	}
	s.redirect(w, linkTo(wiki, lang, title))
}
