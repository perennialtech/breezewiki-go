function initComments() {
    const section = document.getElementById("comments")
    if (!section || section.dataset.initialized) return
    section.dataset.initialized = "true"
    const results = section.querySelector(".bw-comments__results")
    const params = new URLSearchParams(location.search)
    const targetComment = params.get("commentId")
    const targetReply = params.get("replyId")
    let scrolledToTarget = false

    async function show(page) {
        const url = new URL(section.dataset.commentsUrl, location.href)
        url.searchParams.set("page", page)
        results.textContent = "Loading comments…"
        try {
            const response = await fetch(url)
            if (!response.ok) throw new Error(`HTTP ${response.status}`)
            results.innerHTML = await response.text()
            if (!scrolledToTarget && (targetComment || targetReply)) {
                scrolledToTarget = true
                const target = (targetReply && document.getElementById(`reply-${targetReply}`)) ||
                    (targetComment && document.getElementById(`comment-${targetComment}`)) ||
                    section
                if (target !== section) target.classList.add("bw-comments__highlight")
                target.scrollIntoView({behavior: "smooth", block: "center"})
            }
        } catch {
            results.textContent = "Comments are unavailable right now."
        }
    }
    section.addEventListener("click", event => {
        const button = event.target.closest("button[data-comments-page]")
        if (!button || !section.contains(button)) return
        show(button.dataset.commentsPage)
    })
    show(params.get("comments_page") || "0")
}

initComments()
document.addEventListener("breezewiki:content-loaded", initComments)
