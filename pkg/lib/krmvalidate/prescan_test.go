// Copyright 2026 The kpt Authors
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

package krmvalidate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kptdev/kpt/pkg/lib/pkg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func writeKptfileForTest(t *testing.T, fsys filesys.FileSystem, dir, name string) {
	t.Helper()
	content := "apiVersion: kpt.dev/v1\nkind: Kptfile\nmetadata:\n  name: " + name + "\n"
	assert.NoError(t, fsys.WriteFile(filepath.Join(dir, "Kptfile"), []byte(content)))
}

func writeOptedInKptfileForTest(t *testing.T, fsys filesys.FileSystem, dir, name string) {
	t.Helper()
	content := "apiVersion: kpt.dev/v1\nkind: Kptfile\nmetadata:\n  name: " + name +
		"\n  annotations:\n    " + AutoIgnoreNonKRMAnnotation + ": \"true\"\n"
	assert.NoError(t, fsys.WriteFile(filepath.Join(dir, "Kptfile"), []byte(content)))
}

// printfCollector returns a printf-shaped func that records every
// formatted line it receives, for asserting on Scan/PrintSkippedSummary output.
func printfCollector() (func(format string, args ...any), *[]string) {
	var lines []string
	return func(format string, args ...any) {
		lines = append(lines, fmt.Sprintf(format, args...))
	}, &lines
}

func writeValidKRMForTest(t *testing.T, fsys filesys.FileSystem, dir string) {
	t.Helper()
	content := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n"
	assert.NoError(t, fsys.WriteFile(filepath.Join(dir, "a.yaml"), []byte(content)))
}

func writeNonKRMForTest(t *testing.T, fsys filesys.FileSystem, dir, fileName string) {
	t.Helper()
	assert.NoError(t, fsys.WriteFile(filepath.Join(dir, fileName), []byte("not: krm\njust: [a, plain, map]\nwithout: apiVersion-or-kind\n")))
}

// TestSplit unit-tests the low-level partitioning function directly.
func TestSplit(t *testing.T) {
	fsys := filesys.MakeFsInMemory()
	dir := "/pkg"
	assert.NoError(t, fsys.Mkdir(dir))
	writeKptfileForTest(t, fsys, dir, "p")
	writeValidKRMForTest(t, fsys, dir)
	writeNonKRMForTest(t, fsys, dir, "b.yaml")

	p, err := pkg.New(fsys, dir)
	assert.NoError(t, err)
	nodes, err := p.LocalResources()
	assert.NoError(t, err)

	valid, nonKRM, err := Split(dir, nodes)
	assert.NoError(t, err)
	assert.Len(t, valid, 2) // the Kptfile ("p") plus the ConfigMap ("a")
	var validNames []string
	for _, n := range valid {
		validNames = append(validNames, n.GetName())
	}
	assert.ElementsMatch(t, []string{"p", "a"}, validNames)
	assert.Len(t, nonKRM, 1)
	assert.Equal(t, "b.yaml", nonKRM[0].RelPath)
	assert.Equal(t, dir, nonKRM[0].PkgPath)
}

// TestDecideOutcome_SortedDeterministicMessage verifies the error is
// sorted by pkg path then rel path, with a remediation hint.
func TestDecideOutcome_SortedDeterministicMessage(t *testing.T) {
	found := []NonKRMFile{
		{PkgPath: "/root/z", RelPath: "b.txt", Reason: "boom"},
		{PkgPath: "/root/a", RelPath: "a.txt", Reason: "boom"},
		{PkgPath: "/root/a", RelPath: "z.txt", Reason: "boom"},
	}
	err := DecideOutcome(found, map[string]bool{}, "/root")
	assert.Error(t, err)
	msg := err.Error()
	idxA1 := indexOf(msg, "a.txt")
	idxA2 := indexOf(msg, "z.txt")
	idxZ := indexOf(msg, "b.txt")
	assert.True(t, idxA1 < idxA2)
	assert.True(t, idxA2 < idxZ)
	assert.Contains(t, msg, AutoIgnoreNonKRMAnnotation)
	assert.Contains(t, msg, ".krmignore")
}

// TestDecideOutcome_OptedInPackageExcused verifies an opted-in
// package's non-KRM file doesn't block, while a non-opted-in one does.
func TestDecideOutcome_OptedInPackageExcused(t *testing.T) {
	found := []NonKRMFile{
		{PkgPath: "/root", RelPath: "blocked.yaml", Reason: "boom"},
		{PkgPath: "/root/sub", RelPath: "excused.yaml", Reason: "boom"},
	}
	optedIn := map[string]bool{"/root/sub": true}
	err := DecideOutcome(found, optedIn, "/root")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "blocked.yaml")
	assert.NotContains(t, err.Error(), "excused.yaml")
}

// TestDecideOutcome_NoBlockingFiles_ReturnsNil verifies an all-excused
// or empty found list returns no error.
func TestDecideOutcome_NoBlockingFiles_ReturnsNil(t *testing.T) {
	assert.NoError(t, DecideOutcome(nil, nil, "/root"))

	found := []NonKRMFile{{PkgPath: "/root", RelPath: "a.yaml", Reason: "boom"}}
	assert.NoError(t, DecideOutcome(found, map[string]bool{"/root": true}, "/root"))
}

// TestDecideOutcome_DisambiguatesSameNamedFilesAcrossSubpackages
// verifies the fix for the reviewer's ambiguity report: two
// subpackages each with a same-named non-KRM file must print
// distinguishable, root-relative paths, not both as just the bare
// filename.
func TestDecideOutcome_DisambiguatesSameNamedFilesAcrossSubpackages(t *testing.T) {
	found := []NonKRMFile{
		{PkgPath: "/root/apps/app1", RelPath: "values.yaml", Reason: "boom"},
		{PkgPath: "/root/apps/app2", RelPath: "values.yaml", Reason: "boom"},
	}
	err := DecideOutcome(found, map[string]bool{}, "/root")
	assert.Error(t, err)
	msg := err.Error()
	assert.Contains(t, msg, "apps/app1/values.yaml")
	assert.Contains(t, msg, "apps/app2/values.yaml")
}

func TestPackageOptedIn(t *testing.T) {
	assert.False(t, PackageOptedIn(nil), "nil Kptfile is never opted in")

	fsys := filesys.MakeFsInMemory()
	assert.NoError(t, fsys.Mkdir("/plain"))
	writeKptfileForTest(t, fsys, "/plain", "plain")
	plainPkg, err := pkg.New(fsys, "/plain")
	assert.NoError(t, err)
	plainKf, err := plainPkg.Kptfile()
	assert.NoError(t, err)
	assert.False(t, PackageOptedIn(plainKf))

	assert.NoError(t, fsys.Mkdir("/optedin"))
	writeOptedInKptfileForTest(t, fsys, "/optedin", "optedin")
	optedInPkg, err := pkg.New(fsys, "/optedin")
	assert.NoError(t, err)
	optedInKf, err := optedInPkg.Kptfile()
	assert.NoError(t, err)
	assert.True(t, PackageOptedIn(optedInKf))
}

func TestScan(t *testing.T) {
	t.Run("clean package: no error, nothing printed, nothing skipped", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeValidKRMForTest(t, fsys, dir)

		printf, printed := printfCollector()
		res, err := Scan(fsys, dir, printf)
		assert.NoError(t, err)
		assert.Empty(t, *printed)
		assert.Empty(t, res.SkippedFiles())
		assert.Contains(t, res.AllResources, dir)
	})

	t.Run("non-KRM file with no annotation blocks with an error", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeNonKRMForTest(t, fsys, dir, "bad.yaml")

		printf, _ := printfCollector()
		res, err := Scan(fsys, dir, printf)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "bad.yaml")
	})

	t.Run("annotated package excuses the non-KRM file and reports the skip", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeOptedInKptfileForTest(t, fsys, dir, "p")
		writeNonKRMForTest(t, fsys, dir, "bad.yaml")

		printf, printed := printfCollector()
		res, err := Scan(fsys, dir, printf)
		assert.NoError(t, err)
		if assert.Len(t, res.SkippedFiles(), 1) {
			assert.Equal(t, "bad.yaml", res.SkippedFiles()[0].RelPath)
		}
		if assert.NotEmpty(t, *printed) {
			assert.Contains(t, (*printed)[0], "bad.yaml")
		}
	})

	t.Run("non-KRM .json file still blocks: render/eval's real reader does read .json", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeNonKRMForTest(t, fsys, dir, "bad.json")

		printf, _ := printfCollector()
		res, err := Scan(fsys, dir, printf)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "bad.json")
	})
}

// TestScan_VsScanHonoringKrmignore pins the deliberate difference: fn
// render's executor still hydrates a subpackage a parent .krmignore
// excludes, so Scan must keep validating it. fn eval/source's readers
// skip it, so they use ScanHonoringKrmignore.
func TestScan_VsScanHonoringKrmignore(t *testing.T) {
	newFS := func() filesys.FileSystem {
		fsys := filesys.MakeFsInMemory()
		fixture := "/root/testdata/fixture"
		assert.NoError(t, fsys.MkdirAll(fixture))
		writeKptfileForTest(t, fsys, "/root", "root")
		assert.NoError(t, fsys.WriteFile("/root/.krmignore", []byte("testdata/\n")))
		writeKptfileForTest(t, fsys, fixture, "fixture")
		writeNonKRMForTest(t, fsys, fixture, "values.yaml")
		return fsys
	}
	printf, _ := printfCollector()

	_, err := Scan(newFS(), "/root", printf)
	if assert.Error(t, err, "render path must keep validating the ignored subpackage") {
		assert.Contains(t, err.Error(), "testdata/fixture/values.yaml")
	}

	res, err := ScanHonoringKrmignore(newFS(), "/root", printf)
	assert.NoError(t, err, "eval/source path must skip it, like their real reader")
	assert.NotNil(t, res)
}

// An ignored subpackage whose Kptfile can't be read must not fail
// fn eval/source (#4868); an unignored one still must.
func TestScanHonoringKrmignore_UnreadableKptfileInIgnoredSubpackage(t *testing.T) {
	const oldKptfile = "apiVersion: kpt.dev/v1alpha1\nkind: Kptfile\nmetadata:\n  name: fixture\n"
	newPkg := func(t *testing.T, ignore string) string {
		root := t.TempDir()
		for _, d := range []string{"testdata/fixture", "real/nested"} {
			assert.NoError(t, os.MkdirAll(filepath.Join(root, d), 0o700))
		}
		kptfile := func(dir, name string) {
			content := "apiVersion: kpt.dev/v1\nkind: Kptfile\nmetadata:\n  name: " + name + "\n"
			assert.NoError(t, os.WriteFile(filepath.Join(root, dir, "Kptfile"), []byte(content), 0o600))
		}
		kptfile(".", "root")
		kptfile("real", "real")
		kptfile("real/nested", "nested")
		assert.NoError(t, os.WriteFile(filepath.Join(root, ".krmignore"), []byte(ignore), 0o600))
		assert.NoError(t, os.WriteFile(filepath.Join(root, "testdata/fixture/Kptfile"), []byte(oldKptfile), 0o600))
		return root
	}
	fsys := filesys.FileSystemOrOnDisk{}
	printf, _ := printfCollector()

	root := newPkg(t, "testdata/\n")
	res, err := ScanHonoringKrmignore(fsys, root, printf)
	assert.NoError(t, err)
	if assert.NotNil(t, res) {
		assert.Contains(t, res.AllResources, filepath.Join(root, "real"))
		assert.Contains(t, res.AllResources, filepath.Join(root, "real", "nested"))
		assert.NotContains(t, res.AllResources, filepath.Join(root, "testdata", "fixture"))
	}

	_, err = ScanHonoringKrmignore(fsys, newPkg(t, "# nothing ignored\n"), printf)
	assert.Error(t, err, "an unignored subpackage with an unreadable Kptfile must still fail")

	// An empty Kptfile emits no YAML node, but reachability does not depend
	// on that: an unignored one still fails like before, while an ignored
	// one (empty, comment-only or invalid) is never read.
	root = newPkg(t, "testdata/\n")
	assert.NoError(t, os.WriteFile(filepath.Join(root, "real", "Kptfile"), nil, 0o600))
	_, err = ScanHonoringKrmignore(fsys, root, printf)
	assert.Error(t, err, "an unignored empty Kptfile must not be skipped")

	for name, content := range map[string]string{
		"empty":        "",
		"comment only": "# placeholder\n",
		"invalid YAML": "apiVersion: [unclosed\n",
	} {
		root = newPkg(t, "testdata/\n")
		assert.NoError(t, os.WriteFile(filepath.Join(root, "testdata/fixture/Kptfile"), []byte(content), 0o600))
		res, err = ScanHonoringKrmignore(fsys, root, printf)
		assert.NoError(t, err, "ignored %s Kptfile must not fail the scan", name)
		if assert.NotNil(t, res) {
			assert.NotContains(t, res.AllResources, filepath.Join(root, "testdata", "fixture"))
			assert.Contains(t, res.AllResources, filepath.Join(root, "real", "nested"))
		}
	}
}

func TestScanResult_NilReceiver_IsSafe(t *testing.T) {
	var res *ScanResult
	assert.Nil(t, res.SkippedFiles())
	assert.Nil(t, res.SkipFunc("/root"))
}

func TestScanResult_SkipFunc(t *testing.T) {
	res := &ScanResult{skipped: []NonKRMFile{
		{PkgPath: "/root/sub", RelPath: "values.yaml"},
	}}
	skip := res.SkipFunc("/root")
	assert.True(t, skip("sub/values.yaml"))
	assert.False(t, skip("sub/other.yaml"))
	assert.False(t, skip("values.yaml"))

	assert.Nil(t, (&ScanResult{}).SkipFunc("/root"), "no skipped files means no skip func needed")
}

func TestScanTree(t *testing.T) {
	t.Run("single package: non-KRM file found, resources captured", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeValidKRMForTest(t, fsys, dir)
		writeNonKRMForTest(t, fsys, dir, "bad.yaml")

		found, optedIn, allResources, err := ScanTree(fsys, dir, pkg.MatchAllKRM)
		assert.NoError(t, err)
		if assert.Len(t, found, 1) {
			assert.Equal(t, "bad.yaml", found[0].RelPath)
		}
		assert.False(t, optedIn[dir])
		assert.Contains(t, allResources, dir)
	})

	t.Run("subpackages are walked and each tracked by its own opt-in", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		writeValidKRMForTest(t, fsys, root)
		writeOptedInKptfileForTest(t, fsys, sub, "sub")
		writeNonKRMForTest(t, fsys, sub, "bad.yaml")

		found, optedIn, allResources, err := ScanTree(fsys, root, pkg.MatchAllKRM)
		assert.NoError(t, err)
		if assert.Len(t, found, 1) {
			assert.Equal(t, sub, found[0].PkgPath)
		}
		assert.False(t, optedIn[root])
		assert.True(t, optedIn[sub])
		assert.Contains(t, allResources, root)
		assert.Contains(t, allResources, sub)
	})

	t.Run("root .krmignore skips a subpackage under an ignored directory", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		fixture := "/root/testdata/fixture"
		assert.NoError(t, fsys.MkdirAll(fixture))
		writeKptfileForTest(t, fsys, root, "root")
		writeValidKRMForTest(t, fsys, root)
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("testdata/\n")))
		writeKptfileForTest(t, fsys, fixture, "fixture")
		writeNonKRMForTest(t, fsys, fixture, "values.yaml")

		found, _, allResources, err := scanTree(fsys, root, pkg.MatchAllKRM, true)
		assert.NoError(t, err)
		assert.Empty(t, found, "an ignored directory's subpackage must never be scanned")
		assert.NotContains(t, allResources, fixture)
	})

	t.Run("root .krmignore skips a directly ignored subpackage", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		ignored := "/root/ignored"
		assert.NoError(t, fsys.MkdirAll(ignored))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("ignored/\n")))
		writeKptfileForTest(t, fsys, ignored, "ignored")
		writeNonKRMForTest(t, fsys, ignored, "values.yaml")

		found, _, allResources, err := scanTree(fsys, root, pkg.MatchAllKRM, true)
		assert.NoError(t, err)
		assert.Empty(t, found)
		assert.NotContains(t, allResources, ignored)
	})

	t.Run("ignoring one sibling subpackage still reports a non-KRM file in another", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		ok := "/root/ok"
		skipme := "/root/skipme"
		assert.NoError(t, fsys.MkdirAll(ok))
		assert.NoError(t, fsys.MkdirAll(skipme))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("skipme/\n")))
		writeKptfileForTest(t, fsys, ok, "ok")
		writeNonKRMForTest(t, fsys, ok, "values.yaml")
		writeKptfileForTest(t, fsys, skipme, "skipme")
		writeNonKRMForTest(t, fsys, skipme, "values.yaml")

		found, _, _, err := scanTree(fsys, root, pkg.MatchAllKRM, true)
		assert.NoError(t, err)
		if assert.Len(t, found, 1, "pruning must be selective, not a blanket skip") {
			assert.Equal(t, ok, found[0].PkgPath)
		}
	})

	t.Run("a parent .krmignore file pattern does not reach into a non-ignored subpackage", func(t *testing.T) {
		// Matches the real fn reader: .krmignore covers only its own
		// package, so a subpackage's file is still scanned.
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("values.yaml\n")))
		writeKptfileForTest(t, fsys, sub, "sub")
		writeNonKRMForTest(t, fsys, sub, "values.yaml")

		found, _, _, err := scanTree(fsys, root, pkg.MatchAllKRM, true)
		assert.NoError(t, err)
		assert.Len(t, found, 1)
	})

	t.Run("bare directory with no root Kptfile is still scanned", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/bare"
		assert.NoError(t, fsys.Mkdir(dir))
		writeNonKRMForTest(t, fsys, dir, "bad.yaml")

		found, optedIn, _, err := ScanTree(fsys, dir, pkg.MatchAllKRM)
		assert.NoError(t, err)
		assert.Len(t, found, 1)
		assert.False(t, optedIn[dir])
	})

	t.Run("nonexistent target directory propagates an error", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		_, _, _, err := ScanTree(fsys, "/does/not/exist", pkg.MatchAllKRM)
		assert.Error(t, err)
	})

	t.Run("a candidate subpackage with an unparseable Kptfile is silently not discovered, not an error", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(sub, "Kptfile"), []byte("not: [valid, kptfile\n")))

		found, optedIn, allResources, err := ScanTree(fsys, root, pkg.MatchAllKRM)
		assert.NoError(t, err)
		assert.Empty(t, found)
		assert.Contains(t, allResources, root)
		assert.NotContains(t, allResources, sub, "an unparseable Kptfile means the directory is never recognized as a subpackage")
		assert.NotContains(t, optedIn, sub)
	})
}

func TestScanFlat(t *testing.T) {
	t.Run("root opt-in is reported regardless of where found files actually live", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeOptedInKptfileForTest(t, fsys, root, "root")
		writeNonKRMForTest(t, fsys, root, "root-bad.yaml")
		writeKptfileForTest(t, fsys, sub, "sub")
		writeNonKRMForTest(t, fsys, sub, "sub-bad.yaml")

		found, optedIn, allResources, err := ScanFlat(fsys, root)
		assert.NoError(t, err)
		assert.True(t, optedIn)
		assert.Len(t, found, 2)
		assert.NotEmpty(t, allResources)
	})

	t.Run("clean tree returns no found files", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeValidKRMForTest(t, fsys, dir)

		found, optedIn, _, err := ScanFlat(fsys, dir)
		assert.NoError(t, err)
		assert.False(t, optedIn)
		assert.Empty(t, found)
	})

	t.Run("non-KRM .json file is never flagged: the live reader never reads .json", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeValidKRMForTest(t, fsys, dir)
		writeNonKRMForTest(t, fsys, dir, "unrelated.json")

		found, optedIn, _, err := ScanFlat(fsys, dir)
		assert.NoError(t, err)
		assert.False(t, optedIn)
		assert.Empty(t, found)
	})
}

func TestScanFlatAndDecide(t *testing.T) {
	t.Run("blocking non-KRM file returns an error, nothing printed", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeNonKRMForTest(t, fsys, dir, "bad.yaml")

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, dir, printf)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "bad.yaml")
		assert.Empty(t, *printed)
	})

	t.Run("excused subpackage file is reported and skipped", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		writeOptedInKptfileForTest(t, fsys, sub, "sub")
		writeNonKRMForTest(t, fsys, sub, "bad.yaml")

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, root, printf)
		assert.NoError(t, err)
		if assert.Len(t, res.SkippedFiles(), 1) {
			assert.Equal(t, "bad.yaml", res.SkippedFiles()[0].RelPath)
		}
		assert.NotEmpty(t, *printed)
	})

	t.Run("clean tree returns an empty result, nothing printed", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeValidKRMForTest(t, fsys, dir)

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, dir, printf)
		assert.NoError(t, err)
		assert.Empty(t, res.SkippedFiles())
		assert.Empty(t, *printed)
	})

	t.Run("nameless local-config resource does not block", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		content := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n" +
			"  annotations:\n    config.kubernetes.io/local-config: \"true\"\n"
		assert.NoError(t, fsys.WriteFile(filepath.Join(dir, "lc.yaml"), []byte(content)))

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, dir, printf)
		assert.NoError(t, err)
		assert.Empty(t, res.SkippedFiles())
		assert.Empty(t, *printed)
	})

	t.Run("root .krmignore reaches into a subpackage file, same as the real flat reader", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("values.yaml\n")))
		writeKptfileForTest(t, fsys, sub, "sub")
		writeValidKRMForTest(t, fsys, sub)
		writeNonKRMForTest(t, fsys, sub, "values.yaml")

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, root, printf)
		assert.NoError(t, err, "root's .krmignore must cover sub/values.yaml, same as the real reader")
		assert.Empty(t, res.SkippedFiles())
		assert.Empty(t, *printed)
	})

	t.Run("root .krmignore excludes a whole directory holding a fixture Kptfile", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		testdata := "/root/testdata"
		assert.NoError(t, fsys.MkdirAll(testdata))
		writeKptfileForTest(t, fsys, root, "root")
		assert.NoError(t, fsys.WriteFile(filepath.Join(root, ".krmignore"), []byte("testdata/\n")))
		writeKptfileForTest(t, fsys, testdata, "fixture")
		writeNonKRMForTest(t, fsys, testdata, "values.yaml")

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, root, printf)
		assert.NoError(t, err, "the whole ignored directory must never be scanned, same as the real reader")
		assert.Empty(t, res.SkippedFiles())
		assert.Empty(t, *printed)
	})

	t.Run("AllResources includes subpackage resources too, matching the real reader's own flat read", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		root := "/root"
		sub := "/root/sub"
		assert.NoError(t, fsys.MkdirAll(sub))
		writeKptfileForTest(t, fsys, root, "root")
		writeValidKRMForTest(t, fsys, root)
		writeKptfileForTest(t, fsys, sub, "sub")
		writeValidKRMForTest(t, fsys, sub)

		printf, _ := printfCollector()
		res, err := ScanFlatAndDecide(fsys, root, printf)
		require.NoError(t, err)
		assert.Len(t, res.AllResources, 2, "both root's and sub's resource")
	})

	t.Run("non-KRM .json file does not block: the live reader never reads .json", func(t *testing.T) {
		fsys := filesys.MakeFsInMemory()
		dir := "/pkg"
		assert.NoError(t, fsys.Mkdir(dir))
		writeKptfileForTest(t, fsys, dir, "p")
		writeNonKRMForTest(t, fsys, dir, "unrelated.json")

		printf, printed := printfCollector()
		res, err := ScanFlatAndDecide(fsys, dir, printf)
		assert.NoError(t, err)
		assert.Empty(t, res.SkippedFiles())
		assert.Empty(t, *printed)
	})
}

func TestFlatScanResult_NilReceiver_IsSafe(t *testing.T) {
	var res *FlatScanResult
	assert.Nil(t, res.SkippedFiles())
	assert.Nil(t, res.SkipFunc("/root"))
}

func TestFlatScanResult_SkipFunc_ReRootsSubpackagePaths(t *testing.T) {
	res := &FlatScanResult{skipped: []NonKRMFile{
		{PkgPath: "/root/sub", RelPath: "values.yaml"},
	}}
	skip := res.SkipFunc("/root")
	assert.True(t, skip("sub/values.yaml"), "a subpackage file's skip path must be re-rooted against pkgRootPath")
	assert.False(t, skip("values.yaml"))

	assert.Nil(t, (&FlatScanResult{}).SkipFunc("/root"))
}

func TestCachedLocalResources(t *testing.T) {
	fsys := filesys.MakeFsInMemory()
	dir := "/pkg"
	assert.NoError(t, fsys.Mkdir(dir))
	writeKptfileForTest(t, fsys, dir, "p")
	writeValidKRMForTest(t, fsys, dir)

	p, err := pkg.New(fsys, dir)
	assert.NoError(t, err)

	t.Run("cache miss falls back to a real read", func(t *testing.T) {
		resources, err := CachedLocalResources(p, nil)
		assert.NoError(t, err)
		assert.NotEmpty(t, resources)
	})

	t.Run("cache hit returns the cached slice, not a fresh read", func(t *testing.T) {
		cache := map[string][]*yaml.RNode{p.UniquePath.String(): {}} // deliberately empty, unlike a real read
		resources, err := CachedLocalResources(p, cache)
		assert.NoError(t, err)
		assert.Empty(t, resources, "must return the cached (empty) slice, not re-read from disk")
	})
}

func TestPrintSkippedSummary(t *testing.T) {
	t.Run("nothing skipped: no-op", func(t *testing.T) {
		printf, printed := printfCollector()
		PrintSkippedSummary(printf, nil, nil)
		assert.Empty(t, *printed)
	})

	t.Run("multiple opted-in packages are printed once each, sorted by path", func(t *testing.T) {
		found := []NonKRMFile{
			{PkgPath: "/root/z", RelPath: "b.yaml"},
			{PkgPath: "/root/a", RelPath: "a.yaml"},
			{PkgPath: "/root/a", RelPath: "c.yaml"},
			{PkgPath: "/root/not-opted-in", RelPath: "skip-me.yaml"},
		}
		optedIn := map[string]bool{"/root/z": true, "/root/a": true}

		printf, printed := printfCollector()
		PrintSkippedSummary(printf, found, optedIn)

		if assert.Len(t, *printed, 2) {
			assert.Contains(t, (*printed)[0], "/root/a")
			assert.Contains(t, (*printed)[0], "a.yaml")
			assert.Contains(t, (*printed)[0], "c.yaml")
			assert.Contains(t, (*printed)[1], "/root/z")
			assert.Contains(t, (*printed)[1], "b.yaml")
		}
		for _, line := range *printed {
			assert.NotContains(t, line, "skip-me.yaml")
		}
	})
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
