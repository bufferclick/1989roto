import {
  categories,
  allowedDownload,
  imageURL,
  validGitHub,
  catalogRows,
  filterRows,
  readPublic,
} from "./catalog.js";
import {
  $,
  el,
  btn,
  ext,
  credit,
  field,
  pageHead,
  issue,
  formFlow,
} from "./dom.js";

const base = document.documentElement.dataset.base,
  adminPage = document.documentElement.dataset.route === "admin";
const config = window.ROTO_CONFIG || {},
  ready = Boolean(window.isSecureContext && config.apiKey && config.appId);
const view = $("#view"),
  sheet = $("#sheet");
let api,
  user = null,
  loadingAuth = ready,
  authError = false,
  epoch = 0,
  toastTimer;
const goto = (name) => {
  if (adminPage) location.assign(base + "#" + name);
  else if (location.hash === "#" + name) render(true);
  else location.hash = name;
};
function toast(s) {
  const e = $("#toast");
  e.textContent = s;
  e.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => e.classList.remove("show"), 3400);
}
function modal(title, ...children) {
  $("#dialog-body").replaceChildren(el("h2", {}, title), ...children);
  if (!sheet.open) sheet.showModal();
}
sheet.addEventListener("close", () => {
  if (!sheet.open) $("#dialog-body").replaceChildren();
});
function authDialog(create = false, next = "desk") {
  if (!ready || authError || loadingAuth || !api) {
    modal(
      "Account desk",
      el(
        "p",
        {},
        !ready
          ? "Accounts are not configured on this installation. You can still browse without signing in."
          : loadingAuth
            ? "Connecting to the account service. Try again in a moment."
            : "The account service is unavailable. You can still browse.",
      ),
      btn("Continue browsing", () => sheet.close(), "button ghost"),
    );
    return;
  }
  const f = el(
    "form",
    {},
    field("handle", "Username", {
      minlength: 3,
      maxlength: 25,
      autocomplete: "username",
      placeholder: "your_handle",
    }),
    field("password", "Password", {
      type: "password",
      minlength: create ? 10 : 1,
      maxlength: 256,
      autocomplete: create ? "new-password" : "current-password",
    }),
    el(
      "div",
      { class: "actions" },
      el(
        "button",
        { class: "button primary", type: "submit" },
        create ? "Create account" : "Sign in",
      ),
      btn(
        create ? "Already registered?" : "Create an account",
        () => authDialog(!create, next),
        "text-action",
      ),
    ),
  );
  modal(
    create ? "Create a creator account" : "Sign in to the archive",
    el(
      "p",
      {},
      create
        ? "Choose a username and a password of at least 10 characters. No account is needed to browse."
        : "Sign in to manage your own submissions.",
    ),
    formFlow(f, async (d) => {
      await api.enter(d.handle, d.password, create);
      sheet.close();
      if (next === "submit") submitDialog();
      else if (adminPage) render();
      else goto("desk");
    }),
  );
}
function accountMenu() {
  if (!user) {
    authDialog();
    return;
  }
  modal(
    "@" + user.handle,
    el(
      "div",
      { class: "stack" },
      btn(
        "My submissions",
        () => {
          sheet.close();
          goto("desk");
        },
        "button primary",
      ),
      user.admin
        ? el(
            "a",
            { class: "button ghost", href: base + "admin/" },
            "Moderation desk",
          )
        : null,
      btn(
        "Sign out",
        async () => {
          try {
            await api.leave();
            sheet.close();
            toast("Signed out.");
          } catch (e) {
            toast(issue(e));
          }
        },
        "button ghost",
      ),
    ),
  );
}
$("#account").onclick = accountMenu;
$("#submit").onclick = () => submitDialog();
function submitDialog(row) {
  if (!user) {
    authDialog(false, "submit");
    return;
  }
  const d = row?.draft ?? {},
    editing = Boolean(row);
  const f = el(
    "form",
    {},
    field(
      "download",
      "Download URL — must start with https://karnlinks.pages.dev/",
      {
        type: "url",
        maxlength: 2048,
        placeholder: "https://karnlinks.pages.dev/…",
      },
      d.download,
    ),
    field(
      "thumbnail",
      "Thumbnail URL",
      { type: "url", maxlength: 2048, placeholder: "https://…" },
      d.thumbnail,
    ),
    field("title", "Mod title", { minlength: 2, maxlength: 72 }, d.title),
    field(
      "description",
      "Description",
      { kind: "textarea", minlength: 4, maxlength: 900 },
      d.description,
    ),
    field(
      "category",
      "Category",
      { kind: "select", options: categories },
      d.category ?? "Other",
    ),
    field(
      "github",
      "GitHub profile — for the avatar only",
      {
        type: "url",
        maxlength: 140,
        placeholder: "https://github.com/username",
      },
      d.github ? "https://github.com/" + d.github : "",
    ),
    el(
      "button",
      { class: "button primary", type: "submit" },
      editing ? "Send edit for review" : "Submit for review",
    ),
  );
  modal(
    editing ? "Edit submission" : "Submit a mod",
    el(
      "p",
      {},
      "Buffer reviews each revision. Approved listings stay unchanged until an edit is accepted.",
    ),
    formFlow(f, async (data) => {
      if (!allowedDownload(data.download))
        throw Error(
          "Download links must start with https://karnlinks.pages.dev/",
        );
      if (!imageURL(data.thumbnail))
        throw Error("Use a public HTTPS thumbnail URL.");
      await api.call("submitOverlay", {
        ...data,
        ...(editing ? { id: row.id, revision: row.revision } : {}),
      });
      sheet.close();
      toast("Revision sent for review.");
      goto("desk");
    }),
  );
}
function locked(admin) {
  return el(
    "div",
    { class: "empty" },
    el(
      "span",
      {},
      el("b", {}, admin ? "Restricted staff area. " : "Creator desk. "),
      loadingAuth
        ? "Checking your session…"
        : user
          ? "This account does not have access."
          : "Sign in to continue.",
    ),
    !loadingAuth && !user ? btn("Sign in", () => authDialog()) : null,
  );
}
function empty(s, action) {
  return el(
    "div",
    { class: "empty", role: "status" },
    el("span", {}, s),
    action,
  );
}
const date = (millis) =>
  new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(
    new Date(millis),
  );
function card(v) {
  const thumb = el("div", { class: "thumb" }),
    url = imageURL(v.thumbnail);
  const noThumb = el("span", { class: "no-thumb" }, "No thumbnail");
  thumb.append(noThumb);
  if (url) {
    const img = el("img", {
      src: url,
      alt: "",
      loading: "lazy",
      referrerpolicy: "no-referrer",
      onerror: (e) => e.target.remove(),
    });
    thumb.append(img);
  }

  return el(
    "article",
    { class: "card" },
    thumb,
    el(
      "div",
      { class: "cardbody" },
      el("h3", {}, v.title),
      el("p", {}, v.description),
      el(
        "div",
        { class: "cardfoot" },
        credit(v.creator, v.github),
        el("span", { class: "meta" }, `${v.category} · ${date(v.publishedAt)}`),
        ext("Download .roto", v.download, "text-action"),
      ),
    ),
  );
}
let filters = { query: "", category: "All", sort: "recent" };
async function catalogue(key) {
  const q = el("input", {
    type: "search",
    "aria-label": "Search approved mods",
    placeholder: "Search title, creator or description",
  });
  q.value = filters.query;
  const sort = el(
    "select",
    { class: "select", "aria-label": "Sort mods" },
    el("option", { value: "recent" }, "Newest first"),
    el("option", { value: "title" }, "Title A–Z"),
  );
  sort.value = filters.sort;
  const count = el("span", { class: "count", "aria-live": "polite" }),
    chips = el("div", {
      class: "filter-row",
      "aria-label": "Filter by category",
    }),
    results = el("div", {}, empty("Reading the public catalogue…"));
  let rows = null;
  function paint() {
    for (const b of chips.querySelectorAll("button"))
      b.setAttribute(
        "aria-pressed",
        String(filters.category === b.textContent),
      );
    if (!rows) return;
    const matches = filterRows(rows, filters);
    count.textContent = `${matches.length} of ${rows.length} files`;
    results.replaceChildren(
      matches.length
        ? el("div", { class: "grid" }, ...matches.map(card))
        : empty(
            rows.length
              ? "No mods match these filters."
              : "No approved mods have been published yet.",
            rows.length
              ? btn("Clear filters", () => {
                  filters = { query: "", category: "All", sort: "recent" };
                  q.value = "";
                  sort.value = "recent";
                  paint();
                })
              : btn("Submit a mod", () => submitDialog()),
          ),
    );
  }
  for (const c of ["All", ...categories])
    chips.append(
      btn(
        c,
        () => {
          filters.category = c;
          paint();
        },
        "chip",
      ),
    );
  chips.append(count);
  q.oninput = () => {
    filters.query = q.value;
    paint();
  };
  sort.onchange = () => {
    filters.sort = sort.value;
    paint();
  };
  view.append(
    pageHead("Mod catalogue"),
    el("div", { class: "tools" }, el("label", { class: "searchbox" }, "Search:", q), sort),
    chips,
    results,
  );
  paint();
  try {
    const data = await readPublic("catalog");
    if (key !== epoch) return;
    rows = catalogRows(data);
    paint();
  } catch {
    if (key !== epoch) return;
    results.replaceChildren(
      empty(
        "The community catalogue is unavailable. The project downloads above are still available.",
        btn("Retry", () => render()),
      ),
    );
  }

}
async function bulletin(key) {
  view.append(pageHead("Announcements"));
  const list = el("div", { class: "stack" }, empty("Reading announcements…"));
  view.append(list);
  try {
    const obj = await readPublic("announcements");
    if (key !== epoch) return;
    const rows = Object.values(obj ?? {})
      .filter(
        (v) =>
          v?.creator === "buffer" &&
          v.github === "bufferclick" &&
          typeof v.title === "string" &&
          typeof v.body === "string" &&
          Number.isFinite(v.createdAt),
      )
      .sort((a, b) => b.createdAt - a.createdAt);
    list.replaceChildren(
      ...(rows.length
        ? rows.map((v) =>
            el(
              "article",
              { class: "row" },
              el("div", { class: "micro" }, date(v.createdAt)),
              el("h3", {}, v.title),
              el("p", {}, v.body),
              credit("buffer", "bufferclick"),
            ),
          )
        : [empty("No announcements have been posted yet.")]),
    );
  } catch {
    if (key === epoch)
      list.replaceChildren(
        empty(
          "The bulletin could not be reached.",
          btn("Retry", () => render()),
        ),
      );
  }
}
function manual() {
  view.append(
    pageHead("User guide"),
    el(
      "article",
      { class: "manual" },
      el("h3", {}, "01. What a ROTO file contains"),
      el(
        "p",
        {},
        "ROTO stands for Recompiled Object & Tweak Overlay. A schema 1 package contains a manifest plus PNG, JSON or text files. It does not contain executable plugins.",
      ),
      el("h3", {}, "02. Build a package"),
      el(
        "p",
        {},
        "Start from the included field-clock source folder. Edit roto.json and the files inside overlay/, then open the Windows compiler and select that folder. Save the .roto outside the source folder.",
      ),
      el(
        "div",
        { class: "actions" },
        el(
          "a",
          {
            href: base + "roto-mod-compiler.exe",
            download: "roto-mod-compiler.exe",
            class: "button ghost",
          },
          "Windows compiler",
        ),
        el(
          "a",
          {
            href: base + "roto-mod-instructions.readme",
            download: "roto-mod-instructions.readme",
            class: "under",
          },
          "Author instructions",
        ),
        el(
          "a",
          {
            href: base + "field-clock.roto",
            download: "field-clock.roto",
            class: "under",
          },
          "Example .roto",
        ),
      ),
      el("h3", {}, "03. Arrange the stack"),
      el(
        "p",
        {},
        "Install 1989 on Android, pair your installed Granny: Legacy, then choose “import .roto(s)”. Use the Edit button beside a file to enable, reorder or remove a package. At each path, the first enabled overlay in the list wins.",
      ),
      el(
        "p",
        {},
        "Both Standard and Shizuku modes stage a private local stack. In-game effects require explicit support from the game. Importing a package does not add that support.",
      ),
      el("h3", {}, "04. Submit to the catalogue"),
      el(
        "p",
        {},
        "Use a download URL beginning with https://karnlinks.pages.dev/. Provide your own thumbnail and a GitHub profile for display only. A submission or edit appears in the catalogue after review.",
      ),
      btn("Submit a mod", () => submitDialog(), "button ghost"),
    ),
  );
}
function reviewDialog(row, accept) {
  const d = row.draft,
    f = el(
      "form",
      {},
      !accept
        ? field("reason", "Reason for the creator", {
            kind: "textarea",
            maxlength: 240,
          })
        : null,
      el(
        "button",
        { class: "button primary", type: "submit" },
        accept ? "Approve this revision" : "Reject this revision",
      ),
    );
  modal(
    accept ? "Approve submission?" : "Reject submission?",
    el("p", {}, `${d.title} · @${row.creator} · revision ${row.revision}`),
    formFlow(f, async (data) => {
      await api.call("reviewOverlay", {
        ownerUid: row.ownerUid,
        id: row.id,
        revision: row.revision,
        decision: accept ? "accept" : "reject",
        reason: data.reason ?? "",
      });
      sheet.close();
      render();
    }),
  );
}
function banDialog(row) {
  const f = el(
    "form",
    {},
    el(
      "label",
      { class: "check" },
      el("input", { type: "checkbox", name: "network" }),
      " Also block the most recent verified sign-in IP",
    ),
    el("button", { class: "button primary", type: "submit" }, "Confirm ban"),
  );
  modal(
    "Ban @" + row.creator + "?",
    el(
      "p",
      {},
      "This disables the account and revokes sessions. An IP ban also blocks new registrations and sign-ins at that address, including other people on a shared network. Guest browsing remains public.",
    ),
    formFlow(f, async (data) => {
      await api.call("banCreator", {
        id: row.id,
        ownerUid: row.ownerUid,
        network: data.network === "on",
      });
      sheet.close();
      toast("Ban recorded.");
      render();
    }),
  );
}
function postNotice() {
  const f = el(
    "form",
    {},
    field("title", "Headline", { maxlength: 72 }),
    field("body", "Announcement", { kind: "textarea", maxlength: 1600 }),
    el(
      "button",
      { type: "submit", class: "button primary" },
      "Post announcement",
    ),
  );
  modal(
    "Post to the bulletin",
    formFlow(f, async (data) => {
      await api.call("announce", data);
      sheet.close();
      toast("Announcement posted.");
    }),
  );
}
function submissionRow(row, admin) {
  const d = row.draft,
    controls = el("div", { class: "row-actions" });
  if (admin) {
    if (row.status === "pending")
      controls.append(
        btn("Accept", () => reviewDialog(row, true)),
        btn("Reject", () => reviewDialog(row, false)),
      );
    if (row.ownerUid !== user.uid)
      controls.append(btn("Ban creator…", () => banDialog(row)));
  } else controls.append(btn("Edit submission", () => submitDialog(row)));
  const urls = admin
    ? el(
        "div",
        { class: "row-actions" },
        allowedDownload(d.download)
          ? ext("Review download", d.download)
          : "Invalid download",
        imageURL(d.thumbnail)
          ? ext("View thumbnail", imageURL(d.thumbnail))
          : null,
      )
    : null;
  return el(
    "article",
    { class: "row" },
    el("div", { class: "micro" }, `${row.status} / revision ${row.revision}`),
    el("h3", {}, d.title),
    el("p", {}, d.description),
    validGitHub(d.github) ? credit(row.creator, d.github) : null,
    row.status === "rejected" ? el("p", {}, "Review: " + row.reason) : null,
    urls,
    controls,
  );
}
async function desk(admin, key) {
  view.append(
    pageHead(admin ? "Moderation desk" : "My submissions"),
  );
  if (!user || (admin && !user.admin)) {
    view.append(locked(admin));
    return;
  }
  const tools = el(
    "div",
    { class: "tools" },
    admin
      ? btn("Post announcement", postNotice, "button primary")
      : btn("Submit a mod", () => submitDialog(), "button primary"),
    btn("Refresh", () => render(), "button ghost"),
  );
  const list = el(
    "div",
    { class: "stack desk-list" },
    empty("Reading submissions…"),
  );
  view.append(tools, list);
  try {
    const raw = await (admin ? api.queue() : api.mine());
    if (key !== epoch) return;
    const groups = admin ? Object.entries(raw) : [[user.uid, raw]];
    const rows = groups
      .flatMap(([ownerUid, g]) =>
        Object.entries(g ?? {})
          .filter(([_, v]) => v?.draft && v.ownerUid === ownerUid)
          .map(([id, v]) => ({ ...v, id })),
      )
      .sort(
        (a, b) =>
          Number(b.status === "pending") - Number(a.status === "pending") ||
          b.updatedAt - a.updatedAt,
      );
    list.replaceChildren(
      ...(rows.length
        ? rows.map((v) => submissionRow(v, admin))
        : [empty("No submissions yet.")]),
    );
  } catch (e) {
    if (key === epoch)
      list.replaceChildren(
        empty(
          issue(e),
          btn("Retry", () => render()),
        ),
      );
  }
}
function route() {
  const h = location.hash.slice(1);
  return adminPage
    ? "admin"
    : ["catalog", "bulletin", "manual", "desk"].includes(h)
      ? h
      : "catalog";
}
function render(scroll = false) {
  const current = route(),
    key = ++epoch;
  view.replaceChildren();
  view.className = "board view-enter";
  $("#project-files").hidden = current !== "catalog";
  const title = { catalog: "Downloads", bulletin: "Announcements", manual: "User guide", desk: "My submissions", admin: "Staff access" }[current];
  $("#location").textContent = title;
  document.title = `${title} — 1989 ROTO`;
  for (const a of document.querySelectorAll("[data-nav]")) {
    if (a.dataset.nav === current) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  }
  $("#account span").textContent = user ? "@" + user.handle : "Sign in";
  if (current === "catalog") catalogue(key);
  else if (current === "bulletin") bulletin(key);
  else if (current === "manual") manual();
  else desk(current === "admin", key);
  if (scroll)
    $(".crumb").scrollIntoView({ block: "start" });
}
window.addEventListener("hashchange", () => render(true));
$(".skip").addEventListener("click", (event) => {
  event.preventDefault(); $("#content").focus(); $("#content").scrollIntoView();
});
render();
if (ready) {
  import("./account.js")
    .then(async (module) => {
      api = module;
      await module.connect(
        config,
        (session) => {
          const old = user;
          user = session;
          loadingAuth = false;
          if (old && !user && sheet.open) sheet.close();
          if (["admin", "desk"].includes(route())) render();
          else
            $("#account span").textContent = user
              ? "@" + user.handle
              : "Sign in";
        },
        () => {
          authError = true;
          user = null;
          loadingAuth = false;
          render();
        },
      );
    })
    .catch(() => {
      authError = true;
      loadingAuth = false;
      render();
    });
}
