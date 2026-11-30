package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

type noticeEntry struct {
	WikiNames   []string `json:"wikinames"`
	Banner      string   `json:"banner"`
	Group       string   `json:"group"`
	Name        string   `json:"name"`
	Home        string   `json:"home"`
	Logo        *string  `json:"logo"`
	Description string   `json:"description"`
}

type wikiMetrics struct {
	OK          bool   `json:"ok"`
	APIURL      string `json:"api_url,omitempty"`
	Articles    int    `json:"articles,omitempty"`
	ActiveUsers int    `json:"active_users,omitempty"`
	LatestEdit  string `json:"latest_edit,omitempty"`
	Edits30d    int    `json:"edits_30d,omitempty"`
	Edits90d    int    `json:"edits_90d,omitempty"`
	Error       string `json:"error,omitempty"`
}

type auditRow struct {
	Name      string      `json:"name"`
	WikiNames []string    `json:"wikinames"`
	Banner    string      `json:"banner"`
	Home      string      `json:"home"`
	HomeHTTP  int         `json:"home_http"`
	Indie     wikiMetrics `json:"indie"`
	Fandom    wikiMetrics `json:"fandom"`
}

func main() {
	noticesPath := flag.String("notices", "internal/render/notices.json", "path to notices.json")
	filterWiki := flag.String("wiki", "", "comma-separated Fandom wiki subdomain(s) to audit (default: all)")
	format := flag.String("format", "markdown", "output format: markdown or json")
	concurrency := flag.Int("concurrency", 6, "maximum concurrent wiki probes")
	timeout := flag.Duration("timeout", 12*time.Second, "per-request HTTP timeout")
	flag.Parse()

	raw, err := os.ReadFile(*noticesPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", *noticesPath, err)
		os.Exit(1)
	}
	var entries []noticeEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		fmt.Fprintf(os.Stderr, "parse %s: %v\n", *noticesPath, err)
		os.Exit(1)
	}

	var wanted []string
	if *filterWiki != "" {
		for _, part := range strings.Split(*filterWiki, ",") {
			if p := strings.TrimSpace(strings.ToLower(part)); p != "" {
				wanted = append(wanted, p)
			}
		}
	}
	var selected []noticeEntry
	for _, entry := range entries {
		if len(wanted) == 0 {
			selected = append(selected, entry)
			continue
		}
		for _, w := range entry.WikiNames {
			if slices.Contains(wanted, strings.ToLower(w)) {
				selected = append(selected, entry)
				break
			}
		}
	}
	if len(selected) == 0 {
		fmt.Fprintln(os.Stderr, "no matching wiki entries found")
		os.Exit(1)
	}

	client := &http.Client{Timeout: *timeout}
	rows := make([]auditRow, len(selected))
	sem := make(chan struct{}, max(1, *concurrency))
	var wg sync.WaitGroup
	for i, entry := range selected {
		wg.Add(1)
		go func(idx int, e noticeEntry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rows[idx] = probeEntry(context.Background(), client, e)
		}(i, entry)
	}
	wg.Wait()

	if *format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rows)
		return
	}

	fmt.Printf("# Independent Wiki Notice Audit (%s)\n\n", time.Now().UTC().Format("2006-01-02"))
	fmt.Println("| Wiki | Subdomain | Banner | Home HTTP | Indie Articles / Active / 30d Edits / Latest | Fandom Articles / Active / 30d Edits / Latest |")
	fmt.Println("| --- | --- | --- | --- | --- | --- |")
	for _, r := range rows {
		primary := ""
		if len(r.WikiNames) > 0 {
			primary = r.WikiNames[0]
		}
		fmt.Printf("| %s | `%s` | `%s` | %d | %s | %s |\n",
			r.Name, primary, r.Banner, r.HomeHTTP, formatMetrics(r.Indie), formatMetrics(r.Fandom))
	}
}

func formatMetrics(m wikiMetrics) string {
	if !m.OK {
		return "unavailable"
	}
	latest := m.LatestEdit
	if len(latest) >= 10 {
		latest = latest[:10]
	}
	return fmt.Sprintf("%d / %d / %d / %s", m.Articles, m.ActiveUsers, m.Edits30d, latest)
}

func probeEntry(ctx context.Context, client *http.Client, entry noticeEntry) auditRow {
	row := auditRow{
		Name:      entry.Name,
		WikiNames: entry.WikiNames,
		Banner:    entry.Banner,
		Home:      entry.Home,
	}
	finalHome, status := checkURL(ctx, client, entry.Home)
	row.HomeHTTP = status
	if finalHome == "" {
		finalHome = entry.Home
	}
	row.Indie = probeMediaWiki(ctx, client, candidateAPIs(finalHome))
	if len(entry.WikiNames) > 0 {
		row.Fandom = probeMediaWiki(ctx, client, []string{
			"https://" + entry.WikiNames[0] + ".fandom.com/api.php",
		})
	}
	return row
}

func checkURL(ctx context.Context, client *http.Client, target string) (string, int) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", 0
	}
	req.Header.Set("User-Agent", "breezewiki-audit-notices/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0
	}
	defer resp.Body.Close()
	return resp.Request.URL.String(), resp.StatusCode
}

func candidateAPIs(home string) []string {
	u, err := url.Parse(home)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil
	}
	origin := u.Scheme + "://" + u.Host
	return []string{
		origin + "/api.php",
		origin + "/w/api.php",
		origin + "/wiki/api.php",
		origin + "/mw/api.php",
		origin + "/mediawiki/api.php",
	}
}

func probeMediaWiki(ctx context.Context, client *http.Client, candidates []string) wikiMetrics {
	const query = "action=query&meta=siteinfo&siprop=statistics&list=recentchanges&rcnamespace=0&rctype=edit|new&rcshow=!bot&rclimit=20&rcprop=timestamp&format=json"
	for _, api := range candidates {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, api+"?"+query, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "breezewiki-audit-notices/1.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		var payload struct {
			Query struct {
				Statistics struct {
					Articles    int `json:"articles"`
					ActiveUsers int `json:"activeusers"`
				} `json:"statistics"`
				RecentChanges []struct {
					Timestamp string `json:"timestamp"`
				} `json:"recentchanges"`
			} `json:"query"`
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&payload)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || decodeErr != nil {
			continue
		}
		if payload.Query.Statistics.Articles == 0 && len(payload.Query.RecentChanges) == 0 {
			continue
		}
		now := time.Now().UTC()
		m := wikiMetrics{
			OK:          true,
			APIURL:      api,
			Articles:    payload.Query.Statistics.Articles,
			ActiveUsers: payload.Query.Statistics.ActiveUsers,
		}
		if len(payload.Query.RecentChanges) > 0 {
			m.LatestEdit = payload.Query.RecentChanges[0].Timestamp
		}
		for _, rc := range payload.Query.RecentChanges {
			ts, err := time.Parse(time.RFC3339, rc.Timestamp)
			if err != nil {
				continue
			}
			age := now.Sub(ts)
			if age <= 30*24*time.Hour {
				m.Edits30d++
			}
			if age <= 90*24*time.Hour {
				m.Edits90d++
			}
		}
		return m
	}
	return wikiMetrics{OK: false, Error: "MediaWiki API unreachable or blocked"}
}
