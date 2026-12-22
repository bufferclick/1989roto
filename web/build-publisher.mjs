import { build } from "esbuild";
import { readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
process.chdir(fileURLToPath(new URL("..", import.meta.url)));
const mark = await readFile("web/public/art/1989-transparent.svg", "utf8");
const style = await readFile("web/public/archive.css", "utf8");
const skin = (template) => template.replace("/* FORUM_CSS */", () => style).replace(
  "<!-- EXISTING_MARK -->",
  () => mark.trim(),
);
const src = skin(await readFile("publisher/template.html", "utf8"));
await writeFile("web/public/downloads.html", skin(await readFile("web/downloads.template.html", "utf8")));
const { outputFiles } = await build({
  absWorkingDir: process.cwd(),
  entryPoints: ["publisher/app.mjs"],
  bundle: true,
  minify: false,
  write: false,
  target: "es2022",
  format: "esm",
});
const page = src.replace("/* INLINE_PUBLISHER */", () =>
  outputFiles[0].text.replace(/<\/script/gi, "<\\/script"),
);
await Promise.all(
  ["publisher.html", "publisher/local/publisher.html"].map((name) =>
    writeFile(name, page),
  ),
);
