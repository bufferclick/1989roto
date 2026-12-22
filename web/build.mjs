import { build } from "esbuild";
import { cp, readFile, writeFile, mkdir, rm, readdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { verifyRoot } from "./check/root.mjs";

// web/ holds editable source. Both web/dist/ and the repository root are directly serveable.
process.chdir(fileURLToPath(new URL(".", import.meta.url)));
await rm("dist", { recursive: true, force: true });
await mkdir("dist/admin", { recursive: true });
await cp("public", "dist", { recursive: true });
const template = await readFile("page.html", "utf8");
for (const [file, base, admin] of [["index.html", "./", false], ["admin/index.html", "../", true]]) {
  const page = template.replaceAll("$BASE", base).replaceAll("$ROUTE", admin ? "admin" : "home")
    .replaceAll("$PROJECT_HIDDEN", admin ? "hidden" : "").replaceAll("$LOCATION", admin ? "Staff access" : "Downloads")
    .replaceAll("$VIEW_TITLE", admin ? "Moderation desk" : "Mod catalogue")
    .replaceAll("$FALLBACK", admin ? "Staff access requires JavaScript and the Buffer account." : "Community listings require JavaScript and a network connection. The project files above work independently.");
  await writeFile(`dist/${file}`, page);
}
await build({absWorkingDir: process.cwd(), entryPoints: ["src/app.js"], outdir: "dist", bundle: true,
  format: "esm", splitting: true, minify: true, target: "es2022", chunkNames: "assets/[name]-[hash]", legalComments: "eof"});
await writeFile("dist/.nojekyll", "");
await writeFile("dist/CNAME", "1989.ro.to\n");
for (const file of ["roto-mod-compiler.exe", "roto-mod-instructions.readme", "field-clock.roto", "publisher.html"]) {
  await cp(`../${file}`, `dist/${file}`);
}
// Copy only frontend output, not the workspace or installed packages. Never delete unrelated paths.
for (const dir of ["admin", "art", "assets"]) await mkdir(`../${dir}`, {recursive: true});
const files = ["app.js", "archive.css", "public-config.js", "downloads.html", ".nojekyll", "CNAME", "admin/index.html"];
for (const dir of ["art", "assets"]) {
  for (const f of await readdir(`dist/${dir}`, {withFileTypes: true})) if (f.isFile()) files.push(`${dir}/${f.name}`);
}
for (const path of [...files, "index.html"]) await cp(`dist/${path}`, `../${path}`);
for (const root of ["dist", ".."]) await verifyRoot(root);
console.log("Verified index.html, /admin/, local resources and project downloads in both site roots.");
