// Puts an "打开AI工作台" button right after the "ID: …" label in the title
// row of TAPD story and bug pages. TAPD is a single-page Vue app that
// re-renders the title row, so the page is re-checked on a timer and the
// button re-inserted whenever it goes missing.
(function () {
  const HOST_CLASS = "multica-ai-workbench";
  let current = null;

  // The number TAPD shows in "ID: 1055535": the long id without its
  // "11<workspace>" prefix and zero padding.
  function shortId(longId) {
    return longId.length > 9 ? String(Number(longId.slice(-9))) : longId;
  }

  // The "ID: …" label of the item on screen. A list page with a preview open
  // can hold several title rows, so prefer the one naming this item.
  function findIdLabel(item) {
    const labels = Array.from(document.querySelectorAll(".title-area__id"));
    const want = shortId(item.id);
    return (
      labels.find((el) => el.textContent.replace(/\D/g, "") === want) ||
      labels[0] ||
      null
    );
  }

  function createButton() {
    const host = document.createElement("span");
    host.className = HOST_CLASS;
    host.style.display = "inline-flex";
    host.style.alignItems = "center";
    host.style.marginLeft = "8px";
    host.style.flexShrink = "0";
    const shadow = host.attachShadow({ mode: "open" });
    shadow.innerHTML = `
      <style>
        button {
          display: inline-flex; align-items: center; gap: 4px;
          height: 24px; padding: 0 12px; border: 0; border-radius: 12px;
          background: linear-gradient(120deg, #7c3aed 0%, #2563eb 55%, #06b6d4 100%);
          color: #fff; white-space: nowrap; cursor: pointer;
          font: 600 12px/1 -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif;
          box-shadow: 0 2px 8px rgba(79, 70, 229, .35);
          transition: filter .15s, box-shadow .15s;
        }
        button:hover { filter: brightness(1.08); box-shadow: 0 3px 12px rgba(79, 70, 229, .5); }
        button:active { filter: brightness(.95); }
        button:focus-visible { outline: 2px solid #a5b4fc; outline-offset: 2px; }
      </style>
      <button type="button" title="在 Multica 桌面端打开这条任务">✦ 打开AI工作台</button>`;
    shadow.querySelector("button").addEventListener("click", (event) => {
      event.stopPropagation();
      if (!current) return;
      // An anchor click hands the custom scheme to the OS without
      // navigating the TAPD page away.
      const a = document.createElement("a");
      a.href = window.TapdItem.multicaLink(current);
      a.click();
    });
    return host;
  }

  function sync() {
    current = window.TapdItem.tapdItemFromUrl(location.href);
    const label = current ? findIdLabel(current) : null;
    for (const stale of document.querySelectorAll("." + HOST_CLASS)) {
      if (!label || stale.previousElementSibling !== label) stale.remove();
    }
    if (label && !(label.nextElementSibling && label.nextElementSibling.classList.contains(HOST_CLASS))) {
      label.insertAdjacentElement("afterend", createButton());
    }
  }

  sync();
  setInterval(sync, 600);
})();
