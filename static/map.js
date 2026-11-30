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
    if (!viewport || !stage || !img || !markerLayer || !catList || !popup) return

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

    function resetView() {
        const vw = viewport.clientWidth || 800
        const vh = viewport.clientHeight || 560
        const iw = img.naturalWidth || data.width || 1000
        const ih = img.naturalHeight || data.height || 1000
        stage.style.width = `${iw}px`
        stage.style.height = `${ih}px`
        const fit = Math.min(vw / iw, vh / ih)
        scale = Math.max(0.1, Math.min(2, fit))
        minScale = Math.min(0.25, scale * 0.5)
        tx = (vw - iw * scale) / 2
        ty = (vh - ih * scale) / 2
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
            showPopup(m, cat)
        })
        markerLayer.append(btn)
        markerNodes.push({marker: m, node: btn})
    }

    function showPopup(m, cat) {
        popup.replaceChildren()
        const head = document.createElement("div")
        head.className = "bw-map__popup-head"
        const h3 = document.createElement("h3")
        h3.textContent = m.title || cat?.name || "Marker"
        const close = document.createElement("button")
        close.type = "button"
        close.textContent = "Close"
        close.addEventListener("click", () => { popup.hidden = true })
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
        if (m.linkHref) {
            const p = document.createElement("p")
            const a = document.createElement("a")
            a.href = m.linkHref
            a.textContent = m.linkLabel || m.title || "Open page"
            p.append(a)
            popup.append(p)
        }
        popup.hidden = false
    }

    function applyFilters() {
        const term = (searchInput?.value || "").trim().toLowerCase()
        let visible = 0
        for (const {marker, node} of markerNodes) {
            const catOK = !categories.size || enabledCats.has(marker.categoryId)
            const textOK = !term || (marker.title || "").toLowerCase().includes(term) || (marker.description || "").toLowerCase().includes(term)
            const show = catOK && textOK
            node.hidden = !show
            if (show) visible++
        }
        if (status) {
            status.textContent = `${visible} of ${markerNodes.length} markers shown`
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
        if (!event.target.closest(".bw-map__marker, .bw-map__popup")) popup.hidden = true
    })
    root.addEventListener("keydown", event => {
        if (event.key === "Escape") popup.hidden = true
    })

    if (img.complete && img.naturalWidth > 0) resetView()
    else img.addEventListener("load", resetView, {once: true})
    applyFilters()
}

function initAllMaps() {
    for (const el of document.querySelectorAll(".bw-map")) initMap(el)
}

initAllMaps()
document.addEventListener("breezewiki:content-loaded", initAllMaps)
