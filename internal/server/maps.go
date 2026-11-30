package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/perennialtech/breezewiki-go/internal/fandom"
)

type interactiveMapSpec struct {
	MapImage        string                 `json:"mapImage"`
	Description     string                 `json:"description"`
	CoordinateOrder string                 `json:"coordinateOrder"`
	Origin          string                 `json:"origin"`
	MapBounds       [][]float64            `json:"mapBounds"`
	MarkerProgress  bool                   `json:"markerProgress"`
	PageCategories  []string               `json:"pageCategories"`
	Categories      []interactiveMapCat    `json:"categories"`
	Markers         []interactiveMapMarker `json:"markers"`
}

type interactiveMapCat struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Symbol      string `json:"symbol"`
	SymbolColor string `json:"symbolColor"`
	Icon        string `json:"icon"`
}

type interactiveMapMarker struct {
	ID         string    `json:"id"`
	CategoryID string    `json:"categoryId"`
	Position   []float64 `json:"position"`
	Popup      struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Image       string `json:"image"`
		Link        struct {
			Label string `json:"label"`
			URL   string `json:"url"`
		} `json:"link"`
	} `json:"popup"`
}

type mapRenderPayload struct {
	MapKey         string              `json:"mapKey"`
	Title          string              `json:"title"`
	MarkerProgress bool                `json:"markerProgress"`
	ImageURL    string              `json:"imageUrl"`
	Width       float64             `json:"width"`
	Height      float64             `json:"height"`
	Categories  []mapRenderCategory `json:"categories"`
	Markers     []mapRenderMarker   `json:"markers"`
}

type mapRenderCategory struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Symbol      string `json:"symbol"`
	SymbolColor string `json:"symbolColor"`
	IconURL     string `json:"iconUrl,omitempty"`
}

type mapRenderMarker struct {
	ID          string  `json:"id"`
	CategoryID  string  `json:"categoryId"`
	NX          float64 `json:"nx"`
	NY          float64 `json:"ny"`
	Title       string  `json:"title"`
	Description string  `json:"description,omitempty"`
	ImageURL    string  `json:"imageUrl,omitempty"`
	LinkLabel   string  `json:"linkLabel,omitempty"`
	LinkHref    string  `json:"linkHref,omitempty"`
}

func normalizeFileTitle(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(name), "file:") {
		name = "File:" + name
	}
	return name
}

func (s *Server) resolveMapFiles(r *http.Request, wiki, lang string, names []string, thumbWidth int) (map[string]string, map[string][2]float64) {
	urls := map[string]string{}
	dims := map[string][2]float64{}
	seen := map[string]bool{}
	var unique []string
	for _, n := range names {
		norm := normalizeFileTitle(n)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		unique = append(unique, norm)
	}
	strictProxy := s.Config.True("strict_proxy")
	for i := 0; i < len(unique); i += 50 {
		end := i + 50
		if end > len(unique) {
			end = len(unique)
		}
		params := []fandom.Param{
			param("action", "query"),
			param("titles", strings.Join(unique[i:end], "|")),
			param("prop", "imageinfo"),
			param("iiprop", "url|size"),
		}
		if thumbWidth > 0 {
			params = append(params, param("iiurlwidth", fmt.Sprintf("%d", thumbWidth)))
		}
		data := s.readAPI(r, wiki, lang, params...)
		if data == nil {
			continue
		}
		alias := map[string]string{}
		for _, norm := range asList(fandom.Value(data, "query", "normalized")) {
			from := fandom.String(norm, "from")
			to := fandom.String(norm, "to")
			if from != "" && to != "" {
				alias[to] = from
			}
		}
		for _, p := range asList(fandom.Value(data, "query", "pages")) {
			title := fandom.String(p, "title")
			infos := asList(fandom.Value(p, "imageinfo"))
			if title == "" || len(infos) == 0 {
				continue
			}
			imgURL := fandom.String(infos[0], "thumburl")
			if imgURL == "" || thumbWidth == 0 {
				imgURL = fandom.String(infos[0], "url")
			}
			if imgURL == "" {
				continue
			}
			if strictProxy && fandom.AllowedProxyURL(imgURL) {
				imgURL = "/proxy?dest=" + url.QueryEscape(imgURL)
			}
			w, _ := fandom.Value(infos[0], "width").(float64)
			h, _ := fandom.Value(infos[0], "height").(float64)
			keys := []string{title, strings.TrimPrefix(title, "File:")}
			if orig, ok := alias[title]; ok {
				keys = append(keys, orig, strings.TrimPrefix(orig, "File:"))
			}
			for _, k := range keys {
				urls[k] = imgURL
				if w > 0 && h > 0 {
					dims[k] = [2]float64{w, h}
				}
			}
		}
	}
	return urls, dims
}

func (s *Server) interactiveMap(w http.ResponseWriter, r *http.Request, wiki, lang, page, source string) {
	data := s.readAPI(r, wiki, lang,
		param("action", "query"),
		param("titles", page),
		param("prop", "revisions"),
		param("rvprop", "content"),
		param("rvslots", "main"),
	)
	revs := revisions(data)
	if len(revs) == 0 {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	rawJSON := fandom.String(revs[0], "slots", "main", "content")
	var spec interactiveMapSpec
	if err := json.Unmarshal([]byte(rawJSON), &spec); err != nil || spec.MapImage == "" {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}

	mapURLs, mapDims := s.resolveMapFiles(r, wiki, lang, []string{spec.MapImage}, 0)
	mapNorm := normalizeFileTitle(spec.MapImage)
	imageURL := mapURLs[mapNorm]
	if imageURL == "" {
		imageURL = mapURLs[spec.MapImage]
	}
	if imageURL == "" {
		s.readUnavailable(w, r, wiki, lang, page, source)
		return
	}
	dims := mapDims[mapNorm]
	if dims[0] == 0 {
		dims = mapDims[spec.MapImage]
	}

	var assetFiles []string
	for _, c := range spec.Categories {
		if c.Icon != "" {
			assetFiles = append(assetFiles, c.Icon)
		}
	}
	for _, m := range spec.Markers {
		if m.Popup.Image != "" {
			assetFiles = append(assetFiles, m.Popup.Image)
		}
	}
	assetURLs, _ := s.resolveMapFiles(r, wiki, lang, assetFiles, 320)

	minX, minY := 0.0, 0.0
	maxX, maxY := dims[0], dims[1]
	if len(spec.MapBounds) == 2 && len(spec.MapBounds[0]) == 2 && len(spec.MapBounds[1]) == 2 {
		if spec.CoordinateOrder == "yx" {
			minY, minX = spec.MapBounds[0][0], spec.MapBounds[0][1]
			maxY, maxX = spec.MapBounds[1][0], spec.MapBounds[1][1]
		} else {
			minX, minY = spec.MapBounds[0][0], spec.MapBounds[0][1]
			maxX, maxY = spec.MapBounds[1][0], spec.MapBounds[1][1]
		}
	}
	spanX := maxX - minX
	spanY := maxY - minY
	if spanX == 0 {
		spanX = 1
	}
	if spanY == 0 {
		spanY = 1
	}

	title := strings.ReplaceAll(strings.TrimPrefix(page, "Map:"), "_", " ")
	payload := mapRenderPayload{
		MapKey:         wiki + ":" + page,
		Title:          title,
		MarkerProgress: spec.MarkerProgress,
		ImageURL:       imageURL,
		Width:          dims[0],
		Height:         dims[1],
	}
	for _, c := range spec.Categories {
		color := c.Color
		if color == "" {
			color = "#2a7ae2"
		}
		iconURL := assetURLs[normalizeFileTitle(c.Icon)]
		if iconURL == "" {
			iconURL = assetURLs[c.Icon]
		}
		payload.Categories = append(payload.Categories, mapRenderCategory{
			ID:          c.ID,
			Name:        c.Name,
			Color:       color,
			Symbol:      c.Symbol,
			SymbolColor: c.SymbolColor,
			IconURL:     iconURL,
		})
	}
	for _, m := range spec.Markers {
		if len(m.Position) < 2 {
			continue
		}
		x, y := m.Position[0], m.Position[1]
		if spec.CoordinateOrder == "yx" {
			x, y = m.Position[1], m.Position[0]
		}
		nx := (x - minX) / spanX
		ny := 1.0 - (y-minY)/spanY
		if strings.EqualFold(spec.Origin, "top-left") {
			ny = (y - minY) / spanY
		}
		href := ""
		rawLink := strings.TrimSpace(m.Popup.Link.URL)
		if rawLink != "" {
			if strings.HasPrefix(rawLink, "http://") || strings.HasPrefix(rawLink, "https://") {
				href = rawLink
			} else if strings.HasPrefix(rawLink, "/wiki/") {
				href = wikiPrefix(wiki, lang) + rawLink
			} else {
				href = linkTo(wiki, lang, rawLink)
			}
		}
		imgURL := assetURLs[normalizeFileTitle(m.Popup.Image)]
		if imgURL == "" {
			imgURL = assetURLs[m.Popup.Image]
		}
		payload.Markers = append(payload.Markers, mapRenderMarker{
			ID:          m.ID,
			CategoryID:  m.CategoryID,
			NX:          nx,
			NY:          ny,
			Title:       m.Popup.Title,
			Description: m.Popup.Description,
			ImageURL:    imgURL,
			LinkLabel:   m.Popup.Link.Label,
			LinkHref:    href,
		})
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		s.internalError(w, err)
		return
	}
	safeJSON := strings.ReplaceAll(string(encoded), "</", `<\/`)

	var b strings.Builder
	b.WriteString(`<div class="mw-parser-output">`)
	fmt.Fprintf(&b, `<p><a href="%s">All interactive maps</a> · <a href="%s?action=raw">Map data</a></p>`,
		quote(linkTo(wiki, lang, "Special:AllMaps")), quote(linkTo(wiki, lang, page)))
	if spec.Description != "" {
		fmt.Fprintf(&b, `<p>%s</p>`, quote(spec.Description))
	}
	b.WriteString(`<div class="bw-map" data-bw-map="1">`)
	b.WriteString(`<div class="bw-map__toolbar" role="toolbar" aria-label="Map controls">`)
	b.WriteString(`<button type="button" data-map-zoom="in">Zoom in</button>`)
	b.WriteString(`<button type="button" data-map-zoom="out">Zoom out</button>`)
	b.WriteString(`<button type="button" data-map-zoom="reset">Reset view</button>`)
	b.WriteString(`<span class="bw-map__status" role="status" aria-live="polite"></span>`)
	b.WriteString(`</div>`)
	b.WriteString(`<div class="bw-map__layout">`)
	b.WriteString(`<aside class="bw-map__sidebar" aria-label="Map filters">`)
	b.WriteString(`<label class="bw-map__search">Filter markers <input type="search" placeholder="Search markers…" data-map-search></label>`)
	b.WriteString(`<div class="bw-map__bulk"><button type="button" data-map-all="1">Show all</button> <button type="button" data-map-all="0">Hide all</button></div>`)
	b.WriteString(`<ul class="bw-map__categories"></ul>`)
	b.WriteString(`</aside>`)
	b.WriteString(`<div class="bw-map__viewport" tabindex="0" aria-label="Interactive map canvas">`)
	b.WriteString(`<div class="bw-map__stage">`)
	fmt.Fprintf(&b, `<img class="bw-map__image" src="%s" alt="%s" draggable="false">`, quote(imageURL), quote(title))
	b.WriteString(`<div class="bw-map__markers"></div>`)
	b.WriteString(`</div>`)
	b.WriteString(`<div class="bw-map__popup" hidden role="dialog" aria-label="Marker details"></div>`)
	b.WriteString(`</div></div>`)
	b.WriteString(`<script type="application/json" class="bw-map-data">` + safeJSON + `</script>`)
	b.WriteString(`<noscript><p>Enable JavaScript to pan, zoom, and filter map markers.</p><ul>`)
	for _, m := range payload.Markers {
		if m.Title == "" {
			continue
		}
		if m.LinkHref != "" {
			fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, quote(m.LinkHref), quote(m.Title))
		} else {
			fmt.Fprintf(&b, `<li>%s</li>`, quote(m.Title))
		}
	}
	b.WriteString(`</ul></noscript></div>`)
	if len(spec.PageCategories) > 0 {
		b.WriteString(`<nav aria-label="Categories"><p>Categories: `)
		for i, cat := range spec.PageCategories {
			if i > 0 {
				b.WriteString(" · ")
			}
			fmt.Fprintf(&b, `<a href="%s">%s</a>`, quote(linkTo(wiki, lang, "Category:"+cat)), quote(cat))
		}
		b.WriteString(`</p></nav>`)
	}
	b.WriteString(`</div>`)
	s.page(w, r, wiki, lang, title, source, b.String(), "", s.Fandom.SiteInfo(r.Context(), wiki, lang))
}
