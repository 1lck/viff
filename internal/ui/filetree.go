package viffui

import (
	"sort"
	"strings"

	"viff/internal/domain"
)

// fileTreeRow represents one flattened row in either a hierarchical
// prefix-compacted directory tree or a flat file list.
type fileTreeRow[T any] struct {
	key     string
	dir     bool
	label   string
	dirPath string
	depth   int
	count   int
	item    T
	index   int
	indices []int
}

type fileTreeLeaf[T any] struct {
	path  string
	item  T
	index int
}

type fileTreeNode[T any] struct {
	name       string
	path       string
	dirs       map[string]*fileTreeNode[T]
	files      []fileTreeLeaf[T]
	allIndices []int
}

// buildFlatFileRows wraps items in fileTreeRow without grouping or reordering.
func buildFlatFileRows[T any](items []T, pathOf func(T) string, baseDepth int, keyPrefix string) []fileTreeRow[T] {
	rows := make([]fileTreeRow[T], 0, len(items))
	for i, item := range items {
		p := pathOf(item)
		rows = append(rows, fileTreeRow[T]{
			key:   keyPrefix + p,
			label: domain.FileName(p),
			depth: baseDepth,
			item:  item,
			index: i,
		})
	}
	return rows
}

// buildCompactFileTree builds a sorted directory tree from items, compacting
// single-child directory chains (such as "docs/decisions") while keeping shared
// parent prefixes (such as "internal" over "app" and "ui") nested.
func buildCompactFileTree[T any](items []T, pathOf func(T) string, baseDepth int, keyPrefix string, collapsed map[string]bool) []fileTreeRow[T] {
	root := &fileTreeNode[T]{dirs: map[string]*fileTreeNode[T]{}}
	for i, item := range items {
		p := pathOf(item)
		parts := strings.Split(p, "/")
		n := root
		for _, part := range parts[:len(parts)-1] {
			if part == "" {
				continue
			}
			child := n.dirs[part]
			if child == nil {
				childPath := part
				if n.path != "" {
					childPath = n.path + "/" + part
				}
				child = &fileTreeNode[T]{
					name: part,
					path: childPath,
					dirs: map[string]*fileTreeNode[T]{},
				}
				n.dirs[part] = child
			}
			child.allIndices = append(child.allIndices, i)
			n = child
		}
		n.files = append(n.files, fileTreeLeaf[T]{path: p, item: item, index: i})
	}

	for _, child := range root.dirs {
		compactTreeNode(child)
	}

	var rows []fileTreeRow[T]
	appendCompactTreeRows(root, baseDepth, keyPrefix, collapsed, &rows)
	return rows
}

func compactTreeNode[T any](n *fileTreeNode[T]) {
	for len(n.files) == 0 && len(n.dirs) == 1 {
		var only *fileTreeNode[T]
		for _, child := range n.dirs {
			only = child
		}
		n.name += "/" + only.name
		n.path = only.path
		n.dirs = only.dirs
		n.files = only.files
	}
	for _, child := range n.dirs {
		compactTreeNode(child)
	}
}

func appendCompactTreeRows[T any](n *fileTreeNode[T], depth int, keyPrefix string, collapsed map[string]bool, out *[]fileTreeRow[T]) {
	dirs := make([]*fileTreeNode[T], 0, len(n.dirs))
	for _, d := range n.dirs {
		dirs = append(dirs, d)
	}
	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].name != dirs[j].name {
			return dirs[i].name < dirs[j].name
		}
		return dirs[i].path < dirs[j].path
	})
	for _, d := range dirs {
		key := keyPrefix + d.path + "/"
		*out = append(*out, fileTreeRow[T]{
			key:     key,
			dir:     true,
			label:   d.name,
			dirPath: d.path,
			depth:   depth,
			count:   len(d.allIndices),
			index:   -1,
			indices: d.allIndices,
		})
		if collapsed != nil && collapsed[key] {
			continue
		}
		appendCompactTreeRows(d, depth+1, keyPrefix, collapsed, out)
	}

	files := make([]fileTreeLeaf[T], len(n.files))
	copy(files, n.files)
	sort.Slice(files, func(i, j int) bool {
		ni, nj := domain.FileName(files[i].path), domain.FileName(files[j].path)
		if ni != nj {
			return ni < nj
		}
		return files[i].path < files[j].path
	})
	for _, f := range files {
		*out = append(*out, fileTreeRow[T]{
			key:   keyPrefix + f.path,
			label: domain.FileName(f.path),
			depth: depth,
			item:  f.item,
			index: f.index,
		})
	}
}

func collapseAllTreeDirs[T any](items []T, pathOf func(T) string, keyPrefix string, collapsed map[string]bool) {
	if collapsed == nil {
		return
	}
	for _, row := range buildCompactFileTree(items, pathOf, 0, keyPrefix, nil) {
		if row.dir {
			collapsed[row.key] = true
		}
	}
}

func dirContainsPath(dir, filePath string) bool {
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		return false
	}
	return strings.HasPrefix(filePath, dir+"/")
}

func hasSelectedDirAncestor(sel map[string]bool, keyPrefix, filePath string) bool {
	for i := 0; i < len(filePath); i++ {
		if filePath[i] == '/' {
			if sel[keyPrefix+filePath[:i+1]] {
				return true
			}
		}
	}
	return false
}
