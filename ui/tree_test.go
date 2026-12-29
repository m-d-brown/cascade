package ui

import (
	"strings"
	"testing"

	"github.com/m-d-brown/cascade/history"
)

func TestFlattenAllDrawsEveryRow(t *testing.T) {
	rows := []row{
		{path: "r", name: "r", status: history.Succeeded},
		{path: "r/a", name: "a", parent: "r", status: history.Succeeded},
		{path: "r/b", name: "b", parent: "r", status: history.Running},
	}
	items := flattenAll(buildForest(rows))
	if len(items) != 3 {
		t.Fatalf("flattenAll drew %d rows, want 3", len(items))
	}
	want := []string{"r", "r/a", "r/b"}
	for i, path := range want {
		if items[i].node == nil || items[i].node.row.path != path {
			t.Fatalf("item %d = %+v, want %q", i, items[i], path)
		}
	}
}

func TestBuildForestNestsByParentPath(t *testing.T) {
	rows := []row{
		{path: "release", name: "release", parent: ""},
		{path: "release/build", name: "build", parent: "release"},
		{path: "release/build/generate", name: "generate", parent: "release/build"},
		{path: "release/publish", name: "publish", parent: "release"},
	}
	roots := buildForest(rows)
	if len(roots) != 1 || roots[0].row.path != "release" {
		t.Fatalf("roots = %+v", roots)
	}
	root := roots[0]
	if len(root.children) != 2 {
		t.Fatalf("release has %d children, want 2", len(root.children))
	}
	var build, publish *treeNode
	for _, c := range root.children {
		switch c.row.path {
		case "release/build":
			build = c
		case "release/publish":
			publish = c
		}
	}
	if build == nil || publish == nil {
		t.Fatalf("missing expected children: %+v", root.children)
	}
	if len(build.children) != 1 || build.children[0].row.path != "release/build/generate" {
		t.Fatalf("build's children: %+v", build.children)
	}
}

// drawn renders items as plain text, with "*" for each status glyph.
func drawn(items []renderedItem) string {
	var b strings.Builder
	for _, it := range items {
		if it.node == nil {
			b.WriteString(it.prefix + "\n")
			continue
		}
		b.WriteString(it.prefix + "*" + it.right + " " + it.node.row.name + "\n")
	}
	return b.String()
}

func TestDrawForestDrawsDependentSiblingsAsLanes(t *testing.T) {
	rows := []row{
		{path: "build", name: "build"},
		{path: "build/deps", name: "deps", parent: "build"},
		{path: "build/compile", name: "compile", parent: "build", after: []string{"build/deps"}},
		{path: "build/lint", name: "lint", parent: "build", after: []string{"build/deps"}},
		{path: "build/test", name: "test", parent: "build", after: []string{"build/compile"}},
		{path: "build/package", name: "package", parent: "build", after: []string{"build/test", "build/lint"}},
		{path: "build/release", name: "release", parent: "build", after: []string{"build/package"}},
	}
	want := `* build
  * deps
  ├─╮
  * │ compile
  │ * lint
  * │ test
  ├─╯
  * package
  * release
`
	if got := drawn(flattenAll(buildForest(rows))); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDrawForestKeepsTreeConnectorsWithoutAfter(t *testing.T) {
	rows := []row{
		{path: "r", name: "r"},
		{path: "r/a", name: "a", parent: "r"},
		{path: "r/a/x", name: "x", parent: "r/a"},
		{path: "r/b", name: "b", parent: "r"},
	}
	want := `* r
  ├─ * a
  │  └─ * x
  └─ * b
`
	if got := drawn(flattenAll(buildForest(rows))); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
