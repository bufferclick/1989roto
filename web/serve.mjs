// Preview the Pages layout itself. Never serve operator sources, dotfiles or the local publisher API.
import http from "node:http";
import path from "node:path";
import { readFile, realpath } from "node:fs/promises";
import { fileURLToPath } from "node:url";
const root = await realpath(fileURLToPath(new URL("../", import.meta.url)));
const names = new Set(["index.html", "admin/index.html", "downloads.html", "publisher.html", "app.js", "archive.css", "public-config.js", "field-clock.roto", "roto-mod-instructions.readme", "roto-mod-compiler.exe"]);
const mime = { ".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".roto": "application/octet-stream", ".readme": "text/plain; charset=utf-8", ".exe": "application/octet-stream" };
http.createServer(async (req, res) => {
  try {
    if (!["GET", "HEAD"].includes(req.method)) return res.writeHead(405).end();
    const url = new URL(req.url, "http://preview.invalid");
    if (url.pathname === "/admin") return res.writeHead(308, {Location: "/admin/" + url.search}).end();
    const name = url.pathname === "/" ? "index.html" : url.pathname === "/admin/" ? "admin/index.html" : decodeURIComponent(url.pathname.slice(1));
    if (!names.has(name) && !/^assets\/(?:account|chunk)-[\w-]+\.js$/.test(name) && !/^art\/(?:sigil\.svg|1989-transparent\.(?:png|svg))$/.test(name)) throw Error();
    const file = await realpath(path.resolve(root, name));
    if (!file.startsWith(root + path.sep)) throw Error();
    const data = await readFile(file);
    res.writeHead(200, {"Content-Type": mime[path.extname(file)], "Content-Length": data.length,
      "Referrer-Policy": "no-referrer", "X-Content-Type-Options": "nosniff"}).end(req.method === "GET" ? data : undefined);
  } catch { res.writeHead(404).end("Not found"); }
}).listen(Number(process.env.PORT || 4173), "0.0.0.0", () => console.log("Serving 1989 ROTO from the repository root"));
