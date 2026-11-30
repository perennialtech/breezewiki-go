package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/perennialtech/breezewiki-go/internal/fandom"
)

type wallPost struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	PostCount    int    `json:"postCount"`
	FirstPostID  string `json:"firstPostId"`
	JSONModel    string `json:"jsonModel"`
	RawContent   string `json:"rawContent"`
	IsDeleted    bool   `json:"isDeleted"`
	CreatedBy    struct {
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
		} `json:"attachments"`
		Posts []wallPost `json:"doc:posts"`
	} `json:"_embedded"`
	Links map[string][]struct {
		Href string `json:"href"`
	} `json:"_links"`
}

type wallThreadsResponse struct {
	Embedded struct {
		Threads []wallPost `json:"threads"`
	} `json:"_embedded"`
	Links map[string][]struct {
		Href string `json:"href"`
	} `json:"_links"`
}

func userNavHTML(wiki, lang, username, active string) string {
	username = strings.TrimSpace(strings.ReplaceAll(username, "_", " "))
	if username == "" {
		return ""
	}
	tabs := []struct {
		key   string
		label string
		href  string
	}{
		{"user", "User page", linkTo(wiki, lang, "User:"+username)},
		{"wall", "Message Wall", linkTo(wiki, lang, "Message_Wall:"+username)},
		{"contribs", "Contributions", linkTo(wiki, lang, "Special:Contributions/"+username)},
		{"blog", "Blog", linkTo(wiki, lang, "Special:PrefixIndex/User_blog:"+username+"/")},
	}
	var b strings.Builder
	b.WriteString(`<nav class="bw-user-nav" aria-label="User navigation">`)
	for i, tab := range tabs {
		if i > 0 {
			b.WriteString(` · `)
		}
		if tab.key == active {
			fmt.Fprintf(&b, `<a href="%s" aria-current="page"><strong>%s</strong></a>`, quote(tab.href), quote(tab.label))
		} else {
			fmt.Fprintf(&b, `<a href="%s">%s</a>`, quote(tab.href), quote(tab.label))
		}
	}
	b.WriteString(`</nav>`)
	return b.String()
}

func (s *Server) messageWall(w http.ResponseWriter, r *http.Request, wiki, lang, page, source string) {
	username := strings.ReplaceAll(strings.TrimPrefix(page, "Message_Wall:"), "_", " ")
	username = strings.TrimSpace(username)
	if username == "" {
		s.notFound(w, r)
		return
	}
	userData := s.readAPI(r, wiki, lang,
		param("action", "query"),
		param("list", "users"),
		param("ususers", username),
	)
	users := asList(fandom.Value(userData, "query", "users"))
	if len(users) == 0 {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	uidFloat, ok := fandom.Value(users[0], "userid").(float64)
	if !ok || uidFloat <= 0 {
		s.notFound(w, r)
		return
	}
	if canonical := fandom.String(users[0], "name"); canonical != "" {
		username = canonical
	}
	userID := strconv.FormatInt(int64(uidFloat), 10)
	wallLink := linkTo(wiki, lang, "Message_Wall:"+username)
	strictProxy := s.Config.True("strict_proxy")
	threadID := strings.TrimSpace(requestParam(r, "threadId"))

	var b strings.Builder
	b.WriteString(`<div class="mw-parser-output bw-message-wall">`)
	b.WriteString(userNavHTML(wiki, lang, username, "wall"))

	if threadID != "" {
		q := url.Values{}
		q.Set("controller", "MessageWall")
		q.Set("method", "getThread")
		q.Set("wallOwnerId", userID)
		q.Set("threadId", threadID)
		resource := "/wikia.php?" + q.Encode()
		if lang != "" {
			resource = "/" + lang + resource
		}
		res, err := s.Fandom.GetWithoutDenyCache(r.Context(), wiki, resource, "")
		if err != nil || res.Status != http.StatusOK {
			s.readUnavailable(w, r, wiki, lang, page, source)
			return
		}
		var thread wallPost
		if err := json.Unmarshal(res.Body, &thread); err != nil {
			s.readUnavailable(w, r, wiki, lang, page, source)
			return
		}
		fmt.Fprintf(&b, `<p><a href="%s">All messages on %s's wall</a></p>`, quote(wallLink), quote(username))
		b.WriteString(`<article class="bw-wall-thread">`)
		if thread.Title != "" {
			fmt.Fprintf(&b, `<h2>%s</h2>`, quote(thread.Title))
		}
		writeWallPost(&b, wiki, lang, thread, strictProxy)
		var replies []wallPost
		for _, p := range thread.Embedded.Posts {
			if p.ID != "" && p.ID == thread.FirstPostID {
				continue
			}
			replies = append(replies, p)
		}
		if len(replies) > 0 {
			b.WriteString(`<ol class="bw-comments__replies">`)
			for _, reply := range replies {
				b.WriteString(`<li>`)
				writeWallPost(&b, wiki, lang, reply, strictProxy)
				b.WriteString(`</li>`)
			}
			b.WriteString(`</ol>`)
		}
		b.WriteString(`</article></div>`)
		title := "Message Wall:" + username
		if thread.Title != "" {
			title = thread.Title + " · Message Wall:" + username
		}
		s.page(w, r, wiki, lang, title, source, b.String(), "", s.Fandom.SiteInfo(r.Context(), wiki, lang))
		return
	}

	pageNum := 0
	if raw := requestParam(r, "page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			pageNum = n
		}
	}
	q := url.Values{}
	q.Set("controller", "MessageWall")
	q.Set("method", "getThreads")
	q.Set("wallOwnerId", userID)
	q.Set("page", strconv.Itoa(pageNum))
	resource := "/wikia.php?" + q.Encode()
	if lang != "" {
		resource = "/" + lang + resource
	}
	res, err := s.Fandom.GetWithoutDenyCache(r.Context(), wiki, resource, "")
	if err != nil || res.Status != http.StatusOK {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	var data wallThreadsResponse
	if err := json.Unmarshal(res.Body, &data); err != nil {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	if len(data.Embedded.Threads) == 0 {
		b.WriteString(`<p>No messages on this wall.</p>`)
	} else {
		b.WriteString(`<ol class="bw-comments__threads bw-wall-threads">`)
		for _, thread := range data.Embedded.Threads {
			if thread.IsDeleted {
				continue
			}
			b.WriteString(`<li><article class="bw-wall-thread">`)
			threadURL := wallLink + "?threadId=" + url.QueryEscape(thread.ID)
			heading := thread.Title
			if heading == "" {
				heading = "Message"
			}
			fmt.Fprintf(&b, `<h3><a href="%s">%s</a></h3>`, quote(threadURL), quote(heading))
			writeWallPost(&b, wiki, lang, thread, strictProxy)
			replyCount := thread.PostCount
			if replyCount > 0 {
				label := fmt.Sprintf("%d replies", replyCount)
				if replyCount == 1 {
					label = "1 reply"
				}
				fmt.Fprintf(&b, `<p class="bw-wall-thread__replies"><a href="%s">View thread (%s)</a></p>`, quote(threadURL), quote(label))
			} else {
				fmt.Fprintf(&b, `<p class="bw-wall-thread__replies"><a href="%s">View thread</a></p>`, quote(threadURL))
			}
			b.WriteString(`</article></li>`)
		}
		b.WriteString(`</ol>`)
	}
	hasNext := len(data.Links["next"]) > 0
	if pageNum > 0 || hasNext {
		b.WriteString(`<nav class="bw-wall-pages" aria-label="Message Wall pages"><p>`)
		if pageNum > 0 {
			fmt.Fprintf(&b, `<a href="%s?page=%d">Newer messages</a>`, quote(wallLink), pageNum-1)
		}
		if pageNum > 0 && hasNext {
			b.WriteString(` · `)
		}
		if hasNext {
			fmt.Fprintf(&b, `<a href="%s?page=%d">Older messages</a>`, quote(wallLink), pageNum+1)
		}
		b.WriteString(`</p></nav>`)
	}
	b.WriteString(`</div>`)
	s.page(w, r, wiki, lang, "Message Wall:"+username, source, b.String(), "", s.Fandom.SiteInfo(r.Context(), wiki, lang))
}

func writeWallPost(b *strings.Builder, wiki, lang string, p wallPost, strictProxy bool) {
	b.WriteString(`<div class="bw-comments__post"><div class="bw-comments__meta">`)
	author := p.CreatedBy.Name
	if author == "" {
		b.WriteString(`<strong>Anonymous</strong>`)
	} else {
		fmt.Fprintf(b, `<a href="%s"><strong>%s</strong></a> (<a href="%s">wall</a>)`,
			quote(linkTo(wiki, lang, "User:"+author)), quote(author), quote(linkTo(wiki, lang, "Message_Wall:"+author)))
	}
	if p.CreationDate.EpochSecond > 0 {
		at := time.Unix(p.CreationDate.EpochSecond, 0).UTC()
		fmt.Fprintf(b, ` · <time datetime="%s">%s</time>`, at.Format(time.RFC3339), at.Format("2006-01-02 15:04 UTC"))
	}
	b.WriteString(`</div><div class="bw-comments__body">`)
	var cp commentPost
	cp.JSONModel = p.JSONModel
	if len(p.Embedded.Attachments) > 0 {
		cp.Attachments.ContentImages = p.Embedded.Attachments[0].ContentImages
	}
	rendered := commentContent(cp.JSONModel, cp, strictProxy)
	if rendered == "" && p.RawContent != "" {
		rendered = "<p>" + quote(p.RawContent) + "</p>"
	}
	b.WriteString(rendered)
	b.WriteString(`</div></div>`)
}
