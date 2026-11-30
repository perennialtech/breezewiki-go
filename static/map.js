function initMap(root) {
    if (root.dataset.bwMapInit) return
    root.dataset.bwMapInit = "1"
    const dataEl = root.querySelector("script.bw-map-data")
    if (!dataEl) return
    let data
    try {
        data = JSON.parse(dataEl.textContent)
    } catch {
        return
    }
    const viewport = root.querySelector(".bw-map__viewport")
    const stage = root.querySelector(".bw-map__stage")
    const img = root.querySelector(".bw-map__image")
    const markerLayer = root.querySelector(".bw-map__markers")
    const catList = root.querySelector(".bw-map__categories")
    const popup = root.querySelector(".bw-map__popup")
    const searchInput = root.querySelector("[data-map-search]")
    const status = root.querySelector(".bw-map__status")
    const sidebar = root.querySelector(".bw-map__sidebar")
    if (!viewport || !stage || !img || !markerLayer || !catList || !popup) return

    const storageKey = data.mapKey ? `bw-map-found:${data.mapKey}` : ""
    const foundSet = new Set()
    if (data.markerProgress && storageKey) {
        try {
            const saved = JSON.parse(localStorage.getItem(storageKey) || "[]")
            if (Array.isArray(saved)) {
                for (const id of saved) foundSet.add(String(id))
            }
        } catch {}
    }
    function saveFound() {
        if (!storageKey) return
        try {
            localStorage.setItem(storageKey, JSON.stringify([...foundSet]))
        } catch {}
    }

    let hideFound = false
    let foundSummary = null
    if (data.markerProgress && sidebar) {
        const wrap = document.createElement("label")
        wrap.className = "bw-map__found-toggle"
        const cb = document.createElement("input")
        cb.type = "checkbox"
        foundSummary = document.createElement("span")
        foundSummary.textContent = `Hide found (${foundSet.size})`
        cb.addEventListener("change", () => {
            hideFound = cb.checked
            applyFilters()
        })
        wrap.append(cb, foundSummary)
        catList.before(wrap)
    }

    const categories = new Map()
    const enabledCats = new Set()
    const catCounts = new Map()
    for (const c of data.categories || []) {
        categories.set(c.id, c)
        enabledCats.add(c.id)
        catCounts.set(c.id, 0)
    }
    for (const m of data.markers || []) {
        catCounts.set(m.categoryId, (catCounts.get(m.categoryId) || 0) + 1)
    }

    const checkboxes = []
    for (const c of data.categories || []) {
        const li = document.createElement("li")
        const label = document.createElement("label")
        const cb = document.createElement("input")
        cb.type = "checkbox"
        cb.checked = true
        cb.dataset.catId = c.id
        const swatch = document.createElement("span")
        swatch.className = "bw-map__swatch"
        swatch.style.backgroundColor = c.color || "#2a7ae2"
        const text = document.createElement("span")
        text.textContent = `${c.name || c.id} (${catCounts.get(c.id) || 0})`
        label.append(cb, swatch, text)
        li.append(label)
        catList.append(li)
        checkboxes.push(cb)
        cb.addEventListener("change", () => {
            if (cb.checked) enabledCats.add(c.id)
            else enabledCats.delete(c.id)
            applyFilters()
        })
    }

    let scale = 1
    let tx = 0
    let ty = 0
    let minScale = 0.25
    let maxScale = 6

    function applyTransform() {
        stage.style.transform = `translate(${tx}px, ${ty}px) scale(${scale})`
    }

    function imageSize() {
        return {
            iw: img.naturalWidth || data.width || 1000,
            ih: img.naturalHeight || data.height || 1000,
        }
    }

    function resetView() {
        const vw = viewport.clientWidth || 800
        const vh = viewport.clientHeight || 560
        const {iw, ih} = imageSize()
        stage.style.width = `${iw}px`
        stage.style.height = `${ih}px`
        const fit = Math.min(vw / iw, vh / ih)
        scale = Math.max(0.1, Math.min(2, fit))
        minScale = Math.min(0.25, scale * 0.5)
        tx = (vw - iw * scale) / 2
        ty = (vh - ih * scale) / 2
        applyTransform()
    }

    function focusMarker(m) {
        const vw = viewport.clientWidth || 800
        const vh = viewport.clientHeight || 560
        const {iw, ih} = imageSize()
        scale = Math.max(scale, Math.min(2, Math.max(vw / iw, vh / ih) * 1.4))
        tx = vw / 2 - m.nx * iw * scale
        ty = vh / 2 - m.ny * ih * scale
        applyTransform()
    }

    function zoomAt(factor, cx, cy) {
        const next = Math.max(minScale, Math.min(maxScale, scale * factor))
        const ratio = next / scale
        tx = cx - (cx - tx) * ratio
        ty = cy - (cy - ty) * ratio
        scale = next
        applyTransform()
    }

    const markerNodes = []
    for (const m of data.markers || []) {
        const cat = categories.get(m.categoryId)
        const btn = document.createElement("button")
        btn.type = "button"
        btn.className = "bw-map__marker"
        if (foundSet.has(String(m.id))) btn.classList.add("bw-map__marker--found")
        btn.style.left = `${m.nx * 100}%`
        btn.style.top = `${m.ny * 100}%`
        btn.style.setProperty("--marker-color", cat?.color || "#2a7ae2")
        btn.setAttribute("aria-label", m.title || cat?.name || "Map marker")
        btn.title = m.title || cat?.name || ""
        if (cat?.iconUrl) {
            const icon = document.createElement("img")
            icon.src = cat.iconUrl
            icon.alt = ""
            btn.append(icon)
        } else if (cat?.symbol) {
            btn.textContent = cat.symbol
        }
        btn.addEventListener("click", event => {
            event.stopPropagation()
            showPopup(m, cat, btn)
        })
        markerLayer.append(btn)
        markerNodes.push({marker: m, cat, node: btn})
    }

    function setMarkerQuery(id) {
        try {
            const u = new URL(location.href)
            if (id) u.searchParams.set("marker", id)
            else u.searchParams.delete("marker")
            history.replaceState(null, "", u)
        } catch {}
    }

    function showPopup(m, cat, btn) {
        popup.replaceChildren()
        const head = document.createElement("div")
        head.className = "bw-map__popup-head"
        const h3 = document.createElement("h3")
        h3.textContent = m.title || cat?.name || "Marker"
        const close = document.createElement("button")
        close.type = "button"
        close.textContent = "Close"
        close.addEventListener("click", () => {
            popup.hidden = true
            setMarkerQuery("")
        })
        head.append(h3, close)
        popup.append(head)
        if (cat?.name) {
            const meta = document.createElement("p")
            meta.className = "bw-map__popup-cat"
            meta.textContent = cat.name
            popup.append(meta)
        }
        if (m.imageUrl) {
            const pic = document.createElement("img")
            pic.className = "bw-map__popup-img"
            pic.src = m.imageUrl
            pic.alt = m.title || ""
            popup.append(pic)
        }
        if (m.description) {
            const desc = document.createElement("p")
            desc.textContent = m.description
            popup.append(desc)
        }
        if (data.markerProgress && m.id) {
            const foundLabel = document.createElement("label")
            foundLabel.className = "bw-map__popup-found"
            const cb = document.createElement("input")
            cb.type = "checkbox"
            cb.checked = foundSet.has(String(m.id))
            cb.addEventListener("change", () => {
                if (cb.checked) foundSet.add(String(m.id))
                else foundSet.delete(String(m.id))
                btn?.classList.toggle("bw-map__marker--found", cb.checked)
                saveFound()
                if (foundSummary) foundSummary.textContent = `Hide found (${foundSet.size})`
                applyFilters()
            })
            foundLabel.append(cb, " Mark as found")
            popup.append(foundLabel)
        }
        if (m.linkHref) {
            const p = document.createElement("p")
            const a = document.createElement("a")
            a.href = m.linkHref
            a.textContent = m.linkLabel || m.title || "Open page"
            p.append(a)
            popup.append(p)
        }
        popup.hidden = false
        if (m.id) setMarkerQuery(String(m.id))
    }

    function applyFilters() {
        const term = (searchInput?.value || "").trim().toLowerCase()
        let visible = 0
        for (const {marker, node} of markerNodes) {
            const catOK = !categories.size || enabledCats.has(marker.categoryId)
            const textOK = !term || (marker.title || "").toLowerCase().includes(term) || (marker.description || "").toLowerCase().includes(term)
            const foundOK = !hideFound || !foundSet.has(String(marker.id))
            const show = catOK && textOK && foundOK
            node.hidden = !show
            if (show) visible++
        }
        if (status) {
            const foundNote = data.markerProgress ? ` · ${foundSet.size} found` : ""
            status.textContent = `${visible} of ${markerNodes.length} markers shown${foundNote}`
        }
    }

    root.querySelector("[data-map-zoom='in']")?.addEventListener("click", () => {
        zoomAt(1.35, viewport.clientWidth / 2, viewport.clientHeight / 2)
    })
    root.querySelector("[data-map-zoom='out']")?.addEventListener("click", () => {
        zoomAt(1 / 1.35, viewport.clientWidth / 2, viewport.clientHeight / 2)
    })
    root.querySelector("[data-map-zoom='reset']")?.addEventListener("click", resetView)
    root.querySelector("[data-map-all='1']")?.addEventListener("click", () => {
        for (const cb of checkboxes) {
            cb.checked = true
            enabledCats.add(cb.dataset.catId)
        }
        applyFilters()
    })
    root.querySelector("[data-map-all='0']")?.addEventListener("click", () => {
        for (const cb of checkboxes) {
            cb.checked = false
            enabledCats.delete(cb.dataset.catId)
        }
        applyFilters()
    })
    searchInput?.addEventListener("input", applyFilters)

    let dragging = false
    let lastX = 0
    let lastY = 0
    viewport.addEventListener("pointerdown", event => {
        if (event.target.closest(".bw-map__marker, .bw-map__popup")) return
        dragging = true
        lastX = event.clientX
        lastY = event.clientY
        viewport.setPointerCapture(event.pointerId)
    })
    viewport.addEventListener("pointermove", event => {
        if (!dragging) return
        tx += event.clientX - lastX
        ty += event.clientY - lastY
        lastX = event.clientX
        lastY = event.clientY
        applyTransform()
    })
    viewport.addEventListener("pointerup", () => { dragging = false })
    viewport.addEventListener("pointercancel", () => { dragging = false })
    viewport.addEventListener("wheel", event => {
        event.preventDefault()
        const rect = viewport.getBoundingClientRect()
        zoomAt(event.deltaY < 0 ? 1.18 : 1 / 1.18, event.clientX - rect.left, event.clientY - rect.top)
    }, {passive: false})
    viewport.addEventListener("click", event => {
        if (!event.target.closest(".bw-map__marker, .bw-map__popup")) {
            popup.hidden = true
            setMarkerQuery("")
        }
    })
    root.addEventListener("keydown", event => {
        if (event.key === "Escape") {
            popup.hidden = true
            setMarkerQuery("")
        }
    })

    function onReady() {
        resetView()
        const deepID = new URLSearchParams(location.search).get("marker")
        if (deepID) {
            const match = markerNodes.find(entry => String(entry.marker.id) === deepID)
            if (match) {
                focusMarker(match.marker)
                showPopup(match.marker, match.cat, match.node)
            }
        }
    }

    if (img.complete && img.naturalWidth > 0) onReady()
    else img.addEventListener("load", onReady, {once: true})
    applyFilters()
}

function initAllMaps() {
    for (const el of document.querySelectorAll(".bw-map")) initMap(el)
}

initAllMaps()
document.addEventListener("breezewiki:content-loaded", initAllMaps)
