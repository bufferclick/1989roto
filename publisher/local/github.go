package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// This operator tool is intentionally limited to one repository, branch and account.
const repo = "bufferclick/1989roto"
const repoURL = "https://github.com/" + repo
const branch = "main"

var validOID = regexp.MustCompile(`^[0-9a-f]{40}$`)

type head struct{ Commit, Tree string }
type treeEntry struct{ Path, Type, Mode, SHA string }
type github interface {
	Head(context.Context) (head, error)
	Tree(context.Context, string) ([]treeEntry, error)
	Commit(context.Context, string, []item) (head, error)
	Login(context.Context) error
}
type cli struct{ bin string }

func (g cli) invoke(ctx context.Context, args []string, body []byte, out any) error {
	if g.bin == "" {
		return errors.New("Install GitHub CLI (gh) and restart this publisher.")
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.bin, args...)
	cmd.Stdin = bytes.NewReader(body)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_DEBUG=", "GH_PAGER=")
	var errout bytes.Buffer
	cmd.Stderr = &errout
	// Do not expose raw CLI output, headers, credentials or payloads to the UI.
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("Could not run GitHub CLI.")
	}
	if err = cmd.Start(); err != nil {
		return errors.New("Could not start GitHub CLI.")
	}
	b, readErr := io.ReadAll(io.LimitReader(pipe, 8<<20))
	if len(b) >= 8<<20 {
		cmd.Process.Kill()
	}
	err = cmd.Wait()
	if readErr != nil || len(b) >= 8<<20 {
		return errors.New("GitHub's response exceeded the publisher limit.")
	}
	if err != nil {
		s := strings.ToLower(errout.String())
		switch {
		case strings.Contains(s, "auth login") || strings.Contains(s, "http 401") || strings.Contains(s, "bad credentials"):
			return errors.New("Not signed in to github.com. Use Sign in with GitHub, then review again.")
		case strings.Contains(s, "403") || strings.Contains(s, "resource not accessible"):
			return errors.New("GitHub denied access. Use the bufferclick account with write access to 1989roto.")
		case strings.Contains(s, "expectedheadoid") || strings.Contains(s, "head oid"):
			return errors.New("The branch changed. Review the current files and try again.")
		case strings.Contains(s, "protected") || strings.Contains(s, "repository rule"):
			return errors.New("GitHub branch protection rejected the commit. No protection is bypassed.")
		default:
			return errors.New("GitHub CLI did not confirm the operation. Check sign-in, connectivity and repository history before retrying.")
		}
	}
	if err = json.Unmarshal(b, out); err != nil {
		return errors.New("Unexpected GitHub response.")
	}
	return nil
}
func (g cli) graph(ctx context.Context, q string, vars any, out any) error {
	body, e := json.Marshal(map[string]any{"query": q, "variables": vars})
	if e != nil {
		return e
	}
	var response struct {
		Data   json.RawMessage
		Errors []json.RawMessage
	}
	if e = g.invoke(ctx, []string{"api", "--hostname", "github.com", "graphql", "--input", "-"}, body, &response); e != nil {
		return e
	}
	if len(response.Errors) > 0 || len(response.Data) == 0 {
		return errors.New("GitHub rejected this request. Check access and refresh the review.")
	}
	return json.Unmarshal(response.Data, out)
}
func (g cli) Head(ctx context.Context) (head, error) {
	const query = `query { viewer { login } repository(owner:"bufferclick", name:"1989roto") { nameWithOwner viewerPermission isArchived defaultBranchRef { name target { ... on Commit { oid tree { oid } } } } } }`
	var res struct {
		Viewer     struct{ Login string }
		Repository struct {
			NameWithOwner, ViewerPermission string
			IsArchived                      bool
			DefaultBranchRef                struct {
				Name   string
				Target struct {
					OID  string
					Tree struct{ OID string }
				}
			}
		}
	}
	if err := g.graph(ctx, query, map[string]string{}, &res); err != nil {
		return head{}, err
	}
	r := res.Repository
	if !strings.EqualFold(res.Viewer.Login, "bufferclick") {
		return head{}, errors.New("Another GitHub account is active. Sign in as bufferclick on this device.")
	}
	if !strings.EqualFold(r.NameWithOwner, repo) || r.IsArchived || r.DefaultBranchRef.Name != branch {
		return head{}, errors.New("Expected the writable bufferclick/1989roto repository with main as its default branch.")
	}
	switch r.ViewerPermission {
	case "WRITE", "MAINTAIN", "ADMIN":
	default:
		return head{}, errors.New("The authenticated account does not have repository write access.")
	}
	h := head{r.DefaultBranchRef.Target.OID, r.DefaultBranchRef.Target.Tree.OID}
	if !validOID.MatchString(h.Commit) || !validOID.MatchString(h.Tree) {
		return head{}, errors.New("GitHub did not return a valid branch head.")
	}
	return h, nil
}
func (g cli) Tree(ctx context.Context, oid string) ([]treeEntry, error) {
	if !validOID.MatchString(oid) {
		return nil, errors.New("Invalid tree ID.")
	}
	var r struct {
		Truncated bool
		Tree      []treeEntry
	}
	err := g.invoke(ctx, []string{"api", "--hostname", "github.com", "repos/" + repo + "/git/trees/" + oid + "?recursive=1"}, nil, &r)
	if err != nil {
		return nil, err
	}
	if r.Truncated || r.Tree == nil {
		return nil, errors.New("Cannot review an incomplete Git tree.")
	}
	return r.Tree, nil
}
func (g cli) Commit(ctx context.Context, base string, rows []item) (head, error) {
	return createCommit(ctx, g.graph, base, rows)
}
func createCommit(ctx context.Context, graph func(context.Context, string, any, any) error, base string, rows []item) (head, error) {
	// All changed files in ONE GitHub commit. No deletions, force updates or token in the browser.
	type addition struct {
		Path     string `json:"path"`
		Contents string `json:"contents"`
	}
	var additions []addition
	for _, r := range rows {
		if r.Action != "unchanged" {
			additions = append(additions, addition{r.Path, base64.StdEncoding.EncodeToString(r.data)})
		}
	}
	if len(additions) == 0 {
		return head{}, errors.New("No changed files.")
	}
	input := map[string]any{"branch": map[string]string{"repositoryNameWithOwner": repo, "branchName": branch}, "expectedHeadOid": base, "message": map[string]string{"headline": "Publish reviewed 1989 ROTO files"}, "fileChanges": map[string]any{"additions": additions}}
	var res struct {
		CreateCommitOnBranch struct {
			Commit struct {
				OID  string
				Tree struct{ OID string }
			}
		}
	}
	err := graph(ctx, `mutation Publish($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input:$input) { commit { oid tree { oid } } } }`, map[string]any{"input": input}, &res)
	if err != nil {
		return head{}, err
	}
	oid := res.CreateCommitOnBranch.Commit.OID
	if !validOID.MatchString(oid) {
		return head{}, errors.New("No commit receipt returned. Check repository history before retrying.")
	}
	tree := res.CreateCommitOnBranch.Commit.Tree.OID
	if !validOID.MatchString(tree) {
		return head{}, errors.New("GitHub returned an incomplete commit receipt; check repository history.")
	}
	return head{oid, tree}, nil
}
func (g cli) Login(ctx context.Context) error {
	if g.bin == "" {
		return errors.New("Install GitHub CLI (gh) and restart the publisher.")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.bin, "auth", "login", "--hostname", "github.com", "--git-protocol", "https", "--web")
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	fmt.Println("Complete GitHub's official web sign-in in this window and your browser.")
	if cmd.Run() != nil {
		return errors.New("GitHub sign-in was not completed. Return to the launcher window or run gh auth login --web, then retry.")
	}
	return nil
}
func labelChanges(items []item, entries []treeEntry) error {
	m := map[string]treeEntry{}
	for _, entry := range entries {
		key := strings.ToLower(entry.Path)
		if _, ok := m[key]; ok {
			return errors.New("Case conflicts in the repository prevent a safe review.")
		}
		m[key] = entry
	}
	for i := range items {
		r := &items[i]
		r.Action = "add"
		parts := strings.Split(r.Path, "/")
		for j := range parts {
			p := strings.Join(parts[:j+1], "/")
			if old, ok := m[strings.ToLower(p)]; ok {
				if old.Path != p {
					return fmt.Errorf("Case conflict at %s; nothing published", p)
				}
				if j < len(parts)-1 {
					if old.Type != "tree" || old.Mode != "040000" {
						return fmt.Errorf("Folder conflicts with a repository entry: %s", p)
					}
				} else {
					if old.Type != "blob" || (old.Mode != "100644" && old.Mode != "100755") {
						return fmt.Errorf("Refusing to replace a directory, link or submodule: %s", p)
					}
					r.Action = "update"
					if old.SHA == r.oid {
						r.Action = "unchanged"
					}
				}
			}
		}
	}
	return nil
}
