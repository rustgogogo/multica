// Works out which TAPD story or bug a page shows, from its address alone.
// Kept free of DOM access so it can be tested in Node.
(function (root) {
  // TAPD long ids are "11" + workspace id + the 9-digit zero-padded short id
  // (the number TAPD shows people).
  function toLongId(workspaceId, id) {
    if (id.length >= 10) return id;
    return "11" + workspaceId + id.padStart(9, "0");
  }

  const PATH_PATTERNS = [
    // New UI: /tapd_fe/<ws>/story/detail/<id>, /tapd_fe/<ws>/bug/detail/<id>
    { re: /^\/tapd_fe\/(\d+)\/(story|bug)\/detail\/(\d+)/, kind: (m) => m[2] },
    // Classic UI: /<ws>/prong/stories/view/<id>, /<ws>/bugtrace/bugs/view/<id>
    { re: /^\/(\d+)\/prong\/stories\/view\/(\d+)/, kind: () => "story", id: 2 },
    { re: /^\/(\d+)\/bugtrace\/bugs\/view\/(\d+)/, kind: () => "bug", id: 2 },
  ];

  function tapdItemFromUrl(href) {
    let url;
    try {
      url = new URL(href);
    } catch {
      return null;
    }
    if (url.hostname !== "www.tapd.cn") return null;
    for (const p of PATH_PATTERNS) {
      const m = url.pathname.match(p.re);
      if (m) {
        const id = m[p.id || 3];
        return { kind: p.kind(m), id: toLongId(m[1], id) };
      }
    }
    // A list page with an item open in the side preview:
    // ?dialog_preview_id=story_<id> or bug_<id>
    const preview = url.searchParams.get("dialog_preview_id") || "";
    const pm = preview.match(/^(story|bug)_(\d+)$/);
    const ws = url.pathname.match(/^\/(?:tapd_fe\/)?(\d+)\//);
    if (pm && ws) return { kind: pm[1], id: toLongId(ws[1], pm[2]) };
    return null;
  }

  function multicaLink(item) {
    return "multica://open/tapd?kind=" + item.kind + "&id=" + item.id;
  }

  const api = { tapdItemFromUrl, multicaLink };
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.TapdItem = api;
})(typeof self !== "undefined" ? self : this);
