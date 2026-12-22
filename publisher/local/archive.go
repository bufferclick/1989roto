package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha1" // GitHub's SHA-1 Git blob identifier for comparing unchanged files; the ZIP checksum is SHA-256.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

const maxZIP = 32 << 20
const maxFile = 16 << 20
const maxData = 32 << 20
const maxFiles = 250

var component = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9 _.-]{0,119}$`)
var device = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)
var allowedDot = map[string]bool{".firebaserc": true, ".gitignore": true, ".nojekyll": true}

const publisherDomain = "1989.ro.to"

type item struct {
	Path   string `json:"path"`
	Size   int    `json:"size"`
	Action string `json:"action"`
	data   []byte
	oid    string
}
type archive struct {
	items  []item
	digest string
	total  int
}

func safePath(s string) bool {
	if len(s) == 0 || len(s) > 240 {
		return false
	}
	if allowedDot[s] {
		return true
	}
	parts := strings.Split(s, "/")
	if len(parts) > 12 {
		return false
	}
	for _, p := range parts {
		l := strings.ToLower(p)
		if !component.MatchString(p) || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || device.MatchString(p) || strings.HasSuffix(l, ".pem") || strings.HasSuffix(l, ".p12") || strings.HasSuffix(l, ".keystore") || strings.HasSuffix(l, ".key") || strings.HasPrefix(l, "id_rsa") || strings.Contains(l, "service-account") {
			return false
		}
	}
	return true
}
func blobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}
func unpack(b []byte) (archive, error) {
	bad := func(s string) (archive, error) { return archive{}, errors.New(s) }
	if len(b) > maxZIP || len(b) < 22 {
		return bad("Choose a ZIP of at most 32 MiB.")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return bad("Not a readable ZIP.")
	}
	if len(z.File) > 512 {
		return bad("Too many ZIP entries.")
	}
	type node struct {
		name string
		file bool
	}
	seen := map[string]node{}
	a := archive{digest: fmt.Sprintf("%x", sha256.Sum256(b))}
	for _, f := range z.File {
		dir := f.FileInfo().IsDir()
		name := f.Name
		if dir {
			name = strings.TrimSuffix(name, "/")
		}
		if !safePath(name) {
			return bad("Unsupported path: " + name)
		}
		if f.Flags&1 != 0 || (!dir && !f.Mode().IsRegular()) || (!dir && f.Method != zip.Store && f.Method != zip.Deflate) {
			return bad("Encrypted, linked or unsupported entry: " + name)
		}
		parts := strings.Split(name, "/")
		for i := range parts {
			p := strings.Join(parts[:i+1], "/")
			k := strings.ToLower(p)
			file := i == len(parts)-1 && !dir
			if old, ok := seen[k]; ok && (old.file || file || old.name != p) {
				return bad("Duplicate or conflicting archive path: " + p)
			}
			seen[k] = node{p, file}
		}
		if dir {
			if f.UncompressedSize64 != 0 {
				return bad("Invalid ZIP directory.")
			}
			continue
		}
		if len(a.items) >= maxFiles || f.UncompressedSize64 > maxFile || uint64(a.total)+f.UncompressedSize64 > maxData {
			return bad("Limit: 250 files, 16 MiB per file, 32 MiB unpacked.")
		}
		r, err := f.Open()
		if err != nil {
			return bad("Unreadable entry: " + name)
		}
		data, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		r.Close()
		if err != nil || uint64(len(data)) != f.UncompressedSize64 {
			return bad("Size or CRC check failed: " + name)
		}
		if name == "CNAME" && strings.TrimSpace(string(data)) != publisherDomain {
			return bad("The companion CNAME must remain 1989.ro.to.")
		}
		a.total += len(data)
		a.items = append(a.items, item{Path: name, Size: len(data), data: data, oid: blobID(data)})
	}
	if len(a.items) == 0 {
		return bad("There are no files to publish.")
	}
	sort.Slice(a.items, func(i, j int) bool { return a.items[i].Path < a.items[j].Path })
	return a, nil
}
