package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Recording GitHub boundary: test the publishing workflow without writing to a real user's branch.
type recording struct {
	h                 head
	files             map[string]treeEntry
	commits, logins   int
	deny, breakVerify bool
}

func fixture() *recording {
	return &recording{h: head{strings.Repeat("1", 40), strings.Repeat("2", 40)}, files: map[string]treeEntry{"keep.txt": {"keep.txt", "blob", "100644", blobID([]byte("keep"))}, "README.md": {"README.md", "blob", "100644", blobID([]byte("before"))}, "CNAME": {"CNAME", "blob", "100644", blobID([]byte("1989.ro.to"))}}}
}
func (f *recording) Head(context.Context) (head, error) {
	if f.deny {
		return head{}, errors.New("GitHub denied access")
	}
	return f.h, nil
}
func (f *recording) Tree(_ context.Context, t string) ([]treeEntry, error) {
	if t != f.h.Tree || f.breakVerify && f.commits > 0 {
		return nil, errors.New("no tree")
	}
	r := []treeEntry{}
	for _, v := range f.files {
		r = append(r, v)
	}
	return r, nil
}
func (f *recording) Commit(_ context.Context, b string, items []item) (head, error) {
	if b != f.h.Commit {
		return head{}, errors.New("branch changed")
	}
	f.commits++
	for _, v := range items {
		if v.Action != "unchanged" {
			f.files[v.Path] = treeEntry{v.Path, "blob", "100644", blobID(v.data)}
		}
	}
	f.h = head{strings.Repeat("3", 40), strings.Repeat("4", 40)}
	return f.h, nil
}
func (f *recording) Login(context.Context) error { f.logins++; return nil }
func archiveBytes(t *testing.T, entries []part) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range entries {
		w, e := z.Create(p.name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(p.data); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}

type part struct {
	name string
	data []byte
}

func image(t *testing.T) []byte {
	return archiveBytes(t, []part{{"README.md", []byte("new")}, {"CNAME", []byte("1989.ro.to")}, {"assets/thing.bin", []byte{0, 1, 255, 14}}, {".nojekyll", nil}})
}
func post(p *publisher, path string, b []byte, over map[string]string) (int, map[string]any) {
	req := httptest.NewRequest("POST", p.origin+path, bytes.NewReader(b))
	req.Header.Set("Origin", p.origin)
	req.Header.Set("X-1989-Session", p.session)
	req.Header.Set("Content-Type", "application/json")
	if path == "/api/review" {
		req.Header.Set("Content-Type", "application/zip")
		req.Header.Set("X-1989-Account", "bufferclick@github.com")
		req.Header.Set("X-1989-Repo", repoURL)
	}
	for k, v := range over {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, req)
	var res map[string]any
	json.NewDecoder(w.Result().Body).Decode(&res)
	return w.Code, res
}
func reviewed(t *testing.T, p *publisher, zip []byte) map[string]any {
	t.Helper()
	s, r := post(p, "/api/review", zip, nil)
	if s != 200 {
		t.Fatalf("review: %d %v", s, r)
	}
	return r
}
func confirm(t *testing.T, id any) []byte {
	t.Helper()
	b, e := json.Marshal(map[string]any{"id": id, "confirm": true})
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestPublishReviewReceiptAndReplay(t *testing.T) {
	g := fixture()
	p := newPublisher("127.0.0.1:19089", g, page)
	r := reviewed(t, p, image(t))
	if r["changed"] != float64(3) || g.commits != 0 {
		t.Fatal("incorrect plan")
	}
	data := confirm(t, r["id"])
	s, v := post(p, "/api/publish", data, nil)
	if s != 200 || v["verified"] != true || v["created"] != true || g.commits != 1 || g.files["keep.txt"].SHA != blobID([]byte("keep")) {
		t.Fatal(s, v)
	}
	if s, _ = post(p, "/api/publish", data, nil); s != 409 || g.commits != 1 {
		t.Fatal("replayed plan")
	}
	r = reviewed(t, p, image(t))
	if r["changed"] != float64(0) {
		t.Fatal("not idempotent")
	}
	s, v = post(p, "/api/publish", confirm(t, r["id"]), nil)
	if s != 200 || v["created"] != false || g.commits != 1 {
		t.Fatal(v)
	}
}
func TestStaleReviewAndVerificationFailure(t *testing.T) {
	g := fixture()
	p := newPublisher("127.0.0.1:19089", g, page)
	r := reviewed(t, p, image(t))
	g.h.Commit = strings.Repeat("5", 40)
	s, _ := post(p, "/api/publish", confirm(t, r["id"]), nil)
	if s != 409 || g.commits != 0 {
		t.Fatal("stale write")
	}
	r = reviewed(t, p, image(t))
	g.breakVerify = true
	s, v := post(p, "/api/publish", confirm(t, r["id"]), nil)
	if s != 200 || v["created"] != true || v["verified"] != false {
		t.Fatal(v)
	}
}
func TestAccountRepoAndSessionGuards(t *testing.T) {
	g := fixture()
	p := newPublisher("127.0.0.1:19089", g, page)
	for key, val := range map[string]string{"X-1989-Repo": "https://github.com/other/repo", "X-1989-Account": "someone-else", "Origin": "https://elsewhere.invalid", "X-1989-Session": ""} {
		s, _ := post(p, "/api/review", image(t), map[string]string{key: val})
		if s < 400 || p.pending != nil || g.commits != 0 {
			t.Fatal(key)
		}
	}
	g.deny = true
	s, _ := post(p, "/api/review", image(t), nil)
	if s != 409 || p.pending != nil {
		t.Fatal("accepted forbidden write")
	}
	if s, _ = post(p, "/api/login", nil, map[string]string{"Origin": "null"}); s != 403 || g.logins != 0 {
		t.Fatal("unauthorized login")
	}
}
func TestRejectsUnpublishableArchives(t *testing.T) {
	for _, path := range []string{"../out", ".git/config", "C:/bad", "dir\\file", "dir/NUL.txt", ".github/workflows/deploy.yml", ".env", "private.key"} {
		if _, e := unpack(archiveBytes(t, []part{{path, []byte("X")}})); e == nil {
			t.Fatal(path)
		}
	}
	for _, items := range [][]part{{{"a", nil}, {"a/b.txt", nil}}, {{"Clock.html", nil}, {"clock.html", nil}}, {{"CNAME", []byte("different.example")}}} {
		if _, e := unpack(archiveBytes(t, items)); e == nil {
			t.Fatal("accepted conflicting archive")
		}
	}
}
func TestProtectExistingDirectoryAndLinks(t *testing.T) {
	rows := []item{{Path: "parent/file.txt"}}
	if e := labelChanges(rows, []treeEntry{{"parent", "blob", "120000", ""}}); e == nil {
		t.Fatal("followed repository link")
	}
	if e := labelChanges([]item{{Path: "parent"}}, []treeEntry{{"parent", "tree", "040000", ""}}); e == nil {
		t.Fatal("replaced directory")
	}
}
func TestReleaseZIPIfSupplied(t *testing.T) {
	path := os.Getenv("ROTO_TEST_RELEASE_ZIP")
	if path == "" {
		t.Skip("optional real-package check")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, maxZIP+1))
	if e != nil {
		t.Fatal(e)
	}
	g := fixture()
	p := newPublisher("127.0.0.1:19089", g, page)
	r := reviewed(t, p, b)
	s, v := post(p, "/api/publish", confirm(t, r["id"]), nil)
	if s != 200 || v["verified"] != true || !validOID.MatchString(g.files["roto-mod-compiler.exe"].SHA) || g.files["index.html"].Path != "index.html" {
		t.Fatal(s, v)
	}
	t.Logf("release ZIP: %d reviewed paths, complete verified commit on test remote", len(r["files"].([]any)))
}

func TestGitHubMutationCarriesOnlyChangedExactBytes(t *testing.T) {
	base := strings.Repeat("1", 40)
	body := []byte{0, 1, 255, 0, 15}
	sent := 0
	graph := func(ctx context.Context, q string, vars any, out any) error {
		sent++
		if !strings.Contains(q, "createCommitOnBranch(input:$input)") {
			t.Fatal("not a publishing mutation")
		}
		b, _ := json.Marshal(vars)
		var r struct {
			Input struct {
				Branch          struct{ RepositoryNameWithOwner, BranchName string }
				ExpectedHeadOid string
				FileChanges     struct {
					Additions []struct{ Path, Contents string }
					Deletions []any
				}
			}
		}
		if e := json.Unmarshal(b, &r); e != nil {
			return e
		}
		i := r.Input
		if i.Branch.RepositoryNameWithOwner != repo || i.Branch.BranchName != branch || i.ExpectedHeadOid != base || len(i.FileChanges.Additions) != 1 || i.FileChanges.Deletions != nil {
			t.Fatal("incorrect GitHub commit input")
		}
		a := i.FileChanges.Additions[0]
		raw, e := base64.StdEncoding.DecodeString(a.Contents)
		if e != nil || !bytes.Equal(raw, body) || a.Path != "nested/data.bin" {
			t.Fatal("binary content or root path not preserved")
		}
		return json.Unmarshal([]byte(`{"createCommitOnBranch":{"commit":{"oid":"`+strings.Repeat("2", 40)+`","tree":{"oid":"`+strings.Repeat("3", 40)+`"}}}}`), out)
	}
	h, e := createCommit(context.Background(), graph, base, []item{{Path: "nested/data.bin", Action: "add", data: body}, {Path: "CNAME", Action: "unchanged"}})
	if e != nil || sent != 1 || h.Tree != strings.Repeat("3", 40) {
		t.Fatal(h, e)
	}
}
