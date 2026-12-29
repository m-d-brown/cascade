package ui

type treeNode struct {
	row      *row
	parent   *treeNode
	children []*treeNode
}

// buildForest turns the run's rows into a forest: one tree per top-level
// call, each row hanging from the row named as its parent when it started.
//
// Unlike a graph inferred from declared dependencies, this is exact: a call
// has exactly one parent, whichever call made it, so there is nothing to
// pick among and no depth to infer. Children appear in the order their
// calls started, which for a run in progress is also the order that is
// useful to read.
func buildForest(rows []row) []*treeNode {
	if len(rows) == 0 {
		return nil
	}
	nodes := make([]*treeNode, len(rows))
	byPath := make(map[string]*treeNode, len(rows))
	for i := range rows {
		nodes[i] = &treeNode{row: &rows[i]}
		byPath[rows[i].path] = nodes[i]
	}
	var roots []*treeNode
	for i := range rows {
		n := nodes[i]
		if parent, ok := byPath[rows[i].parent]; ok && rows[i].parent != "" {
			n.parent = parent
			parent.children = append(parent.children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots
}

// renderedItem is one drawn line. A line with a nil node only joins the
// lanes of a lane graph, and prefix is all of it.
type renderedItem struct {
	node *treeNode
	// prefix is what comes before the node's status glyph, and right is the
	// lanes of a lane graph that continue to the right of it.
	prefix string
	right  string
}

// flattenAll renders every row in the forest in display order.
func flattenAll(roots []*treeNode) []renderedItem {
	return drawForest(roots)
}

// drawForest renders the forest, giving each row the connectors that match
// the rows drawn beside it.
//
// Siblings are drawn with tree connectors, unless some of them declared
// with work.After that they waited on others. Those siblings are drawn as a
// lane graph instead (see [Graph]), so a chain of dependencies stays in one
// column rather than stepping further right with every link.
func drawForest(roots []*treeNode) []renderedItem {
	var out []renderedItem
	var group func(nodes []*treeNode, indent string, top bool)
	// draw emits n, then everything beneath it, which below prefixes.
	draw := func(n *treeNode, prefix, right, below string) {
		out = append(out, renderedItem{node: n, prefix: prefix, right: right})
		group(n.children, below, false)
	}
	group = func(nodes []*treeNode, indent string, top bool) {
		if deps := siblingDeps(nodes); deps != nil {
			for _, l := range Graph(deps) {
				if l.Node < 0 {
					out = append(out, renderedItem{prefix: indent + l.Left})
					continue
				}
				draw(nodes[l.Node], indent+l.Left, l.Right, indent+l.Below+"  ")
			}
			return
		}
		for i, n := range nodes {
			switch {
			case top: // a root hangs from nothing
				draw(n, "", "", "  ")
			case i == len(nodes)-1:
				draw(n, indent+"└─ ", "", indent+"   ")
			default:
				draw(n, indent+"├─ ", "", indent+"│  ")
			}
		}
	}
	group(roots, "", true)
	return out
}

// siblingDeps returns, for each sibling, the indices of the other siblings it
// declared it waited on, or nil if none waited on another.
func siblingDeps(siblings []*treeNode) [][]int {
	index := make(map[string]int, len(siblings))
	for i, n := range siblings {
		index[n.row.path] = i
	}
	deps := make([][]int, len(siblings))
	any := false
	for i, n := range siblings {
		for _, a := range n.row.after {
			if j, ok := index[a]; ok {
				deps[i] = append(deps[i], j)
				any = true
			}
		}
	}
	if !any {
		return nil
	}
	return deps
}
