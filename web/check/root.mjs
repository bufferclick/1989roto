import assert from "node:assert/strict";
import { readFile, stat } from "node:fs/promises";
import { dirname, resolve, sep } from "node:path";

// Pages has no SPA rewrite step. Check the actual published HTML at both entry points.
export async function verifyRoot(dir) {
  const root = resolve(dir);
  for (const entry of ["index.html", "admin/index.html", "downloads.html"]) {
    const path = resolve(root, entry), html = await readFile(path, "utf8");
    assert.match(html, /<!doctype html>/i);
    assert.doesNotMatch(html, /\$(?:BASE|ROUTE|PROJECT_HIDDEN|LOCATION|VIEW_TITLE|FALLBACK)\b/);
    for (const [, raw] of html.matchAll(/(?:src|href)="([^"]+)"/g)) {
      if (/^https:\/\//.test(raw) || raw.startsWith("#")) continue;
      const ref = raw.split("#")[0];
      assert(!ref.startsWith("/"), `Unexpected host-root dependency: ${entry} ${ref}`);
      const file = resolve(dirname(path), ref, ...(ref.endsWith("/") ? ["index.html"] : []));
      assert(file.startsWith(root + sep) && (await stat(file)).isFile(), `Missing site file: ${entry} ${ref}`);
    }
  }
  const app = await readFile(resolve(root, "app.js"), "utf8");
  for (const [, chunk] of app.matchAll(/(?:import\(|from\s*)"(\.\/assets\/[\w-]+\.js)"/g)) assert((await stat(resolve(root,chunk))).isFile());
}
