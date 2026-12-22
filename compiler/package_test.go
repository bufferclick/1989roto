package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestExampleIsDeterministicAndBound(t *testing.T) {
	s := "../examples/field-clock"
	out := filepath.Join(t.TempDir(), "clock.roto")
	n, e := compile(s, out)
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if _, e = compile(s, out); e == nil {
		t.Fatal("overwrote output")
	}
	b, _ := os.ReadFile(out)
	dest := filepath.Join(t.TempDir(), "clock.roto")
	if _, e = compile(s, dest); e != nil {
		t.Fatal(e)
	}
	b2, _ := os.ReadFile(dest)
	if !bytes.Equal(b, b2) {
		t.Fatal("nondeterministic archive")
	}
	z, e := zip.OpenReader(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	r, e := z.Open("manifest.json")
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	meta, _ := io.ReadAll(r)
	var m manifest
	if json.Unmarshal(meta, &m) != nil || m.ID != "buffer.field-clock" || m.Files[0].Path != "overlay/hud/clock.json" {
		t.Fatal("invalid manifest")
	}
}
func TestRejectsUnsupportedPathsAndBadText(t *testing.T) {
	for _, f := range []string{"payload.dll", "clock.json", "bad name.txt"} {
		s := t.TempDir()
		b, _ := os.ReadFile("../examples/field-clock/roto.json")
		os.WriteFile(filepath.Join(s, "roto.json"), b, 0644)
		os.Mkdir(filepath.Join(s, "overlay"), 0755)
		os.WriteFile(filepath.Join(s, "overlay", f), []byte("invalid"), 0644)
		if _, e := compile(s, filepath.Join(t.TempDir(), "out.roto")); e == nil {
			t.Fatal(f)
		}
	}
}
