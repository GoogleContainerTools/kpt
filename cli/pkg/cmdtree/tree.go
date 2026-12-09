// Copyright 2019 The Kubernetes Authors.
// Copyright 2026 The kpt Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmdtree

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	kptfilev1 "github.com/kptdev/kpt/api/kptfile/v1"
	"github.com/xlab/treeprint"
	"sigs.k8s.io/kustomize/kyaml/kio/kioutil"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

type TreeStructure string

const (
	// TreeStructurePackage configures TreeWriter to generate the tree structure off of the
	// Resources packages.
	TreeStructurePackage TreeStructure = "directory"
	// %q holds the package name
	PkgNameFormat = "Package %q"
	// PkgNameWithDepFormat formats a package name with its dependency type,
	PkgNameWithDepFormat = PkgNameFormat + " (%s)"

	// PkgTypeIndependent indicates a package with its own upstream source.
	PkgTypeIndependent = "independent"
	// PkgTypeDependent indicates a package without upstream (inherits from parent).
	PkgTypeDependent = "dependent"
)

var GraphStructures = []string{string(TreeStructurePackage)}

const (
	// OutputFormatText prints the tree as ASCII art. It is the default.
	OutputFormatText = "text"
	// OutputFormatJSON prints the tree as a JSON document.
	OutputFormatJSON = "json"
)

// jsonTreeOutput is the document printed when the output format is JSON.
type jsonTreeOutput struct {
	Tree *jsonTreeNode `json:"tree"`
}

// jsonTreeNode mirrors one line of the text tree. For a line printed as
// "[file.yaml]  Kind name", Name is the file and Description is "Kind name".
// Lines without a bracketed file, such as directories, packages and plain
// files, only have a Name.
//
// A package has its bare name in Name, as for a directory, and its dependency
// type in Type (PkgTypeIndependent or PkgTypeDependent), so that a consumer does
// not have to parse the label the text output prints, such as
// `Package "wordpress" (independent)`. Type is left out for anything else.
type jsonTreeNode struct {
	Name        string          `json:"name"`
	Type        string          `json:"type,omitempty"`
	Description string          `json:"description"`
	Children    []*jsonTreeNode `json:"children"`
}

// pkgLabel is what a directory branch of the tree stands for, kept apart from the text it is
// printed as: the bare directory name and, for a package, its dependency type (empty if it is not
// printed with one).
type pkgLabel struct {
	Name string
	Type string
}

func toJSONTreeNode(n *treeprint.Node, labels map[treeprint.Tree]pkgLabel) *jsonTreeNode {
	node := &jsonTreeNode{Children: make([]*jsonTreeNode, 0, len(n.Nodes))}
	if label, ok := labels[n]; ok {
		node.Name = label.Name
		node.Type = label.Type
	} else if n.Meta != nil {
		node.Name = fmt.Sprint(n.Meta)
		node.Description = fmt.Sprint(n.Value)
	} else {
		node.Name = fmt.Sprint(n.Value)
	}
	for _, child := range n.Nodes {
		node.Children = append(node.Children, toJSONTreeNode(child, labels))
	}
	return node
}

// TreeWriter prints the package structured as a tree.
// TODO(pwittrock): test this package better.  it is lower-risk since it is only
// used for printing rather than updating or editing.
type TreeWriter struct {
	Writer    io.Writer
	Root      string
	Fields    []TreeWriterField
	Structure TreeStructure
	// Format is OutputFormatText (the default when empty) or OutputFormatJSON.
	Format      string
	NonKRMFiles map[string][]string // root-relative dir → file basenames in that dir, or relative paths after roll-up from subdirs
}

// TreeWriterField configures a Resource field to be included in the tree
type TreeWriterField struct {
	yaml.PathMatcher
	Name    string
	SubName string
}

func (p TreeWriter) packageStructure(nodes []*yaml.RNode) error {
	indexByPackage := p.index(nodes)

	// create the new tree
	tree := treeprint.New()

	// p.sort sorts nodes within each package (side-effect) and returns sorted keys.
	allKeys := p.sort(indexByPackage)

	// Merge NonKRMFiles keys that already exist in the KRM index (these dirs
	// already have branches). For dirs not in the index, roll files up to the
	// nearest ancestor dir that IS in the index, prefixing with the relative path.
	nonKRM := collectNonKRMFiles(p.NonKRMFiles, allKeys)

	// add each package to the tree
	treeIndex := map[string]treeprint.Tree{}
	labels := map[treeprint.Tree]pkgLabel{}
	for _, pkg := range allKeys {
		branch := findParentBranch(tree, treeIndex, pkg)

		// create a new branch for the package
		createOk := pkg != "." // special edge case logic for tree on current working dir
		if createOk {
			name, isPkg, pkgType := branchInfo(p.Root, pkg)
			branch = branch.AddBranch(branchText(name, isPkg, pkgType))
			labels[branch] = pkgLabel{Name: name, Type: pkgType}
		}

		// cache the branch for this package
		treeIndex[pkg] = branch

		// print each resource in the package
		for i := range indexByPackage[pkg] {
			var err error
			if _, err = p.doResource(indexByPackage[pkg][i], "", branch); err != nil {
				return err
			}
		}

		// print non-KRM files (skip files already rendered as KRM resources)
		if len(nonKRM[pkg]) > 0 {
			rendered := map[string]bool{}
			for _, node := range indexByPackage[pkg] {
				_ = kioutil.CopyLegacyAnnotations(node)
				meta, _ := node.GetMeta()
				if pathAnno := meta.Annotations[kioutil.PathAnnotation]; pathAnno != "" {
					// pathAnno is relative to root; strip pkg prefix to get path relative to package
					rel := pathAnno
					if pkg != "." {
						if r, err := filepath.Rel(pkg, pathAnno); err == nil {
							rel = r
						}
					}
					rendered[rel] = true
				}
			}
			names := make([]string, 0, len(nonKRM[pkg]))
			for _, name := range nonKRM[pkg] {
				if !rendered[name] {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			for _, name := range names {
				branch.AddNode(name)
			}
		}
	}

	if p.Root == "." {
		// get the path to current working directory
		d, err := os.Getwd()
		if err != nil {
			return err
		}
		p.Root = d
	}
	kptfilePath := filepath.Join(p.Root, kptfilev1.KptFileName)
	_, err := os.Stat(kptfilePath)
	if !os.IsNotExist(err) {
		// if Kptfile exists in the root directory, it is a kpt package.
		// Only annotate with type if it is independent (has upstream).
		// A root package without upstream is not "dependent" — it simply
		// has no upstream source (e.g. created with kpt pkg init).
		pkgType := packageType(p.Root)
		if pkgType != PkgTypeIndependent {
			pkgType = ""
		}
		tree.SetValue(branchText(filepath.Base(p.Root), true, pkgType))
		labels[tree] = pkgLabel{Name: filepath.Base(p.Root), Type: pkgType}
	} else {
		// else it is just a directory, so print only directory name
		tree.SetValue(filepath.Base(p.Root))
		labels[tree] = pkgLabel{Name: filepath.Base(p.Root)}
	}

	if p.Format == OutputFormatJSON {
		root, ok := tree.(*treeprint.Node)
		if !ok {
			return fmt.Errorf("unexpected tree type %T", tree)
		}
		enc := json.NewEncoder(p.Writer)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return enc.Encode(jsonTreeOutput{Tree: toJSONTreeNode(root, labels)})
	}

	out := tree.String()
	_, err = io.WriteString(p.Writer, out)
	return err
}

// collectNonKRMFiles merges nonKRMFiles into the known KRM package keys,
// rolling files in unknown directories up to their nearest known ancestor.
func collectNonKRMFiles(nonKRMFiles map[string][]string, allKeys []string) map[string][]string {
	nonKRM := map[string][]string{}
	if len(nonKRMFiles) == 0 {
		return nonKRM
	}
	krmKeys := make(map[string]bool, len(allKeys))
	for _, k := range allKeys {
		krmKeys[k] = true
	}
	for dir, files := range nonKRMFiles {
		if krmKeys[dir] {
			nonKRM[dir] = append(nonKRM[dir], files...)
			continue
		}
		ancestor := dir
		for !krmKeys[ancestor] && ancestor != "." {
			ancestor = filepath.Dir(ancestor)
		}
		if !krmKeys[ancestor] {
			ancestor = "."
		}
		rel, err := filepath.Rel(ancestor, dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			nonKRM[ancestor] = append(nonKRM[ancestor], filepath.Join(rel, f))
		}
	}
	return nonKRM
}

// findParentBranch returns the nearest ancestor branch in treeIndex for pkg,
// walking up path segments rather than scanning with strings.HasPrefix so
// sibling prefix collisions (e.g. app vs app-db) and map order cannot misattach.
func findParentBranch(tree treeprint.Tree, treeIndex map[string]treeprint.Tree, pkg string) treeprint.Tree {
	if pkg == "." {
		return tree
	}
	for ancestor := filepath.Dir(pkg); ; ancestor = filepath.Dir(ancestor) {
		if subTree, ok := treeIndex[ancestor]; ok {
			return subTree
		}
		parent := filepath.Dir(ancestor)
		if ancestor == "." || parent == ancestor {
			return tree
		}
	}
}

// branchInfo returns the facts the text output prints for a directory: the directory name, whether it is a package (has a
// Kptfile) and, for a package, its type, which is empty if the Kptfile cannot be read.
func branchInfo(root, dirRelPath string) (name string, isPkg bool, pkgType string) {
	name = filepath.Base(dirRelPath)
	pkgDir := filepath.Join(root, dirRelPath)
	_, err := os.Stat(filepath.Join(pkgDir, kptfilev1.KptFileName))
	if os.IsNotExist(err) {
		return name, false, ""
	}
	// It is a package (has Kptfile). Determine if independent or dependent.
	return name, true, packageType(pkgDir)
}

// branchText is how the text output prints a directory: its bare name, or for a package
// `Package "name"`, followed by its type when it has one.
func branchText(name string, isPkg bool, pkgType string) string {
	if !isPkg {
		return name
	}
	if pkgType != "" {
		return fmt.Sprintf(PkgNameWithDepFormat, name, pkgType)
	}
	return fmt.Sprintf(PkgNameFormat, name)
}

// packageType reads the Kptfile in the given directory and returns "independent"
// if it has an upstream section, "dependent" otherwise. If the file cannot
// be read or parsed, it returns an empty string.
func packageType(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, kptfilev1.KptFileName))
	if err != nil {
		return ""
	}
	var kf kptfilev1.KptFile
	d := yaml.NewDecoder(bytes.NewReader(data))
	if err := d.Decode(&kf); err != nil {
		return ""
	}
	if kf.Upstream != nil {
		return PkgTypeIndependent
	}
	return PkgTypeDependent
}

// Write writes the ascii tree to p.Writer
func (p TreeWriter) Write(nodes []*yaml.RNode) error {
	return p.packageStructure(nodes)
}

// node wraps a tree node, and any children nodes
//
//nolint:unused
type node struct {
	p TreeWriter
	*yaml.RNode
	children []*node
}

//nolint:unused
func (a node) Len() int { return len(a.children) }

//nolint:unused
func (a node) Swap(i, j int) { a.children[i], a.children[j] = a.children[j], a.children[i] }

//nolint:unused
func (a node) Less(i, j int) bool {
	return compareNodes(a.children[i].RNode, a.children[j].RNode)
}

// Tree adds this node to the root
//
//nolint:unused
func (a node) Tree(root treeprint.Tree) error {
	sort.Sort(a)
	branch := root
	var err error

	// generate a node for the Resource
	if a.RNode != nil {
		branch, err = a.p.doResource(a.RNode, "Resource", root)
		if err != nil {
			return err
		}
	}

	// attach children to the branch
	for _, n := range a.children {
		if err := n.Tree(branch); err != nil {
			return err
		}
	}
	return nil
}

// index indexes the Resources by their package
func (p TreeWriter) index(nodes []*yaml.RNode) map[string][]*yaml.RNode {
	// index the ResourceNodes by package
	indexByPackage := map[string][]*yaml.RNode{}
	for i := range nodes {
		err := kioutil.CopyLegacyAnnotations(nodes[i])
		if err != nil {
			continue
		}
		meta, err := nodes[i].GetMeta()
		if err != nil || meta.Kind == "" {
			// not a resource
			continue
		}
		pkg := filepath.Dir(meta.Annotations[kioutil.PathAnnotation])
		indexByPackage[pkg] = append(indexByPackage[pkg], nodes[i])
	}
	return indexByPackage
}

func compareNodes(i, j *yaml.RNode) bool {
	_ = kioutil.CopyLegacyAnnotations(i)
	_ = kioutil.CopyLegacyAnnotations(j)

	metai, _ := i.GetMeta()
	metaj, _ := j.GetMeta()
	pi := metai.Annotations[kioutil.PathAnnotation]
	pj := metaj.Annotations[kioutil.PathAnnotation]

	// compare file names
	if filepath.Base(pi) != filepath.Base(pj) {
		return filepath.Base(pi) < filepath.Base(pj)
	}

	// compare namespace
	if metai.Namespace != metaj.Namespace {
		return metai.Namespace < metaj.Namespace
	}

	// compare name
	if metai.Name != metaj.Name {
		return metai.Name < metaj.Name
	}

	// compare kind
	if metai.Kind != metaj.Kind {
		return metai.Kind < metaj.Kind
	}

	// compare apiVersion
	if metai.APIVersion != metaj.APIVersion {
		return metai.APIVersion < metaj.APIVersion
	}
	return true
}

// sort sorts the Resources in the index in display order and returns the ordered
// keys for the index
//
// Packages are sorted by package name
// Resources within a package are sorted by: [filename, namespace, name, kind, apiVersion]
func (p TreeWriter) sort(indexByPackage map[string][]*yaml.RNode) []string {
	var keys []string
	for k := range indexByPackage {
		pkgNodes := indexByPackage[k]
		sort.Slice(pkgNodes, func(i, j int) bool { return compareNodes(pkgNodes[i], pkgNodes[j]) })
		keys = append(keys, k)
	}

	// return the package names sorted lexicographically
	sort.Strings(keys)
	return keys
}

func (p TreeWriter) doResource(leaf *yaml.RNode, metaString string, branch treeprint.Tree) (treeprint.Tree, error) {
	err := kioutil.CopyLegacyAnnotations(leaf)
	if err != nil {
		return nil, err
	}
	meta, _ := leaf.GetMeta()
	if metaString == "" {
		path := meta.Annotations[kioutil.PathAnnotation]
		path = filepath.Base(path)
		metaString = path
	}

	value := fmt.Sprintf("%s %s", meta.Kind, meta.Name)
	if len(meta.Namespace) > 0 {
		value = fmt.Sprintf("%s %s/%s", meta.Kind, meta.Namespace, meta.Name)
	}

	fields, err := p.getFields(leaf)
	if err != nil {
		return nil, err
	}

	n := branch.AddMetaBranch(metaString, value)
	for i := range fields {
		field := fields[i]

		// do leaf node
		if len(field.matchingElementsAndFields) == 0 {
			n.AddNode(fmt.Sprintf("%s: %s", field.name, field.value))
			continue
		}

		// do nested nodes
		b := n.AddBranch(field.name)
		for j := range field.matchingElementsAndFields {
			elem := field.matchingElementsAndFields[j]
			b := b.AddBranch(elem.name)
			for k := range elem.matchingElementsAndFields {
				field := elem.matchingElementsAndFields[k]
				b.AddNode(fmt.Sprintf("%s: %s", field.name, field.value))
			}
		}
	}

	return n, nil
}

// getFields looks up p.Fields from leaf and structures them into treeFields.
// TODO(pwittrock): simplify this function
func (p TreeWriter) getFields(leaf *yaml.RNode) (treeFields, error) {
	fieldsByName := map[string]*treeField{}

	// index nested and non-nested fields
	for i := range p.Fields {
		f := p.Fields[i]
		seq, err := leaf.Pipe(&f)
		if err != nil {
			return nil, err
		}
		if seq == nil {
			continue
		}

		if fieldsByName[f.Name] == nil {
			fieldsByName[f.Name] = &treeField{name: f.Name}
		}

		// non-nested field -- add directly to the treeFields list
		if f.SubName == "" {
			// non-nested field -- only 1 element
			val, err := yaml.String(seq.Content()[0], yaml.Trim, yaml.Flow)
			if err != nil {
				return nil, err
			}
			fieldsByName[f.Name].value = val
			continue
		}

		// nested-field -- create a parent elem, and index by the 'match' value
		if fieldsByName[f.Name].subFieldByMatch == nil {
			fieldsByName[f.Name].subFieldByMatch = map[string]treeFields{}
		}
		index := fieldsByName[f.Name].subFieldByMatch
		for j := range seq.Content() {
			elem := seq.Content()[j]
			matches := f.Matches[elem]
			str, err := yaml.String(elem, yaml.Trim, yaml.Flow)
			if err != nil {
				return nil, err
			}

			// map the field by the name of the element
			// index the subfields by the matching element so we can put all the fields for the
			// same element under the same branch
			matchKey := strings.Join(matches, "/")
			index[matchKey] = append(index[matchKey], &treeField{name: f.SubName, value: str})
		}
	}

	// iterate over collection of all queried fields in the Resource
	for _, field := range fieldsByName {
		// iterate over collection of elements under the field -- indexed by element name
		for match, subFields := range field.subFieldByMatch {
			// create a new element for this collection of fields
			// note: we will convert name to an index later, but keep the match for sorting
			elem := &treeField{name: match}
			field.matchingElementsAndFields = append(field.matchingElementsAndFields, elem)
			elem.matchingElementsAndFields = append(elem.matchingElementsAndFields, subFields...)
		}
		// clear this cached data
		field.subFieldByMatch = nil
	}

	// put the fields in a list so they are ordered
	fieldList := treeFields{}
	for _, v := range fieldsByName {
		fieldList = append(fieldList, v)
	}

	// sort the fields
	sort.Sort(fieldList)
	for i := range fieldList {
		field := fieldList[i]
		// sort the elements under this field
		sort.Sort(field.matchingElementsAndFields)

		for i := range field.matchingElementsAndFields {
			element := field.matchingElementsAndFields[i]
			// sort the elements under a list field by their name
			sort.Sort(element.matchingElementsAndFields)
			// set the name of the element to its index
			element.name = fmt.Sprintf("%d", i)
		}
	}

	return fieldList, nil
}

// treeField wraps a field node
type treeField struct {
	// name is the name of the node
	name string

	// value is the value of the node -- may be empty
	value string

	// matchingElementsAndFields is a slice of fields that go under this as a branch
	matchingElementsAndFields treeFields

	// subFieldByMatch caches matchingElementsAndFields indexed by the name of the matching elem
	subFieldByMatch map[string]treeFields
}

// treeFields wraps a slice of treeField so they can be sorted
type treeFields []*treeField

func (nodes treeFields) Len() int { return len(nodes) }

func (nodes treeFields) Less(i, j int) bool {
	iIndex, iFound := yaml.FieldOrder[nodes[i].name]
	jIndex, jFound := yaml.FieldOrder[nodes[j].name]
	if iFound && jFound {
		return iIndex < jIndex
	}
	if iFound {
		return true
	}
	if jFound {
		return false
	}

	if nodes[i].name != nodes[j].name {
		return nodes[i].name < nodes[j].name
	}
	if nodes[i].value != nodes[j].value {
		return nodes[i].value < nodes[j].value
	}
	return false
}

func (nodes treeFields) Swap(i, j int) { nodes[i], nodes[j] = nodes[j], nodes[i] }
