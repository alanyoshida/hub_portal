// Menu do Hub nas páginas dos sistemas. O gateway acrescenta este script a
// cada página; ele monta, uma vez, um ícone flutuante que abre um painel com
// a pessoa, o caminho de volta ao Hub, os sistemas dela e a saída. Tudo vive
// num Shadow DOM fechado: o CSS do sistema não alcança o menu e o menu não
// alcança o sistema. Cada sistema tem a própria origem, então o menu só fala
// com /_hub/menu/ e /_hub/sair nessa origem, e todo endereço do Hub ou de
// outro sistema vem pronto no estado. Sem dependências. Veja docs/hub-menu.md.
(() => {
  "use strict";
  if (window.__hubMenu) return;
  window.__hubMenu = true;

  const MARGIN = 8; // menor distância entre o ícone e a borda da janela
  const DRAG_THRESHOLD = 4;
  const CORNERS = ["br", "bl", "tl", "tr"];
  const CORNER_NAMES = {
    br: "inferior direito",
    bl: "inferior esquerdo",
    tl: "superior esquerdo",
    tr: "superior direito",
  };
  // localStorage é de cada origem: a posição fica lembrada por sistema.
  const LAST_KEY = "hub-menu:last";
  const posKey = (subject) => "hub-menu:pos:" + subject;

  const css = `
:host {
  all: initial !important;
  display: block !important;
  position: fixed !important;
  top: 0 !important;
  left: 0 !important;
  width: 0 !important;
  height: 0 !important;
  z-index: 2147483000 !important;
}
* { box-sizing: border-box; }
[hidden] { display: none !important; }
.root {
  font-family: system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans", "Liberation Sans", sans-serif;
  font-size: 15px;
  line-height: 1.5;
  color: #1d1f24;
  -webkit-font-smoothing: antialiased;
  text-align: left;
  letter-spacing: normal;
  text-transform: none;
}
::selection { background: #e4e8f6; color: #1d1f24; }
:focus { outline: none; }
:focus-visible { outline: 2px solid #1f3fa6; outline-offset: 2px; }

.icon {
  position: fixed;
  width: 44px;
  height: 44px;
  margin: 0;
  padding: 0;
  display: grid;
  place-items: center;
  background: #fbfbf9;
  color: #1d1f24;
  border: 2px solid #1d1f24;
  border-radius: 2px;
  font-family: inherit;
  font-size: 22px;
  font-weight: 800;
  line-height: 1;
  letter-spacing: -0.02em;
  cursor: grab;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
  transition: background-color 120ms ease-out, color 120ms ease-out;
}
.icon:hover { background: #e7e9e3; }
.icon[aria-expanded="true"] { background: linear-gradient(#1d1f24, #1d1f24) bottom / 100% 3px no-repeat, #e7e9e3; }
.icon.dragging { cursor: grabbing; }

.panel {
  position: fixed;
  width: 304px;
  max-width: calc(100vw - 16px);
  max-height: calc(100vh - 16px);
  overflow: auto;
  overscroll-behavior: contain;
  background: #f2f3ef;
  border: 2px solid #1d1f24;
  border-radius: 2px;
  scrollbar-color: #8f939b transparent;
  scrollbar-width: thin;
}
.panel[hidden] { display: none; }
@media (prefers-reduced-motion: no-preference) {
  .panel.opening { animation: open 160ms cubic-bezier(0.16, 1, 0.3, 1); }
  @keyframes open { from { opacity: 0; transform: translateY(var(--from, 6px)); } }
}

.head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 16px 12px;
  border-bottom: 2px solid #1d1f24;
}
.mark { display: block; font-size: 22px; font-weight: 800; letter-spacing: -0.02em; line-height: 1.1; }
.who { display: block; margin-top: 4px; font-size: 13px; color: #474b54; overflow-wrap: anywhere; }
.close {
  flex: none;
  width: 36px;
  height: 36px;
  margin: -4px -6px 0 0;
  display: grid;
  place-items: center;
  background: transparent;
  color: #1d1f24;
  border: 1px solid transparent;
  border-radius: 2px;
  cursor: pointer;
}
.close:hover { background: #e7e9e3; border-color: #8f939b; }
.close svg { width: 16px; height: 16px; }

.section { padding: 12px 16px 16px; }
.section + .section { border-top: 1px solid #d3d6cf; }
.col-head {
  display: block;
  margin: 0 0 4px;
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
  color: #474b54;
}
ul { list-style: none; margin: 0; padding: 0; }
.system {
  display: block;
  min-height: 44px;
  padding: 8px;
  margin: 0 -8px;
  color: #1d1f24;
  text-decoration: none;
  border-radius: 2px;
  transition: background-color 120ms ease-out, color 120ms ease-out;
}
.system:hover { background: #fbfbf9; color: #1f3fa6; }
.system:hover .name { text-decoration: underline; text-underline-offset: 3px; }
.system .name { display: block; font-weight: 600; overflow-wrap: anywhere; }
.system .meta { display: block; font-size: 13px; color: #62666f; }
.system .route {
  font-family: ui-monospace, "SF Mono", "Cascadia Mono", "JetBrains Mono", "Liberation Mono", Menlo, monospace;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  color: #62666f;
}
.system[aria-current="page"] { color: #1f3fa6; }
.system[aria-current="page"] .name { font-weight: 700; }
.here { color: #474b54; }
.note { margin: 4px 0 0; font-size: 13px; color: #474b54; }

.actions { display: grid; gap: 8px; }
.link {
  display: flex;
  align-items: center;
  min-height: 36px;
  color: #1f3fa6;
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 3px;
  text-decoration-thickness: 1px;
}
.link:hover { color: #172f80; text-decoration-thickness: 2px; }
.row { display: flex; gap: 8px; flex-wrap: wrap; }
form { margin: 0; }
.quiet {
  height: 30px;
  padding: 0 12px;
  background: transparent;
  color: #1d1f24;
  border: 1px solid #8f939b;
  border-radius: 2px;
  font-family: inherit;
  font-size: 14px;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  transition: background-color 120ms ease-out, border-color 120ms ease-out;
}
.quiet:hover { background: #e7e9e3; border-color: #1d1f24; }

.badge {
  position: absolute;
  top: -9px;
  right: -9px;
  min-width: 22px;
  height: 22px;
  padding: 0 5px;
  display: grid;
  place-items: center;
  background: #1d1f24;
  color: #fbfbf9;
  border: 2px solid #fbfbf9;
  border-radius: 2px;
  font-size: 12px;
  font-weight: 800;
  font-variant-numeric: tabular-nums;
  letter-spacing: 0;
  line-height: 1;
  pointer-events: none;
}
.badge[hidden] { display: none; }

.notes-head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 4px; }
.notes-head .col-head { margin: 0; }
.mark-all {
  padding: 0;
  background: none;
  border: 0;
  color: #1f3fa6;
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  text-decoration: underline;
  text-underline-offset: 3px;
  cursor: pointer;
}
.mark-all:hover { color: #172f80; }
.mark-all[hidden] { display: none; }
.note-item {
  display: block;
  margin: 0 -8px;
  width: calc(100% + 16px);
  padding: 8px;
  background: none;
  border: 0;
  border-radius: 2px;
  color: #1d1f24;
  font-family: inherit;
  font-size: 15px;
  line-height: 1.4;
  text-align: left;
  text-decoration: none;
  cursor: pointer;
  transition: background-color 120ms ease-out;
}
.note-item:hover { background: #fbfbf9; }
.note-item:hover .note-title { color: #1f3fa6; text-decoration: underline; text-underline-offset: 3px; }
.note-title { display: block; font-weight: 400; overflow-wrap: anywhere; }
.note-item.unread .note-title { font-weight: 700; }
.note-body {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  margin-top: 2px;
  font-size: 13px;
  color: #474b54;
  overflow-wrap: anywhere;
}
.note-meta { display: block; margin-top: 2px; font-size: 13px; color: #62666f; }
.note-new { font-weight: 700; color: #1d1f24; }
.note-urgent { font-weight: 700; color: #b3261e; }
.see-all, .others { display: inline-block; margin-top: 4px; margin-right: 12px; font-size: 13px; }

.urgent {
  position: fixed;
  width: 320px;
  max-width: calc(100vw - 16px);
  padding: 16px;
  background: #fbfbf9;
  border: 2px solid #1d1f24;
  border-radius: 2px;
}
.urgent[hidden] { display: none; }
@media (prefers-reduced-motion: no-preference) {
  .urgent.arriving { animation: press 420ms cubic-bezier(0.16, 1, 0.3, 1); }
  @keyframes press {
    0% { opacity: 0; transform: scale(1.06) rotate(-1deg); filter: blur(1px); }
    60% { opacity: 1; transform: scale(0.99) rotate(0); filter: none; }
  }
}
.stamp {
  display: inline-block;
  margin-bottom: 12px;
  padding: 3px 10px 2px;
  color: #b3261e;
  border: 3px double #b3261e;
  border-radius: 3px;
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.14em;
  text-transform: uppercase;
  transform: rotate(-4deg);
  opacity: 0.9;
}
.urgent-title { display: block; margin: 0; font-size: 17px; font-weight: 700; line-height: 1.3; overflow-wrap: anywhere; }
.urgent-body { margin: 4px 0 0; color: #1d1f24; overflow-wrap: anywhere; white-space: pre-line; }
.urgent-meta { display: block; margin-top: 8px; font-size: 13px; color: #62666f; }
.urgent-actions { display: flex; align-items: center; gap: 16px; margin-top: 16px; }
.primary {
  height: 30px;
  padding: 0 12px;
  background: #1f3fa6;
  color: #ffffff;
  border: 1px solid #1f3fa6;
  border-radius: 2px;
  font-family: inherit;
  font-size: 14px;
  font-weight: 600;
  line-height: 1;
  cursor: pointer;
  transition: background-color 120ms ease-out;
}
.primary:hover { background: #172f80; border-color: #172f80; }
.urgent-actions .link { min-height: 30px; font-size: 14px; }
.sr {
  position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px;
  overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0;
}
`;

  // Host: an element of its own on <html>, outside what frameworks usually
  // re-render. Its own styles live in :host with !important, which wins over
  // the page's !important rules, and need no inline style (so a page CSP
  // without 'unsafe-inline' styles does not block them).
  const host = document.createElement("hub-menu");
  const shadow = host.attachShadow({ mode: "closed" });
  if ("adoptedStyleSheets" in shadow && typeof CSSStyleSheet === "function" && "replaceSync" in CSSStyleSheet.prototype) {
    const sheet = new CSSStyleSheet();
    sheet.replaceSync(css);
    shadow.adoptedStyleSheets = [sheet];
  } else {
    const style = document.createElement("style");
    style.textContent = css;
    shadow.appendChild(style);
  }

  const el = (tag, attrs = {}, ...children) => {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (v === false || v == null) continue;
      if (k === "class") node.className = v;
      else if (k === "text") node.textContent = v;
      else node.setAttribute(k, v === true ? "" : v);
    }
    for (const c of children) if (c) node.append(c);
    return node;
  };
  const svg = (paths) => {
    const ns = "http://www.w3.org/2000/svg";
    const s = document.createElementNS(ns, "svg");
    s.setAttribute("viewBox", "0 0 16 16");
    s.setAttribute("aria-hidden", "true");
    for (const d of paths) {
      const p = document.createElementNS(ns, "path");
      p.setAttribute("d", d);
      p.setAttribute("stroke", "currentColor");
      p.setAttribute("stroke-width", "2");
      p.setAttribute("stroke-linecap", "square");
      p.setAttribute("fill", "none");
      s.append(p);
    }
    return s;
  };

  const root = el("div", { class: "root" });
  const icon = el("button", {
    type: "button",
    class: "icon",
    "aria-label": "Menu do Hub",
    "aria-expanded": "false",
    "aria-controls": "hub-menu-panel",
    title: "Menu do Hub (arraste para mudar de lugar)",
    text: "H",
  });
  const badge = el("span", { class: "badge", "aria-hidden": "true", hidden: true });
  icon.append(badge);
  const who = el("span", { class: "who", text: "" });
  const closeBtn = el("button", { type: "button", class: "close", "aria-label": "Fechar o menu do Hub" }, svg(["M3 3l10 10", "M13 3L3 13"]));
  const systemsList = el("ul");
  const systemsNote = el("p", { class: "note", text: "Carregando seus sistemas…" });
  const corner = el("button", { type: "button", class: "quiet", text: "Mudar de canto" });
  const notesList = el("ul");
  const notesNote = el("p", { class: "note", text: "Carregando suas notificações…" });
  const markAll = el("button", { type: "button", class: "mark-all", text: "Marcar todas como lidas", hidden: true });
  // Addresses at the Hub's origin come in the state; until then they point
  // at nothing.
  const seeAll = el("a", { class: "link see-all", text: "Ver todas no Hub" });
  const othersLink = el("a", { class: "link others", hidden: true });
  const homeLink = el("a", { class: "link", text: "Tela inicial do Hub" });
  const urgentTitle = el("p", { class: "urgent-title" });
  const urgentBody = el("p", { class: "urgent-body" });
  const urgentMeta = el("span", { class: "urgent-meta" });
  const urgentLink = el("a", { class: "link", text: "Abrir" });
  const urgentOk = el("button", { type: "button", class: "primary", text: "Entendi" });
  const urgent = el(
    "div",
    { class: "urgent", hidden: true },
    el("span", { class: "stamp", text: "Urgente" }),
    urgentTitle,
    urgentBody,
    urgentMeta,
    el("div", { class: "urgent-actions" }, urgentOk, urgentLink),
  );
  // The alert region exists from the start, so screen readers announce what
  // goes into it.
  const alertRegion = el("div", { role: "alert" }, urgent);
  const live = el("p", { class: "sr", "aria-live": "polite" });
  const panel = el(
    "div",
    { class: "panel", id: "hub-menu-panel", role: "dialog", "aria-label": "Menu do Hub", hidden: true },
    el("div", { class: "head" }, el("div", {}, el("span", { class: "mark", text: "Hub" }), who), closeBtn),
    el(
      "section",
      { class: "section", "aria-label": "Notificações" },
      el("div", { class: "notes-head" }, el("span", { class: "col-head", text: "Notificações" }), markAll),
      notesList,
      notesNote,
      othersLink,
      seeAll,
    ),
    el("nav", { class: "section", "aria-label": "Seus sistemas" }, el("span", { class: "col-head", text: "Seus sistemas" }), systemsList, systemsNote),
    el(
      "div",
      { class: "section actions" },
      homeLink,
      el(
        "div",
        { class: "row" },
        corner,
        el("form", { method: "post", action: "/_hub/sair" }, el("button", { type: "submit", class: "quiet", text: "Sair do Hub" })),
      ),
    ),
    live,
  );
  root.append(icon, panel, alertRegion);
  shadow.append(root);

  // Position: the nearest corner and the distances to its two edges, so the
  // icon keeps its place when the window changes size.
  let subject = null;
  let pos = { corner: "br", x: 24, y: 24 };
  const read = (key) => {
    try {
      const v = JSON.parse(localStorage.getItem(key) || "null");
      if (v && CORNERS.includes(v.corner) && Number.isFinite(v.x) && Number.isFinite(v.y)) return v;
    } catch (_) {}
    return null;
  };
  const save = () => {
    try {
      if (subject) {
        localStorage.setItem(posKey(subject), JSON.stringify(pos));
        localStorage.setItem(LAST_KEY, subject);
      }
    } catch (_) {}
  };
  try {
    const last = localStorage.getItem(LAST_KEY);
    if (last) pos = read(posKey(last)) || pos;
  } catch (_) {}

  const size = () => icon.getBoundingClientRect().width || 44;
  const viewport = () => ({ w: document.documentElement.clientWidth || innerWidth, h: document.documentElement.clientHeight || innerHeight });
  const clamp = (v, lo, hi) => Math.min(Math.max(v, lo), Math.max(lo, hi));

  // Top-left of the icon for the stored position, kept inside the window.
  const place = () => {
    const { w, h } = viewport();
    const s = size();
    const left = pos.corner[1] === "l" ? pos.x : w - s - pos.x;
    const top = pos.corner[0] === "t" ? pos.y : h - s - pos.y;
    return { left: clamp(left, MARGIN, w - s - MARGIN), top: clamp(top, MARGIN, h - s - MARGIN) };
  };
  const fromPoint = (left, top) => {
    const { w, h } = viewport();
    const s = size();
    left = clamp(left, MARGIN, w - s - MARGIN);
    top = clamp(top, MARGIN, h - s - MARGIN);
    const vertical = top + s / 2 < h / 2 ? "t" : "b";
    const horizontal = left + s / 2 < w / 2 ? "l" : "r";
    return {
      corner: vertical + horizontal,
      x: Math.round(horizontal === "l" ? left : w - s - left),
      y: Math.round(vertical === "t" ? top : h - s - top),
    };
  };
  const render = () => {
    const { left, top } = place();
    icon.style.left = left + "px";
    icon.style.top = top + "px";
    if (!panel.hidden) anchorPanel();
    if (!urgent.hidden) anchor(urgent);
  };

  // Panel and urgent card open next to the icon, toward the side with more room.
  const anchor = (node) => {
    const { w, h } = viewport();
    const r = icon.getBoundingClientRect();
    const pw = node.offsetWidth;
    const ph = node.offsetHeight;
    const below = r.top + r.height / 2 < h / 2;
    const leftSide = r.left + r.width / 2 < w / 2;
    const left = leftSide ? r.left : r.right - pw;
    const top = below ? r.bottom + 12 : r.top - 12 - ph;
    node.style.left = clamp(left, MARGIN, w - pw - MARGIN) + "px";
    node.style.top = clamp(top, MARGIN, h - ph - MARGIN) + "px";
    node.style.setProperty("--from", below ? "-6px" : "6px");
  };
  const anchorPanel = () => anchor(panel);

  // Data: the whole menu state on mount (the person, her systems, the Hub's
  // addresses and the notifications that belong here), then the stream.
  let systemsLoaded = false;
  let current = "";
  const getJSON = (url) =>
    fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" } }).then((r) => {
      if (!r.ok) throw new Error(url + ": " + r.status);
      return r.json();
    });
  const hostOf = (url) => {
    try {
      return new URL(url).host;
    } catch (_) {
      return "";
    }
  };
  const markCurrent = () => {
    for (const a of systemsList.querySelectorAll("a")) {
      const here = a.dataset.route === current;
      if (here) a.setAttribute("aria-current", "page");
      else a.removeAttribute("aria-current");
      a.querySelector(".here").hidden = !here;
    }
  };
  const showSystems = (systems) => {
    systemsList.replaceChildren(
      ...systems.map((s) =>
        el(
          "li",
          {},
          el(
            "a",
            { class: "system", href: s.url, "data-route": s.route },
            el("span", { class: "name", text: s.name }),
            el("span", { class: "meta" }, el("span", { class: "route", text: hostOf(s.url) }), el("span", { class: "here", hidden: true, text: " · você está aqui" })),
          ),
        ),
      ),
    );
    systemsNote.textContent = systems.length ? "" : "Nenhum outro sistema liberado para você.";
    systemsNote.hidden = systems.length > 0;
    markCurrent();
    // The list arrived after the panel opened: the first item is now a
    // system, so move there unless the person already moved on.
    if (!panel.hidden && autoFocus && shadow.activeElement === autoFocus) focusFirst();
  };
  const loadSystems = () => {
    if (systemsLoaded) return;
    systemsLoaded = true;
    getJSON("/_hub/menu/estado")
      .then((st) => {
        who.textContent = (st.person && st.person.name) || "";
        current = st.current || "";
        if (st.hub_home) homeLink.setAttribute("href", st.hub_home);
        if (st.hub_notifications) {
          seeAll.setAttribute("href", st.hub_notifications);
          othersLink.setAttribute("href", st.hub_notifications);
        }
        if (st.person && st.person.subject) {
          subject = st.person.subject;
          const mine = read(posKey(subject));
          if (mine) pos = mine;
          try {
            localStorage.setItem(LAST_KEY, subject);
          } catch (_) {}
          render();
        }
        showSystems(st.systems || []);
        applyState(st);
      })
      .catch(() => {
        systemsLoaded = false;
        systemsNote.hidden = false;
        systemsNote.textContent = "Não foi possível carregar seus sistemas agora. A tela inicial do Hub mostra todos.";
      });
  };

  const focusables = () => [...panel.querySelectorAll("a[href], button:not([disabled])")].filter((n) => !n.closest("[hidden]"));
  let autoFocus = null;
  const focusFirst = () => {
    autoFocus = focusables().find((n) => n !== closeBtn) || closeBtn;
    autoFocus.focus();
  };
  const open = () => {
    loadSystems();
    markCurrent();
    panel.hidden = false;
    panel.classList.remove("opening");
    void panel.offsetWidth;
    panel.classList.add("opening");
    icon.setAttribute("aria-expanded", "true");
    urgent.hidden = true;
    anchorPanel();
    focusFirst();
  };
  const close = (returnFocus) => {
    if (panel.hidden) return;
    panel.hidden = true;
    icon.setAttribute("aria-expanded", "false");
    if (returnFocus) icon.focus();
    showUrgent();
  };

  // Drag with pointer events; a short move still counts as a click.
  let drag = null;
  let suppressClick = false;
  icon.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    const r = icon.getBoundingClientRect();
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, dx: e.clientX - r.left, dy: e.clientY - r.top, moved: false };
    icon.setPointerCapture(e.pointerId);
  });
  icon.addEventListener("pointermove", (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    if (!drag.moved && Math.hypot(e.clientX - drag.x, e.clientY - drag.y) < DRAG_THRESHOLD) return;
    if (!drag.moved) {
      drag.moved = true;
      icon.classList.add("dragging");
      close(false);
    }
    pos = fromPoint(e.clientX - drag.dx, e.clientY - drag.dy);
    render();
  });
  const endDrag = (e) => {
    if (!drag || e.pointerId !== drag.id) return;
    if (drag.moved) {
      suppressClick = true;
      icon.classList.remove("dragging");
      save();
    }
    drag = null;
  };
  icon.addEventListener("pointerup", endDrag);
  icon.addEventListener("pointercancel", endDrag);
  icon.addEventListener("click", () => {
    if (suppressClick) {
      suppressClick = false;
      return;
    }
    if (panel.hidden) open();
    else close(true);
  });

  closeBtn.addEventListener("click", () => close(true));
  corner.addEventListener("click", () => {
    const next = CORNERS[(CORNERS.indexOf(pos.corner) + 1) % CORNERS.length];
    pos = { corner: next, x: 24, y: 24 };
    save();
    render();
    live.textContent = "Ícone do Hub no canto " + CORNER_NAMES[next] + ".";
  });
  shadow.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") autoFocus = null;
    if (e.key === "Escape" && !panel.hidden) {
      e.stopPropagation();
      close(true);
    }
  });
  // Clicks outside close the panel; the page still gets every event.
  document.addEventListener(
    "pointerdown",
    (e) => {
      if (!panel.hidden && !e.composedPath().includes(host)) close(false);
    },
    { capture: true, passive: true },
  );
  addEventListener("resize", render, { passive: true });
  // The panel grows when the systems arrive; keep it inside the window.
  if (typeof ResizeObserver === "function") {
    new ResizeObserver(() => {
      if (!panel.hidden) anchorPanel();
    }).observe(panel);
  }


  // Notifications: one stream with the person's whole state, kept open; the
  // browser reconnects it by itself.
  let state = { unread: 0, others: 0, recent: [], urgent: [] };
  const timeFmt = typeof Intl.RelativeTimeFormat === "function" ? new Intl.RelativeTimeFormat("pt-BR", { numeric: "auto" }) : null;
  const ago = (iso) => {
    const secs = (new Date(iso).getTime() - Date.now()) / 1000;
    if (!timeFmt || !Number.isFinite(secs)) return "";
    const steps = [[60, "second"], [60, "minute"], [24, "hour"], [7, "day"], [4.35, "week"], [12, "month"], [Infinity, "year"]];
    let v = secs;
    for (const [size, unit] of steps) {
      if (Math.abs(v) < size) return timeFmt.format(Math.round(v), unit);
      v /= size;
    }
    return "";
  };
  const post = (url) =>
    fetch(url, { method: "POST", credentials: "same-origin", keepalive: true, headers: { Accept: "application/json" } })
      .then((r) => (r.ok ? r.json() : null))
      .then((st) => st && applyState(st))
      .catch(() => {});
  const markRead = (n) => post("/_hub/menu/notificacoes/" + n.id + "/lida");

  const renderNotes = () => {
    const items = state.recent.slice(0, 6).map((n) => {
      const meta = el("span", { class: "note-meta" }, n.sender_name + " · " + ago(n.created_at));
      if (!n.read) meta.prepend(el("span", { class: "note-new", text: "Nova · " }));
      if (n.urgent) meta.prepend(el("span", { class: "note-urgent", text: "Urgente · " }));
      const content = [
        el("span", { class: "note-title", text: n.title }),
        n.body ? el("span", { class: "note-body", text: n.body }) : null,
        meta,
      ];
      const cls = "note-item" + (n.read ? "" : " unread");
      const item = n.link
        ? el("a", { class: cls, href: n.url || n.link }, ...content)
        : el("button", { type: "button", class: cls }, ...content);
      item.addEventListener("click", () => {
        if (!n.read) markRead(n);
      });
      return el("li", {}, item);
    });
    notesList.replaceChildren(...items);
    notesNote.hidden = items.length > 0;
    notesNote.textContent = "Nenhuma notificação nos últimos 90 dias.";
    markAll.hidden = state.unread - state.others <= 0;
    othersLink.hidden = state.others === 0;
    othersLink.textContent =
      state.others === 1 ? "1 não lida em outros sistemas" : state.others + " não lidas em outros sistemas";
  };
  const renderBadge = () => {
    const n = state.unread;
    badge.hidden = n === 0;
    badge.textContent = n > 99 ? "99+" : String(n);
    icon.setAttribute(
      "aria-label",
      n === 0 ? "Menu do Hub" : "Menu do Hub, " + n + (n === 1 ? " notificação não lida" : " notificações não lidas"),
    );
  };
  let shownUrgent = null;
  const showUrgent = () => {
    const n = state.urgent[0];
    if (!n || !panel.hidden) {
      urgent.hidden = true;
      shownUrgent = null;
      return;
    }
    if (shownUrgent === n.id && !urgent.hidden) return;
    shownUrgent = n.id;
    urgentTitle.textContent = n.title;
    urgentBody.textContent = n.body || "";
    urgentBody.hidden = !n.body;
    urgentMeta.textContent = n.sender_name + " · " + ago(n.created_at);
    if (n.link) urgentLink.setAttribute("href", n.url || n.link);
    urgentLink.hidden = !n.link;
    urgent.hidden = false;
    urgent.classList.remove("arriving");
    void urgent.offsetWidth;
    urgent.classList.add("arriving");
    anchor(urgent);
  };
  urgentOk.addEventListener("click", () => {
    const n = state.urgent.find((u) => u.id === shownUrgent);
    urgent.hidden = true;
    if (n) {
      state = { ...state, urgent: state.urgent.filter((u) => u.id !== n.id) };
      markRead(n);
    }
    showUrgent();
  });
  urgentLink.addEventListener("click", () => {
    const n = state.urgent.find((u) => u.id === shownUrgent);
    if (n) markRead(n);
  });
  markAll.addEventListener("click", () => post("/_hub/menu/notificacoes/lidas"));
  const applyState = (st) => {
    state = { unread: st.unread || 0, others: st.unread_other_systems || 0, recent: st.recent || [], urgent: st.urgent || [] };
    renderBadge();
    renderNotes();
    showUrgent();
  };
  if (typeof EventSource === "function") {
    const stream = new EventSource("/_hub/menu/fluxo");
    stream.addEventListener("state", (e) => {
      try {
        applyState(JSON.parse(e.data));
      } catch (_) {}
    });
  }

  // Single-page apps may rewrite the document; put the menu back if removed.
  const mount = () => {
    if (!host.isConnected) document.documentElement.append(host);
  };
  new MutationObserver(mount).observe(document.documentElement, { childList: true });
  mount();
  render();
  loadSystems();
})();
