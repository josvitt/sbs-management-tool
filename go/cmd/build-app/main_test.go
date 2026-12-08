package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// public/app.js is built from public/src/. A hand edit to app.js, or a
// change to src/ without a rebuild, fails here.
func TestAppJSIsUpToDate(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	want, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := os.ReadFile(filepath.Join(root, "public", "app.js"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(cur), "\r\n", "\n") != want {
		t.Fatal("public/app.js is out of date: run cd go && go run ./cmd/build-app")
	}
}
