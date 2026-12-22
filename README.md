# 1989 ROTO

The catalogue, publisher and mod compiler for **1989 by Buffer**. ROTO means **Recompiled Object & Tweak Overlay**. The Android app is a [separate download](https://github.com/bufferclick/1989/releases/latest).

| I want to… | Use |
| --- | --- |
| Browse and search | [1989 Mods](https://1989.ro.to/) after the site root is published. Guests do not need an account. |
| Make a `.roto` | Run **`roto-mod-compiler.exe`** (Windows x64); choose a source folder, then a new output file. See **[roto-mod-instructions.readme](roto-mod-instructions.readme)**. |
| Try the format | `examples/field-clock/` and `field-clock.roto` show how the data fits together. They do not claim to add a timer to the stock game. |
| Upload the site ZIP | Use the **Android mobile publisher**, as described below. No staging folder or manual git commit. |
| Enable creator and staff accounts | Follow **[Firebase setup](ops/FIREBASE.md)**. Publish the database rules first. |

## File archive

`index.html` is at the repository root. The site opens as a compact, early-2010s download board: tools from Buffer have permanent links, while community entries are loaded separately from the moderated catalogue. A connection error is not presented as an empty database. [See the rendered homepage](docs/downloads.png) with the community service offline.

## ZIP → GitHub from Android

Sign in to GitHub with access to `bufferclick/1989`, then open the [V26.4 files release](https://github.com/bufferclick/1989/releases/tag/roto-v26.4). Save **`1989roto-26.4.zip`** to Downloads. Keep it zipped when selecting it in the publisher. No preview server is needed.

1. Save `1989-publisher-android-arm64.zip` as well. Follow **[START-HERE.txt](publisher/START-HERE.txt)** to run its ARM64 helper in Termux on your phone. No Windows executable, PC, root or Shizuku is required. GitHub CLI (`gh`) must be installed in Termux.
2. The helper opens `publisher.html` in your phone browser. The complete, readable HTML source is also provided as a file and via **View and copy this HTML code**. Account and destination are prefilled with `bufferclick@github.com` and `https://github.com/bufferclick/1989roto`.
3. If needed choose **Sign in with GitHub** and finish GitHub's own web login. The page does not collect a PAT, password or device code. Select the site ZIP using Android Files, choose **Review files**, confirm the paths and SHA-256, then **Publish to GitHub**. Only changed files are added or replaced in one commit on `main`; other paths are not deleted. The receipt links to the commit and reports whether all reviewed blobs matched when read back.
4. Stop the helper in Termux after use. Branch protection is respected and a changed branch requires a new review. If the network response is uncertain, check repository history rather than forcing another write. A commit does not deploy Firebase.

Outside the private phone-local session, the same HTML is a source/download page, not an authenticated publisher. The helper binds to loopback only, checks the origin and session, and validates the ZIP in memory. No archive content is executed. Limits: 250 files, 16 MiB each, 32 MiB total. Links, sensitive dotfiles and unsafe paths are rejected. Only publish trusted content.

## Bring the catalogue online

GitHub Pages should serve **main / (root)** with `CNAME` set to `1989.ro.to`. Verify DNS, the certificate and **Enforce HTTPS** in Pages settings. No Pages change or Firebase deployment happens merely by downloading this package. Only public records appear in the catalogue. It distinguishes an empty database from a network failure and never fabricates approved mods. The visual design is in the menus, type and controls; there are no scenic backgrounds or generated illustrations.

Firebase Auth owns username/password credentials; RTDB stores non-secret profiles, submissions and moderated listings. Sessions persist locally. The GitHub profile on a submission supplies the avatar only. Download URLs must start with `https://karnlinks.pages.dev/`. A creator can edit their own submission; it goes back into review without replacing the last approved version. At `/admin/`, the operator-provisioned Buffer account with its server-issued role can accept, reject, ban and post announcements. IP restrictions require deployed Identity Platform hooks; they cannot identify someone forever across changing addresses. Without configured Firebase services, guest browsing is independent and accounts remain unavailable.

## Source and builds

- `index.html`: the served homepage, directly at the repository root (not in a `root/` folder). `admin/index.html` and the static assets use relative links. `web/` holds the editable source, build and tests. `web/public/public-config.js` is **public configuration only**.
- `functions/`, `database.rules.json`, `firebase.json`: server-side authorization, moderation, announcements and bans; see [deployment and testing](ops/FIREBASE.md).
- `compiler/`: Go compiler and native Windows dialogs. `tools/compiler.py` is the Python reference encoder.
- `publisher/`: HTML, JavaScript and the local GitHub publisher. `publisher/START-HERE.txt` has operator instructions.
- `ops/pack.py`: allowlisted root ZIP and publisher kit packaging. Never package private keys or a service account.

With Node 22, Go 1.25.5 and Python 3.10+:

```sh
npm ci --prefix functions && npm test --prefix functions
npm ci --prefix web && npm test --prefix web
npm run build --prefix web
npm run serve --prefix web
```

The build checks both the repository root and `web/dist`, including local links from `/admin/`. The preview serves only the public files from the repository root on port 4173. The front page lists actual project downloads separately from moderated community files. Configure `web/public/public-config.js` before rebuilding, since the public root copy is a generated frontend file. With the preview running and `CHROME_BIN` set to a local Chromium executable, `npm run check:browser --prefix web` tests navigation, the guest gate, download bytes and layout from 320 to 1280 px. The browser test injects sample records only for interaction checks, not into the site. Run `go test ./...` in `compiler/` and `publisher/local/`. The compiler rebuild flags are in the author manual. To rebuild the publisher HTML run `node web/build-publisher.mjs`; it also updates the HTML embedded by the launcher. In `publisher/local/`, build the Android helper with `CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o ../../1989-publisher .`. On a different supported architecture, build the same source on-device in Termux. Do not expose this credentialed service on the network.

Run `python ops/pack.py PATH-TO-COMPILER.exe PATH-TO-SAMPLE.roto PATH-TO-ANDROID-HELPER OUTPUT-DIRECTORY` to assemble the site archive and phone kit. `SHA256SUMS.txt` covers the downloadable files. No Electron or Windows launcher is needed for publishing.

**Editions:** 26.1 is the first release of 2026; the next editions are 26.2, 26.3, 26.4, and so on. The first release in 2027 is 27.1. The independent ROTO archive schema is currently 1 and carries data only. A game must consume that data for it to affect gameplay.
