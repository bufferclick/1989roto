// Capture the unmodified document BEFORE changing runtime state. Never copy the private URL or the form's contents.
const originalHTML = "<!doctype html>\n" + document.documentElement.outerHTML;
const $ = (s) => document.querySelector(s);
const session =
  new URLSearchParams(location.hash.slice(1)).get("session") ?? "";
const connected =
  location.protocol === "http:" &&
  location.hostname === "127.0.0.1" &&
  /^[\w-]{43}$/.test(session);
if (connected) history.replaceState(null, "", location.pathname);
let plan,
  busy = false;
const status = (s) => {
  $("#status").textContent = s;
};
function controls() {
  const off = busy || !connected;
  $("#login").disabled = off;
  $("#review").disabled = off || !$("#zip").files.length;
  $("#publish").disabled = off || !plan?.changed || !$("#agree").checked;
  for (const s of ["#account", "#repo", "#zip", "#agree"]) $(s).disabled = busy;
}
function clear() {
  plan = undefined;
  $("#plan").hidden = true;
  $("#agree").checked = false;
  $("#receipt").hidden = true;
  $("#files").replaceChildren();
  controls();
}
async function run(fn) {
  if (busy) return;
  busy = true;
  controls();
  try {
    await fn();
  } catch (e) {
    clear();
    status(
      e.message ??
        "The publisher did not confirm this operation. Check your repository before retrying.",
    );
  } finally {
    busy = false;
    controls();
  }
}
async function api(path, type, body, extra = {}) {
  const res = await fetch("/api/" + path, {
    method: "POST",
    headers: { "Content-Type": type, "X-1989-Session": session, ...extra },
    body,
    credentials: "omit",
    cache: "no-store",
    redirect: "error",
  });
  const result = await res.json();
  if (!res.ok)
    throw Error(result.error || "GitHub did not confirm the operation.");
  return result;
}
$("#setup").hidden = connected;
$("#mode").textContent = connected ? "Local session" : "Android · v26.4";
for (const s of ["#account", "#repo", "#zip"])
  $(s).addEventListener("input", () => {
    clear();
    status(
      connected
        ? "Ready to review."
        : "Open the publisher from Termux on your phone to connect GitHub.",
    );
  });
$("#agree").onchange = controls;
$("#login").onclick = () =>
  run(async () => {
    clear();
    status(
      "Complete GitHub sign-in in your browser. If GitHub asks for a device code, it is in Termux on your phone.",
    );
    await api("login", "application/json", "{}");
    status("Signed in. Choose Review files to check the destination.");
  });
$("#review").onclick = () =>
  run(async () => {
    clear();
    const f = $("#zip").files[0];
    if (!f || f.size > 32 * 1024 ** 2)
      throw Error("Select a ZIP up to 32 MiB.");
    const account = $("#account").value.trim(),
      repo = $("#repo").value.trim();
    if (
      !["bufferclick", "bufferclick@github.com"].includes(
        account.toLowerCase(),
      ) ||
      repo.replace(/\/$/, "") !== "https://github.com/bufferclick/1989roto"
    )
      throw Error(
        "Expected bufferclick@github.com and https://github.com/bufferclick/1989roto.",
      );
    status("Inspecting the archive and comparing it with GitHub…");
    plan = await api("review", "application/zip", f, {
      "X-1989-Account": account,
      "X-1989-Repo": repo,
    });
    $("#digest").textContent =
      `${plan.repository} / ${plan.branch}\nReviewed commit: ${plan.base}\nZIP SHA-256: ${plan.sha256}`;
    $("#summary").textContent =
      `${plan.files.length} files reviewed · ${plan.changed} changes`;
    for (const f of plan.files) {
      const li = document.createElement("li");
      li.textContent = `${f.action.toUpperCase()} — ${f.path} (${f.size.toLocaleString()} bytes)`;
      $("#files").append(li);
    }
    $("#plan").hidden = false;
    status(
      plan.changed
        ? "Ready. Confirm the reviewed changes to publish."
        : "Everything in this ZIP is already present at the same paths. No commit needed.",
    );
  });
$("#publish").onclick = () =>
  run(async () => {
    const id = plan?.id;
    if (!id || !$("#agree").checked) return;
    plan = undefined;
    $("#agree").checked = false;
    status("Sending one commit to GitHub…");
    const r = await api(
      "publish",
      "application/json",
      JSON.stringify({ id, confirm: true }),
    );
    clear();
    if (!/^[a-f0-9]{40}$/.test(r.commit))
      throw Error("No valid commit receipt. Check GitHub before retrying.");
    $("#receipt").href =
      "https://github.com/bufferclick/1989roto/commit/" + r.commit;
    $("#receipt").hidden = false;
    status(
      !r.created
        ? "No change needed."
        : r.verified
          ? `Published and verified ${r.count} changed file(s) on GitHub. Commit ${r.commit.slice(0, 12)}.`
          : `GitHub created commit ${r.commit.slice(0, 12)}, but the read-back could not be verified. Inspect the commit; do not publish again blindly.`,
    );
  });
controls();

$("#source").value = originalHTML;
$("#copy").onclick = async () => {
  try {
    await navigator.clipboard.writeText(originalHTML);
    $("#copy-result").textContent = "  Copied.";
  } catch {
    $("#source").focus();
    $("#source").select();
    $("#copy-result").textContent = "  HTML selected. Choose Copy.";
  }
};
