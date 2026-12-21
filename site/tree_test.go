package site

import "testing"

func TestTreeTraversal(t *testing.T) {
	nodes := map[int64][]TreeNode{
		1: {{ID: 2, Type: "folder", Key: "b"}, {ID: 3, Type: "folder", Key: "a"}, {ID: 4, Key: "c", NavHidden: true, Published: true}},
		2: {{ID: 5, Type: "image", Published: true, URL: "/five"}, {ID: 1}},
		3: {{ID: 6, Type: "image", Published: true, URL: "/six"}},
		4: {{ID: 7, Type: "image", Published: true, URL: "/seven"}},
	}
	tree := NewTree(func(id int64, _ string) *TreeNode { return &TreeNode{ID: id} }, func(id int64) []TreeNode { return nodes[id] }, nil)
	rows := tree.Descendants(1, TreeOptions{Sort: "key", Type: "image", Limit: 2})
	if len(rows) != 2 || rows[0].ID != 6 || rows[1].ID != 5 {
		t.Fatal(rows)
	}
	if len(tree.Descendants(1)) != 6 || tree.Children(1)[0].ID != 2 {
		t.Fatal("cycle or source order")
	}
	if tree.HasChildren(4, TreeOptions{Type: "folder"}) {
		t.Fatal("wrong type")
	}
	if len(tree.Descendants(1, TreeOptions{Navigation: true})) != 0 {
		t.Fatal("hidden or unpublished branch")
	}
	for i := int64(8); i < 1100; i++ {
		nodes[1] = append(nodes[1], TreeNode{ID: i})
	}
	if len(tree.Children(1)) != 1000 {
		t.Fatal("missing cap")
	}
}
