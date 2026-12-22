// A ROTO archive is declarative data. This compiler never loads game code or plugins.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const maxFile = 4 << 20
const maxTotal = 16 << 20
const seg = `[a-z0-9][a-z0-9_-]{0,47}`

var overlayPath = regexp.MustCompile(`^overlay/(` + seg + `/){0,5}` + seg + `\.(png|json|txt)$`)
var packageID = regexp.MustCompile(`^[a-z][a-z0-9]*([.-][a-z0-9]+){1,6}$`)
var versionID = regexp.MustCompile(`^[0-9]{1,4}(\.[0-9]{1,4}){1,2}$`)

type fileRow struct {
	Path   string `json:"path"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type manifest struct {
	Schema  int       `json:"schema"`
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Creator string    `json:"creator"`
	Version string    `json:"version"`
	Target  string    `json:"target"`
	Files   []fileRow `json:"files"`
}
type part struct {
	path string
	data []byte
}

func bounded(root *os.Root, path string, max int) ([]byte, error) {
	f, err := root.Open(filepath.FromSlash(path))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > int64(max) {
		return nil, fmt.Errorf("invalid file or byte count: %s", path)
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > max {
		return nil, fmt.Errorf("empty or oversized file: %s", path)
	}
	return b, nil
}
func author(b []byte) (manifest, error) {
	var fields map[string]string
	var m manifest
	if !utf8.Valid(b) || json.Unmarshal(b, &fields) != nil || len(fields) != 5 {
		return m, errors.New("roto.json must contain exactly five string fields")
	}
	for _, key := range []string{"id", "title", "creator", "version", "target"} {
		s := fields[key]
		if s == "" || len(s) > 96 || s != strings.TrimSpace(s) || strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) != -1 {
			return m, fmt.Errorf("invalid %s in roto.json", key)
		}
	}
	m = manifest{Schema: 1, ID: fields["id"], Title: fields["title"], Creator: fields["creator"], Version: fields["version"], Target: fields["target"]}
	if len(m.ID) > 64 || !packageID.MatchString(m.ID) || !versionID.MatchString(m.Version) || m.Target != "granny-legacy-android" {
		return m, errors.New("invalid id, version or target; see roto-mod-instructions.readme")
	}
	return m, nil
}
func collect(source string) (manifest, []part, error) {
	var m manifest
	st, err := os.Lstat(source)
	if err != nil {
		return m, nil, err
	}
	if !st.IsDir() || isLink(st) {
		return m, nil, errors.New("choose a real source directory")
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return m, nil, err
	}
	defer root.Close()
	for _, name := range []string{"roto.json", "overlay"} {
		i, err := root.Lstat(name)
		if err != nil {
			return m, nil, err
		}
		if isLink(i) || ((name == "overlay") != i.IsDir()) {
			return m, nil, fmt.Errorf("invalid %s", name)
		}
	}
	b, err := bounded(root, "roto.json", 8192)
	if err != nil {
		return m, nil, err
	}
	m, err = author(b)
	if err != nil {
		return m, nil, err
	}
	var parts []part
	total := 0
	visited := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		visited++
		if visited > 512 {
			return errors.New("too many source entries")
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if isLink(info) {
			return fmt.Errorf("links and reparse points are not allowed: %s", path)
		}
		if e.IsDir() {
			if path != "." && path != "overlay" && !strings.HasPrefix(path, "overlay/") {
				return fmt.Errorf("unexpected folder: %s", path)
			}
			return nil
		}
		if path == "roto.json" {
			return nil
		}
		if !info.Mode().IsRegular() || !overlayPath.MatchString(path) || len(parts) >= 64 {
			return fmt.Errorf("unsupported file, path or file count: %s", path)
		}
		data, err := bounded(root, path, maxFile)
		if err != nil {
			return err
		}
		total += len(data)
		if total > maxTotal {
			return errors.New("overlay data exceeds 16 MiB")
		}
		switch filepath.Ext(path) {
		case ".png":
			if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
				return fmt.Errorf("invalid PNG header: %s", path)
			}
		case ".txt":
			if !utf8.Valid(data) {
				return fmt.Errorf("not UTF-8: %s", path)
			}
		case ".json":
			s := bytes.TrimSpace(data)
			if !utf8.Valid(data) || !json.Valid(data) || len(s) == 0 || (s[0] != '{' && s[0] != '[') {
				return fmt.Errorf("expected UTF-8 JSON object or array: %s", path)
			}
		}
		parts = append(parts, part{path, data})
		return nil
	})
	if err != nil {
		return m, nil, err
	}
	if len(parts) == 0 {
		return m, nil, errors.New("overlay/ has no payload files")
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].path < parts[j].path })
	for _, p := range parts {
		hash := sha256.Sum256(p.data)
		m.Files = append(m.Files, fileRow{p.path, len(p.data), hex.EncodeToString(hash[:])})
	}
	return m, parts, nil
}
func writeArchive(w io.Writer, m manifest, parts []part) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, p := range append([]part{{"manifest.json", b}}, parts...) {
		h := &zip.FileHeader{Name: p.path, Method: zip.Deflate, Modified: time.Date(1989, 1, 1, 0, 0, 0, 0, time.UTC)}
		h.SetMode(0644)
		entry, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err = entry.Write(p.data); err != nil {
			return err
		}
	}
	return z.Close()
}
func compile(source, output string) (int, error) {
	source, err := filepath.Abs(source)
	if err != nil {
		return 0, err
	}
	out, err := filepath.Abs(output)
	if err != nil {
		return 0, err
	}
	if filepath.Ext(out) != ".roto" {
		return 0, errors.New("output must end in .roto")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(out))
	if err != nil {
		return 0, err
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return 0, err
	}
	rel, err := filepath.Rel(resolved, filepath.Join(parent, filepath.Base(out)))
	if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return 0, errors.New("save outside the source folder")
	}
	m, parts, err := collect(source)
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return 0, fmt.Errorf("choose a new output file: %w", err)
	}
	err = writeArchive(f, m, parts)
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		os.Remove(out)
		return 0, err
	}
	return len(parts), nil
}
