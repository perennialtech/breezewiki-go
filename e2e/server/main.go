// Command server runs a real breezewiki-go HTTP server backed by a local
// MediaWiki/Fandom fixture upstream for cross-browser end-to-end tests.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/perennialtech/breezewiki-go/internal/config"
	"github.com/perennialtech/breezewiki-go/internal/fandom"
	"github.com/perennialtech/breezewiki-go/internal/server"
)

type rewriteTransport struct {
	base   http.RoundTripper
	target *url.URL
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	origHost := clone.URL.Host
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = t.target.Host
	clone.Header.Set("X-Original-Host", origHost)
	return t.base.RoundTrip(clone)
}

func makePNG(w, h int, c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func upstreamHandler() http.Handler {
	mapPNG := makePNG(800, 600, color.RGBA{R: 52, G: 112, B: 88, A: 255})
	samplePNG := makePNG(240, 160, color.RGBA{R: 64, G: 120, B: 200, A: 255})
	futureDate := time.Now().UTC().Add(48 * time.Hour).Format("January 2, 2006 15:04:05 UTC")

	showcaseHTML := fmt.Sprintf(`<div class="mw-parser-output">
<p>Welcome to the <strong>Interactive Showcase</strong> article<sup id="cite_ref-1" class="reference"><a href="#cite_note-1">[1]</a></sup>. Visit <a href="/wiki/Category:Items">Items</a> or the <a href="/wiki/Map:Teyvat_Region">region map</a>.</p>

<div class="tabber wds-tabber">
  <div class="wds-tabs__wrapper">
    <ul class="wds-tabs">
      <li class="wds-tabs__tab wds-is-current" data-hash="Overview"><a href="#Overview">Overview</a></li>
      <li class="wds-tabs__tab" data-hash="Stats"><a href="#Stats">Stats</a></li>
      <li class="wds-tabs__tab" data-hash="Lore"><a href="#Lore">Lore</a></li>
    </ul>
  </div>
  <div class="wds-tab__content wds-is-current"><p>Overview tab body text.</p></div>
  <div class="wds-tab__content"><p>Stats tab body text: Attack 900.</p></div>
  <div class="wds-tab__content"><p>Lore tab body text: Ancient records.</p></div>
</div>

<table class="wikitable sortable" id="items-table">
  <thead>
    <tr><th>Name</th><th>Power</th></tr>
  </thead>
  <tbody>
    <tr><td>Zephyr Blade</td><td>120</td></tr>
    <tr><td>Amber Shield</td><td>45</td></tr>
    <tr><td>Frost Staff</td><td>300</td></tr>
  </tbody>
</table>

<div class="mw-collapsible mw-collapsed" id="standard-collapsible">
  <div class="mw-collapsible-content"><p>Hidden collapsible details revealed.</p></div>
</div>

<p><span class="mw-customtoggle-spoiler">Toggle Spoiler</span></p>
<div class="mw-collapsible mw-collapsed" id="mw-customcollapsible-spoiler">
  <p>Custom spoiler secret text.</p>
</div>

<p>Share code: <span class="copy-text" data-copy="BREEZE-2026">BREEZE-2026</span></p>

<p>Next event in: <span class="countdown"><span class="countdowndate">%s</span></span></p>

<div class="wikia-gallery">
  <div class="wikia-gallery-item">
    <div class="thumb">
      <a class="image" href="https://static.wikia.nocookie.net/testwiki/images/a/sample.png">
        <img src="https://static.wikia.nocookie.net/testwiki/images/a/sample.png" data-image-key="Sample.png" alt="Sample artifact" width="240" height="160">
      </a>
    </div>
    <div class="lightbox-caption">Sample artifact caption</div>
  </div>
</div>

<div style="height: 2400px;" aria-hidden="true"></div>

<ol class="references">
  <li id="cite_note-1"><span class="mw-cite-backlink"><a href="#cite_ref-1">↑</a></span> <span class="reference-text">Primary citation text for Interactive Showcase.</span></li>
</ol>
</div>`, futureDate)

	mapSpecBytes := mustJSON(map[string]any{
		"mapImage":        "File:Region_Map.png",
		"description":     "Interactive region overview map.",
		"coordinateOrder": "xy",
		"origin":          "top-left",
		"mapBounds":       [][]float64{{0, 0}, {800, 600}},
		"markerProgress":  true,
		"categories": []map[string]any{
			{"id": "shrines", "name": "Shrines", "color": "#2b8a3e", "symbol": "S", "symbolColor": "#ffffff"},
			{"id": "chests", "name": "Chests", "color": "#d9480f", "symbol": "C", "symbolColor": "#ffffff"},
		},
		"markers": []map[string]any{
			{
				"id": "m-shrine-1", "categoryId": "shrines", "position": []float64{240, 180},
				"popup": map[string]any{
					"title":       "Windrise Shrine",
					"description": "Ancient shrine near the great tree.",
					"link":        map[string]any{"label": "Read article", "url": "Interactive_Showcase"},
				},
			},
			{
				"id": "m-chest-1", "categoryId": "chests", "position": []float64{520, 340},
				"popup": map[string]any{
					"title":       "Cliffside Chest",
					"description": "Luxurious chest overlooking the coast.",
				},
			},
		},
	})

	// Pre-serialized JSON responses to avoid per-request allocation overhead.
	commentsPage0 := mustJSON(map[string]any{
		"totalCount": 2,
		"links":      map[string]any{"next": "?page=1"},
		"threads": []map[string]any{
			{
				"id": "c-1",
				"firstPost": map[string]any{
					"id":           "p-1",
					"createdBy":    map[string]any{"name": "Alice"},
					"creationDate": map[string]any{"epochSecond": 1730000000},
					"jsonModel":    `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"First page comment from Alice."}]}]}`,
				},
			},
		},
	})
	commentsPage1 := mustJSON(map[string]any{
		"totalCount": 2,
		"links":      map[string]any{"previous": "?page=0"},
		"threads": []map[string]any{
			{
				"id": "c-2",
				"firstPost": map[string]any{
					"id":           "p-2",
					"createdBy":    map[string]any{"name": "Bob"},
					"creationDate": map[string]any{"epochSecond": 1730003600},
					"jsonModel":    `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Second page comment from Bob."}]}]}`,
				},
			},
		},
	})
	discussionsJSON := mustJSON(map[string]any{
		"_embedded": map[string]any{
			"forums": []map[string]any{
				{"id": "1", "name": "General"},
				{"id": "2", "name": "Guides"},
			},
			"threads": []map[string]any{
				{
					"id": "123", "title": "Community Patch Notes",
					"forumId": "1", "forumName": "General",
					"postCount": 5, "upvoteCount": 12,
					"rawContent":   "Vote for your favorite mode.",
					"createdBy":    map[string]any{"id": "u1", "name": "ModTeam"},
					"creationDate": map[string]any{"epochSecond": 1730000000},
					"_embedded": map[string]any{
						"attachments": []map[string]any{
							{
								"polls": []map[string]any{
									{
										"question":   "Best exploration region?",
										"totalVotes": 10,
										"answers": []map[string]any{
											{"text": "Forest", "votes": 7},
											{"text": "Coast", "votes": 3},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	})
	allMessagesJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"allmessages": []map[string]any{
				{"content": "*Explore\n**Interactive_Showcase|Interactive Showcase\n**Category:Items|Items Category\n**Map:Teyvat_Region|Region Map\n**Special:RecentChanges|Recent Changes"},
			},
		},
	})
	siteInfoEN := mustJSON(map[string]any{
		"query": map[string]any{
			"general": map[string]any{
				"sitename": "Test Wiki",
				"base":     "https://testwiki.fandom.com/wiki/Test_Wiki",
				"lang":     "en",
			},
			"rightsinfo": map[string]any{
				"text": "CC BY-SA 3.0",
				"url":  "https://creativecommons.org/licenses/by-sa/3.0/",
			},
		},
	})
	siteInfoJA := mustJSON(map[string]any{
		"query": map[string]any{
			"general": map[string]any{
				"sitename": "テストWiki",
				"base":     "https://testwiki.fandom.com/ja/wiki/Test_Wiki",
				"lang":     "ja",
			},
			"rightsinfo": map[string]any{
				"text": "CC BY-SA 3.0",
				"url":  "https://creativecommons.org/licenses/by-sa/3.0/",
			},
		},
	})
	parsePages := map[string][]byte{
		"Missing_Page": mustJSON(map[string]any{"error": map[string]any{"code": "missingtitle"}}),
		"Interactive_Showcase": mustJSON(map[string]any{
			"parse": map[string]any{
				"title":    "Interactive Showcase",
				"headhtml": `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
				"text":     showcaseHTML,
				"langlinks": []map[string]string{
					{"autonym": "日本語", "url": "https://testwiki.fandom.com/ja/wiki/Interactive_Showcase"},
				},
				"categories": []map[string]any{{"category": "Items"}},
			},
		}),
		"ja:Interactive_Showcase": mustJSON(map[string]any{
			"parse": map[string]any{
				"title":      "インタラクティブ紹介",
				"headhtml":   `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
				"text":       `<div class="mw-parser-output"><p>日本語のテストページです。<a href="/ja/wiki/Category:Items">カテゴリ</a></p></div>`,
				"categories": []map[string]any{{"category": "Items"}},
			},
		}),
		"Test_Wiki": mustJSON(map[string]any{
			"parse": map[string]any{
				"title":    "Test Wiki",
				"headhtml": `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
				"text":     `<div class="mw-parser-output"><p>Main hub for <a href="/wiki/Interactive_Showcase">Interactive Showcase</a>.</p></div>`,
			},
		}),
		"Category:Items": mustJSON(map[string]any{
			"parse": map[string]any{
				"title":    "Category:Items",
				"headhtml": `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
				"text":     `<div class="mw-parser-output"><p>Browse all wiki items below.</p></div>`,
			},
		}),
		"File:Sample.png": mustJSON(map[string]any{
			"parse": map[string]any{
				"title":    "File:Sample.png",
				"headhtml": `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
				"text":     `<div class="mw-parser-output"><p>Sample uploaded artifact image.</p></div>`,
			},
		}),
	}
	compareJSON := mustJSON(map[string]any{
		"compare": map[string]any{
			"fromtitle": "Interactive Showcase",
			"totitle":   "Interactive Showcase",
			"fromrevid": 100,
			"torevid":   200,
			"body":      `<tr><td class="diff-deletedline">Old sword power: 100</td><td class="diff-addedline">New sword power: 120</td></tr>`,
		},
	})
	mapImageInfoJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"pages": []map[string]any{
				{
					"title": "File:Region_Map.png",
					"imageinfo": []map[string]any{
						{
							"url":       "https://static.wikia.nocookie.net/testwiki/images/m/region_map.png",
							"width":     800,
							"height":    600,
							"mediatype": "BITMAP",
							"mime":      "image/png",
						},
					},
				},
			},
		},
	})
	sampleImageInfoJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"pages": []map[string]any{
				{
					"title": "File:Sample.png",
					"imageinfo": []map[string]any{
						{
							"url":       "https://static.wikia.nocookie.net/testwiki/images/a/sample.png",
							"width":     240,
							"height":    160,
							"mediatype": "BITMAP",
							"mime":      "image/png",
							"user":      "Editor",
						},
					},
					"fileusage": []map[string]any{{"title": "Interactive Showcase"}},
				},
			},
		},
	})
	categoryMembersJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"categorymembers": []map[string]any{
				{"title": "Interactive Showcase", "type": "page"},
				{"title": "Zephyr Blade", "type": "page"},
			},
		},
	})
	allPagesJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"allpages": []map[string]any{
				{"title": "Interactive Showcase"},
				{"title": "Test Wiki"},
				{"title": "Zephyr Blade"},
			},
		},
	})
	searchJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"searchinfo": map[string]any{"totalhits": 2},
			"search": []map[string]any{
				{"title": "Interactive Showcase", "snippet": "Contains tabs, sortable tables, and collapsibles.", "timestamp": "2026-11-18T08:00:00Z", "wordcount": 120, "size": 2400},
				{"title": "Zephyr Blade", "snippet": "A swift elemental sword.", "timestamp": "2026-11-17T08:00:00Z", "wordcount": 45, "size": 900},
			},
		},
	})
	recentChangesJSON := mustJSON(map[string]any{
		"query": map[string]any{
			"recentchanges": []map[string]any{
				{
					"title":     "Interactive Showcase",
					"revid":     200,
					"old_revid": 100,
					"timestamp": "2026-11-18T08:00:00Z",
					"user":      "Editor",
					"comment":   "Updated item stats",
				},
			},
		},
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origHost := r.Header.Get("X-Original-Host")
		if strings.EqualFold(origHost, "static.wikia.nocookie.net") {
			w.Header().Set("Content-Type", "image/png")
			if strings.Contains(r.URL.Path, "region_map") {
				_, _ = w.Write(mapPNG)
			} else {
				_, _ = w.Write(samplePNG)
			}
			return
		}

		p := r.URL.Path
		q := r.URL.Query()

		switch {
		case strings.HasSuffix(p, "/wikia.php"):
			switch q.Get("controller") {
			case "ArticleCommentsController":
				w.Header().Set("Content-Type", "application/json")
				if q.Get("page") == "1" {
					_, _ = w.Write(commentsPage1)
				} else {
					_, _ = w.Write(commentsPage0)
				}
				return
			case "ThemeApi":
				w.Header().Set("Content-Type", "text/css; charset=utf-8")
				_, _ = io.WriteString(w, ":root { --theme-page-background-color: #ffffff; }")
				return
			case "DiscussionThread":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(discussionsJSON)
				return
			}
			w.WriteHeader(http.StatusNotFound)
			return

		case strings.HasSuffix(p, "/load.php"):
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			_, _ = io.WriteString(w, "/* fixture wiki styles */")
			return

		case strings.HasPrefix(p, "/f/"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<main class="home-page-desktop__main"><article class="standard-post"><section><h2>Discussion Thread 123</h2><p>Thread body text.</p></section></article></main>`)
			return

		case p == "/f":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, `<main class="home-page-desktop__main"><article class="standard-post"><section><a href="/f/p/123">Community Patch Notes</a><p>Share your thoughts on the update.</p></section></article></main>`)
			return

		case strings.HasSuffix(p, "/api.php"):
			w.Header().Set("Content-Type", "application/json")
			isJa := strings.HasPrefix(p, "/ja/")
			switch {
			case q.Get("action") == "opensearch":
				term := q.Get("search")
				_ = json.NewEncoder(w).Encode([]any{
					term,
					[]string{"Interactive Showcase", "Items Guide"},
					[]string{"", ""},
					[]string{
						"https://testwiki.fandom.com/wiki/Interactive_Showcase",
						"https://testwiki.fandom.com/wiki/Items_Guide",
					},
				})
				return
			case q.Get("meta") == "allmessages":
				_, _ = w.Write(allMessagesJSON)
				return
			case q.Get("meta") == "siteinfo":
				if isJa {
					_, _ = w.Write(siteInfoJA)
				} else {
					_, _ = w.Write(siteInfoEN)
				}
				return
			case q.Get("action") == "parse":
				page := q.Get("page")
				key := page
				if isJa {
					key = "ja:" + page
				}
				if body, ok := parsePages[key]; ok {
					_, _ = w.Write(body)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"parse": map[string]any{
						"title":    strings.ReplaceAll(page, "_", " "),
						"headhtml": `<body class="skin-fandomdesktop theme-fandomdesktop-light">`,
						"text":     `<div class="mw-parser-output"><p>Generic page content for ` + page + `.</p></div>`,
					},
				})
				return
			case q.Get("action") == "compare":
				_, _ = w.Write(compareJSON)
				return
			case q.Get("prop") == "revisions" && strings.HasPrefix(q.Get("titles"), "Map:"):
				_ = json.NewEncoder(w).Encode(map[string]any{
					"query": map[string]any{
						"pages": []map[string]any{
							{
								"title": q.Get("titles"),
								"revisions": []map[string]any{
									{"slots": map[string]any{"main": map[string]any{"content": string(mapSpecBytes)}}},
								},
							},
						},
					},
				})
				return
			case q.Get("prop") == "imageinfo" || q.Get("prop") == "imageinfo|fileusage":
				if strings.Contains(q.Get("titles"), "Region_Map.png") {
					_, _ = w.Write(mapImageInfoJSON)
				} else {
					_, _ = w.Write(sampleImageInfoJSON)
				}
				return
			case q.Get("list") == "categorymembers":
				_, _ = w.Write(categoryMembersJSON)
				return
			case q.Get("list") == "allpages":
				_, _ = w.Write(allPagesJSON)
				return
			case q.Get("list") == "search":
				_, _ = w.Write(searchJSON)
				return
			case q.Get("list") == "recentchanges":
				_, _ = w.Write(recentChangesJSON)
				return
			}
		}

		if r.Method == http.MethodHead || strings.HasPrefix(p, "/wiki/") {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
}

func main() {
	var addr, root string
	flag.StringVar(&addr, "addr", "127.0.0.1:18416", "listen address")
	flag.StringVar(&root, "root", "", "optional repository root containing static/")
	flag.Parse()

	upstream := httptest.NewServer(upstreamHandler())
	defer upstream.Close()
	upstreamURL, err := url.Parse(upstream.URL)
	if err != nil {
		log.Fatal(err)
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	origin := "http://" + ln.Addr().String()

	cfg := config.New(map[string]string{
		"canonical_origin":           origin,
		"feature_jsonp::enabled":     "false",
		"strict_proxy":               "true",
		"feature_search_suggestions": "true",
		"log_outgoing":               "false",
	})
	fc := fandom.New(cfg)
	fc.Origin = func(string) string { return upstream.URL }
	fc.HTTP = &http.Client{
		Timeout: 10 * time.Second,
		Transport: &rewriteTransport{
			base:   http.DefaultTransport,
			target: upstreamURL,
		},
	}

	srvHandler := server.New(cfg, fc)
	if root != "" {
		staticDir := filepath.Join(root, "static")
		if info, err := os.Stat(staticDir); err == nil && info.IsDir() {
			srvHandler.StaticDir = staticDir
		}
	}

	httpSrv := &http.Server{
		Handler:           srvHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	fmt.Printf("READY %s\n", origin)
	if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
