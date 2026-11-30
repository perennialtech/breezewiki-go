package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type discussionForum struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type discussionPoll struct {
	Question   string `json:"question"`
	TotalVotes int    `json:"totalVotes"`
	Answers    []struct {
		Text  string `json:"text"`
		Votes int    `json:"votes"`
	} `json:"answers"`
}

type discussionFeedResponse struct {
	Embedded struct {
		Forums  []discussionForum `json:"forums"`
		Threads []struct {
			ID          string `json:"id"`
			Title       string `json:"title"`
			ForumID     string `json:"forumId"`
			ForumName   string `json:"forumName"`
			PostCount   int    `json:"postCount"`
			UpvoteCount int    `json:"upvoteCount"`
			JSONModel   string `json:"jsonModel"`
			RawContent  string `json:"rawContent"`
			IsDeleted   bool   `json:"isDeleted"`
			CreatedBy   struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"createdBy"`
			CreationDate struct {
				EpochSecond int64 `json:"epochSecond"`
			} `json:"creationDate"`
			Embedded struct {
				Attachments []struct {
					ContentImages []struct {
						Position int    `json:"position"`
						URL      string `json:"url"`
					} `json:"contentImages"`
					Polls []discussionPoll `json:"polls"`
				} `json:"attachments"`
			} `json:"_embedded"`
		} `json:"threads"`
	} `json:"_embedded"`
	Links map[string][]struct {
		Href string `json:"href"`
	} `json:"_links"`
}

func (s *Server) discussion(w http.ResponseWriter, r *http.Request, wiki, route string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	if route == "f" && (q.Has("catId") || q.Has("page") || q.Has("sort")) {
		s.discussionFeed(w, r, wiki)
		return
	}
	path := (&url.URL{Path: "/" + route, RawQuery: r.URL.RawQuery}).RequestURI()
	source := "https://" + wiki + ".fandom.com" + path
	result, err := s.Fandom.GetWithoutDenyCache(r.Context(), wiki, path, theme(r))
	if err != nil || result.Status != http.StatusOK {
		s.readUnavailable(w, r, wiki, "", "Discussions", source)
		return
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(result.Body)))
	if err != nil {
		s.readUnavailable(w, r, wiki, "", "Discussions", source)
		return
	}
	body := doc.Find(".post-details-desktop__main").First()
	var content string
	title := "Discussions"
	if body.Length() > 0 {
		body.Find(".desktop-reply-create,.post-footer,button,input,textarea").Remove()
		cleanDiscussion(body, "/"+wiki)
		content, err = body.Html()
	} else {
		posts := doc.Find("article.standard-post")
		if posts.Length() == 0 && doc.Find(".home-page-desktop__main,.user-posts-desktop__main,.tags-page").Length() == 0 {
			s.readUnavailable(w, r, wiki, "", title, source)
			return
		}
		if heading := strings.TrimSpace(doc.Find("h1").First().Text()); heading != "" && route != "f" {
			title = heading
		}
		var b strings.Builder
		posts.Each(func(_ int, post *goquery.Selection) {
			post.ChildrenFiltered("footer").Remove()
			post.Find("button,input,textarea").Remove()
			cleanDiscussion(post, "/"+wiki)
			if text, err := post.Html(); err == nil {
				b.WriteString("<article>" + text + "</article>")
			}
		})
		content = b.String()
		if posts.Length() == 0 {
			content = "<p>No discussions to show.</p>"
		}
	}
	if err != nil {
		s.readUnavailable(w, r, wiki, "", title, source)
		return
	}
	var header strings.Builder
	fmt.Fprintf(&header, `<p><a href="/%s/f">Discussion home</a> · <a href="/%s/f?sort=trending">Trending</a> · <a href="/%s/f?page=1">Browse older posts</a> · <a href="%s">Open on Fandom</a></p>`,
		quote(wiki), quote(wiki), quote(wiki), quote(source))
	s.page(w, r, wiki, "", title, source, header.String()+`<div class="bw-discussion">`+content+`</div>`, "",
		s.Fandom.SiteInfo(r.Context(), wiki, ""))
}

func (s *Server) discussionFeed(w http.ResponseWriter, r *http.Request, wiki string) {
	q := r.URL.Query()
	catID := strings.TrimSpace(q.Get("catId"))
	sortMode := strings.TrimSpace(q.Get("sort"))
	if sortMode != "trending" {
		sortMode = "latest"
	}
	pageNum := 0
	if raw := q.Get("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			pageNum = n
		}
	}
	apiQ := url.Values{}
	apiQ.Set("controller", "DiscussionThread")
	apiQ.Set("method", "getThreads")
	apiQ.Set("limit", "20")
	apiQ.Set("page", strconv.Itoa(pageNum))
	if sortMode == "trending" {
		apiQ.Set("sortKey", "trending")
	} else {
		apiQ.Set("sortKey", "creation_date")
		apiQ.Set("sortDirection", "descending")
	}
	if catID != "" {
		apiQ.Set("forumId", catID)
	}
	source := "https://" + wiki + ".fandom.com/f"
	res, err := s.Fandom.GetWithoutDenyCache(r.Context(), wiki, "/wikia.php?"+apiQ.Encode(), "")
	if err != nil || res.Status != http.StatusOK {
		s.readUnavailable(w, r, wiki, "", "Discussions", source)
		return
	}
	var data discussionFeedResponse
	if err := json.Unmarshal(res.Body, &data); err != nil {
		s.readUnavailable(w, r, wiki, "", "Discussions", source)
		return
	}
	var b strings.Builder
	base := "/" + wiki + "/f"
	buildURL := func(cat, sortVal string, p int) string {
		v := url.Values{}
		if cat != "" {
			v.Set("catId", cat)
		}
		if sortVal == "trending" {
			v.Set("sort", "trending")
		}
		if p > 0 {
			v.Set("page", strconv.Itoa(p))
		}
		if enc := v.Encode(); enc != "" {
			return base + "?" + enc
		}
		return base
	}
	fmt.Fprintf(&b, `<p><a href="%s">All discussions</a> · <a href="%s">Latest</a> · <a href="%s">Trending</a> · <a href="%s">Open on Fandom</a></p>`,
		quote(base), quote(buildURL(catID, "latest", 0)), quote(buildURL(catID, "trending", 0)), quote(source))

	if len(data.Embedded.Forums) > 0 {
		b.WriteString(`<nav class="bw-discussion-cats" aria-label="Discussion categories">`)
		wrote := false
		for _, f := range data.Embedded.Forums {
			if f.ID == "" || f.Name == "" || f.Name == "Root Forum" {
				continue
			}
			if wrote {
				b.WriteString(` · `)
			}
			wrote = true
			href := buildURL(f.ID, sortMode, 0)
			if f.ID == catID {
				fmt.Fprintf(&b, `<a href="%s" aria-current="page"><strong>%s</strong></a>`, quote(href), quote(f.Name))
			} else {
				fmt.Fprintf(&b, `<a href="%s">%s</a>`, quote(href), quote(f.Name))
			}
		}
		b.WriteString(`</nav>`)
	}

	b.WriteString(`<div class="bw-discussion">`)
	strictProxy := s.Config.True("strict_proxy")
	shown := 0
	for _, thread := range data.Embedded.Threads {
		if thread.IsDeleted {
			continue
		}
		shown++
		postURL := fmt.Sprintf("/%s/f/p/%s", wiki, url.PathEscape(thread.ID))
		b.WriteString(`<article class="bw-wall-thread">`)
		heading := thread.Title
		if heading == "" {
			heading = "Discussion post"
		}
		fmt.Fprintf(&b, `<h3><a href="%s">%s</a></h3>`, quote(postURL), quote(heading))
		b.WriteString(`<div class="bw-comments__meta">`)
		if thread.CreatedBy.Name != "" {
			fmt.Fprintf(&b, `<a href="%s"><strong>%s</strong></a>`, quote(linkTo(wiki, "", "User:"+thread.CreatedBy.Name)), quote(thread.CreatedBy.Name))
		} else {
			b.WriteString(`<strong>Anonymous</strong>`)
		}
		if thread.ForumName != "" {
			fmt.Fprintf(&b, ` in <a href="%s">%s</a>`, quote(buildURL(thread.ForumID, sortMode, 0)), quote(thread.ForumName))
		}
		if thread.CreationDate.EpochSecond > 0 {
			at := time.Unix(thread.CreationDate.EpochSecond, 0).UTC()
			fmt.Fprintf(&b, ` · <time datetime="%s">%s</time>`, at.Format(time.RFC3339), at.Format("2006-01-02 15:04 UTC"))
		}
		b.WriteString(`</div><div class="bw-comments__body">`)
		var cp commentPost
		cp.JSONModel = thread.JSONModel
		if len(thread.Embedded.Attachments) > 0 {
			cp.Attachments.ContentImages = thread.Embedded.Attachments[0].ContentImages
		}
		rendered := commentContent(cp.JSONModel, cp, strictProxy)
		if rendered == "" && thread.RawContent != "" {
			rendered = "<p>" + quote(thread.RawContent) + "</p>"
		}
		b.WriteString(rendered)
		if len(thread.Embedded.Attachments) > 0 {
			for _, poll := range thread.Embedded.Attachments[0].Polls {
				writeDiscussionPoll(&b, poll)
			}
		}
		b.WriteString(`</div>`)
		fmt.Fprintf(&b, `<p class="bw-wall-thread__replies"><a href="%s">View post (%d replies, %d upvotes)</a></p>`,
			quote(postURL), thread.PostCount, thread.UpvoteCount)
		b.WriteString(`</article>`)
	}
	if shown == 0 {
		b.WriteString(`<p>No discussions to show.</p>`)
	}
	hasNext := len(data.Links["next"]) > 0
	if pageNum > 0 || hasNext {
		b.WriteString(`<nav class="bw-wall-pages" aria-label="Discussion pages"><p>`)
		if pageNum > 0 {
			fmt.Fprintf(&b, `<a href="%s">Newer posts</a>`, quote(buildURL(catID, sortMode, pageNum-1)))
		}
		if pageNum > 0 && hasNext {
			b.WriteString(` · `)
		}
		if hasNext {
			fmt.Fprintf(&b, `<a href="%s">Older posts</a>`, quote(buildURL(catID, sortMode, pageNum+1)))
		}
		b.WriteString(`</p></nav>`)
	}
	b.WriteString(`</div>`)
	s.page(w, r, wiki, "", "Discussions", source, b.String(), "", s.Fandom.SiteInfo(r.Context(), wiki, ""))
}

// Empty avatar links can remain after the platform icons are removed. The
// adjacent author name already provides a link to the profile.
func cleanDiscussion(body *goquery.Selection, prefix string) {
	cleanReadView(body, prefix)
	body.Find(".post-attribution__avatar a:empty").Remove()
}

func writeDiscussionPoll(b *strings.Builder, poll discussionPoll) {
	if len(poll.Answers) == 0 {
		return
	}
	b.WriteString(`<div class="bw-poll">`)
	if poll.Question != "" {
		fmt.Fprintf(b, `<p class="bw-poll__question"><strong>%s</strong></p>`, quote(poll.Question))
	}
	b.WriteString(`<ul class="bw-poll__answers">`)
	for _, ans := range poll.Answers {
		pct := 0
		if poll.TotalVotes > 0 {
			pct = (ans.Votes*100 + poll.TotalVotes/2) / poll.TotalVotes
		}
		fmt.Fprintf(b, `<li class="bw-poll__answer"><div class="bw-poll__row"><span>%s</span><span>%d%% (%d)</span></div><div class="bw-poll__bar"><div class="bw-poll__fill" style="width:%d%%"></div></div></li>`,
			quote(ans.Text), pct, ans.Votes, pct)
	}
	fmt.Fprintf(b, `</ul><p class="bw-poll__total">%d votes</p></div>`, poll.TotalVotes)
}
