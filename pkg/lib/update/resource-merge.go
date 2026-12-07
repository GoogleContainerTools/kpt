// Copyright 2019,2026 The kpt Authors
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

package update

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	ko "github.com/kptdev/kpt/api/kubeobject"
	"github.com/kptdev/kpt/pkg/lib/krmvalidate"
	pkgdiff "github.com/kptdev/kpt/pkg/lib/pkg/diff"
	"github.com/kptdev/kpt/pkg/lib/update/merge3"
	"sigs.k8s.io/kustomize/kyaml/pathutil"

	kptfilev1 "github.com/kptdev/kpt/api/kptfile/v1"
	"github.com/kptdev/kpt/pkg/kptfile/kptfileutil"
	"github.com/kptdev/kpt/pkg/lib/errors"
	"github.com/kptdev/kpt/pkg/lib/pkg"
	"github.com/kptdev/kpt/pkg/lib/update/updatetypes"
	"k8s.io/klog/v2"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"sigs.k8s.io/kustomize/kyaml/copyutil"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/sets"
	"sigs.k8s.io/yaml"
)

// ResourceMergeUpdater updates a package by fetching the original and updated source
// packages, and performing a 3-way merge of the Resources.
type ResourceMergeUpdater struct{}

var _ updatetypes.Updater = &ResourceMergeUpdater{}

func (u ResourceMergeUpdater) Update(options updatetypes.Options) error {
	const op errors.Op = "update.Update"
	if !options.IsRoot {
		hasChanges, err := PkgHasUpdatedUpstream(options.LocalPath, options.OriginPath)
		if err != nil {
			return errors.E(op, kptfilev1.UniquePath(options.LocalPath), err)
		}

		// If the upstream information in local has changed from origin, it
		// means the user had updated the package independently and we don't
		// want to override it.
		if hasChanges {
			return nil
		}
	}

	// Find all subpackages in local, upstream and original. They are sorted
	// in increasing order based on the depth of the subpackage relative to the
	// root package.
	subPkgPaths, err := pkg.FindSubpackagesForPaths(pkg.Local, true,
		options.LocalPath, options.UpdatedPath, options.OriginPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(options.LocalPath), err)
	}

	// Update each package and subpackage. Parent package is updated before
	// subpackages to make sure auto-setters can work correctly.
	for _, subPkgPath := range append([]string{"."}, subPkgPaths...) {
		options.IsRoot = options.IsRoot && subPkgPath == "."
		localSubPkgPath := filepath.Join(options.LocalPath, subPkgPath)
		updatedSubPkgPath := filepath.Join(options.UpdatedPath, subPkgPath)
		originalSubPkgPath := filepath.Join(options.OriginPath, subPkgPath)

		err := u.updatePackage(subPkgPath, localSubPkgPath, updatedSubPkgPath, originalSubPkgPath, options)
		if err != nil {
			return errors.E(op, kptfilev1.UniquePath(localSubPkgPath), err)
		}
	}
	return nil
}

// updatePackage updates the package in the location specified by localPath
// using the provided paths to the updated version of the package and the
// original version of the package.
func (u ResourceMergeUpdater) updatePackage(subPkgPath, localPath, updatedPath, originalPath string, options updatetypes.Options) error {
	const op errors.Op = "update.updatePackage"
	localExists, err := pkg.Exists(localPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	updatedExists, err := pkg.Exists(updatedPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	originalExists, err := pkg.Exists(originalPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	switch {
	// Check if subpackage has been added both in upstream and in local
	case !originalExists && localExists && updatedExists:
		return errors.E(op, kptfilev1.UniquePath(localPath),
			fmt.Errorf("subpackage %q added in both upstream and local", subPkgPath))
	// Package added in upstream
	case !originalExists && !localExists && updatedExists:
		if err := pkg.CopyPackage(updatedPath, localPath, !options.IsRoot, pkg.None); err != nil {
			return errors.E(op, kptfilev1.UniquePath(localPath), err)
		}
	// Package added locally
	case !originalExists && localExists && !updatedExists:
		break // No action needed.
	// Package deleted from both upstream and local
	case originalExists && !localExists && !updatedExists:
		break // No action needed.
	// Package deleted from local
	case originalExists && !localExists && updatedExists:
		break // In this case we assume the user knows what they are doing, so
		// we don't re-add the updated package from upstream.
	// Package deleted from upstream
	case originalExists && localExists && !updatedExists:
		// Check the diff. If there are local changes, we keep the subpackage.
		diff, err := pkgdiff.PkgDiff(originalPath, localPath)
		if err != nil {
			return errors.E(op, kptfilev1.UniquePath(localPath), err)
		}
		if diff.Len() == 0 {
			if err := os.RemoveAll(localPath); err != nil {
				return errors.E(op, kptfilev1.UniquePath(localPath), err)
			}
		}
	default:
		if err := u.mergePackage(localPath, updatedPath, originalPath, subPkgPath, options); err != nil {
			return errors.E(op, kptfilev1.UniquePath(localPath), err)
		}
	}
	return nil
}

// mergePackage merge a package. It does a 3-way merge by using the provided
// paths to the local, updated and original versions of the package.
func (u ResourceMergeUpdater) mergePackage(localPath, updatedPath, originalPath, _ string, options updatetypes.Options) error {
	const op errors.Op = "update.mergePackage"
	if err := kptfileutil.UpdateKptfile(localPath, updatedPath, originalPath, !options.IsRoot); err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}
	originalKos, updatedKos, destinationKos, err := collectKubeObjectsFromPackages(localPath, updatedPath, originalPath)
	if err != nil {
		return errors.E(op, err)
	}

	crdSchemas, err := getCrdSchemas(updatedKos, destinationKos)
	if err != nil {
		return err
	}

	mergedKos, err := merge3.Merge(
		originalKos, updatedKos, destinationKos, crdSchemas, options.PreserveNulls,
	)
	if err != nil {
		return err
	}

	err = writeResourcesToDirectory(localPath, mergedKos)
	if err != nil {
		return err
	}

	if err := ReplaceNonKRMFiles(updatedPath, originalPath, localPath); err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}
	return nil
}

func findExclusions(destPath string) ([]string, error) {
	var resultPaths []string
	paths, err := pathutil.DirsWithFile(destPath, kptfilev1.KptFileName, true)
	if err != nil {
		return resultPaths, err
	}

	for _, p := range paths {
		rel, err := filepath.Rel(destPath, p)
		if err != nil {
			return resultPaths, err
		}
		if rel == "." {
			continue
		}
		resultPaths = append(resultPaths, p)
	}
	return resultPaths, nil
}

// replaceNonKRMFiles replaces the non KRM files in localDir with the corresponding files in updatedDir,
// it also deletes non KRM files and sub dirs which are present in localDir and not in updatedDir
func ReplaceNonKRMFiles(updatedDir, originalDir, localDir string) error {
	const op errors.Op = "update.ReplaceNonKRMFiles"
	updatedSubDirs, updatedFiles, err := getSubDirsAndNonKrmFiles(updatedDir)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localDir), err)
	}

	originalSubDirs, originalFiles, err := getSubDirsAndNonKrmFiles(originalDir)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localDir), err)
	}

	localSubDirs, localFiles, err := getSubDirsAndNonKrmFiles(localDir)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localDir), err)
	}

	// identify all non KRM files modified locally, to leave them untouched
	locallyModifiedFiles := sets.String{}
	for _, file := range localFiles.List() {
		if !originalFiles.Has(file) {
			// new local file has been added
			locallyModifiedFiles.Insert(file)
			continue
		}
		same, err := compareFiles(filepath.Join(originalDir, file), filepath.Join(localDir, file))
		if err != nil {
			return errors.E(op, kptfilev1.UniquePath(localDir), err)
		}
		if !same {
			// local file has been modified
			locallyModifiedFiles.Insert(file)
			continue
		}

		// remove the file from local if it is not modified and is deleted from updated upstream
		if !updatedFiles.Has(file) {
			if err = os.Remove(filepath.Join(localDir, file)); err != nil {
				return errors.E(op, kptfilev1.UniquePath(localDir), err)
			}
		}
	}

	// make sure local has all sub-dirs present in updated
	for _, dir := range updatedSubDirs.List() {
		if err = os.MkdirAll(filepath.Join(localDir, dir), 0700); err != nil {
			return errors.E(op, kptfilev1.UniquePath(localDir), err)
		}
	}

	// replace all non KRM files in local with the ones in updated
	for _, file := range updatedFiles.List() {
		if locallyModifiedFiles.Has(file) {
			// skip syncing locally modified files
			continue
		}
		err = copyutil.SyncFile(filepath.Join(updatedDir, file), filepath.Join(localDir, file))
		if err != nil {
			return errors.E(op, kptfilev1.UniquePath(localDir), err)
		}
	}

	// delete all the empty dirs in local which are not in updated
	for _, dir := range localSubDirs.List() {
		if !updatedSubDirs.Has(dir) && originalSubDirs.Has(dir) {
			// removes only empty dirs
			os.Remove(filepath.Join(localDir, dir))
		}
	}

	return nil
}

// getSubDirsAndNonKrmFiles returns the list of all non git sub dirs and,
// non git+non KRM files in the root directory. Must classify a given
// file the same way PruningLocalPackageReader{ExcludeNonKRM: true} does.
func getSubDirsAndNonKrmFiles(root string) (sets.String, sets.String, error) {
	const op errors.Op = "update.getSubDirsAndNonKrmFiles"
	files := sets.String{}
	dirs := sets.String{}
	err := pkg.WalkPackage(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return errors.E(op, errors.IO, err)
		}

		if info.IsDir() {
			path = strings.TrimPrefix(path, root)
			if len(path) > 0 {
				dirs.Insert(path)
			}
			return nil
		}
		isKrm, err := isKrmFile(path)
		if err != nil {
			return errors.E(op, err)
		}
		if !isKrm {
			path = strings.TrimPrefix(path, root)
			if len(path) > 0 && !strings.Contains(path, ".git") {
				files.Insert(path)
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, errors.E(op, err)
	}
	return dirs, files, nil
}

var krmFilesGlob = append([]string{kptfilev1.KptFileName}, kio.DefaultMatch...)

// isKrmFile reports whether path's filename matches krmFilesGlob AND
// its content is valid KRM per krmvalidate.IsKRM().
//
// Parsed with DisableUnwrapping so a bare `kind: List` stays itself
// instead of being unwrapped into its items, matching how the real merge
// reader (kio.LocalPackageReader) classifies the same file.
func isKrmFile(path string) (bool, error) {
	const op errors.Op = "update.isKrmFile"
	matchesGlob := false
	for _, g := range krmFilesGlob {
		if match, err := filepath.Match(g, filepath.Base(path)); err != nil {
			return false, errors.E(op, err)
		} else if match {
			matchesGlob = true
			break
		}
	}
	if !matchesGlob {
		return false, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return false, errors.E(op, errors.IO, err)
	}
	nodes, err := (&kio.ByteReader{
		Reader:                bytes.NewReader(content),
		OmitReaderAnnotations: true,
		DisableUnwrapping:     true,
	}).Read()
	if err != nil {
		return false, nil
	}
	for _, name := range kptfilev1.RecognizedKustomizationFileNames() {
		if filepath.Base(path) == name {
			return true, nil
		}
	}
	for _, n := range nodes {
		if krmvalidate.IsKRM(n) != nil {
			return false, nil
		}
	}
	return true, nil
}

// compareFiles returns true if src file content is equal to dst file content
func compareFiles(src, dst string) (bool, error) {
	const op errors.Op = "update.compareFiles"
	b1, err := os.ReadFile(src)
	if err != nil {
		return false, errors.E(op, errors.IO, err)
	}
	b2, err := os.ReadFile(dst)
	if err != nil {
		return false, errors.E(op, errors.IO, err)
	}
	if bytes.Equal(b1, b2) {
		return true, nil
	}
	return false, nil
}

func collectKubeObjectsFromPackages(localPath, updatedPath, originalPath string) (ko.KubeObjects, ko.KubeObjects, ko.KubeObjects, error) {
	originalKos, err := loadResourcesFromDirectory(originalPath, "original")
	if err != nil {
		return nil, nil, nil, err
	}
	updatedKos, err := loadResourcesFromDirectory(updatedPath, "updated")
	if err != nil {
		return nil, nil, nil, err
	}
	destinationKos, err := loadResourcesFromDirectory(localPath, "dest")
	if err != nil {
		return nil, nil, nil, err
	}

	return originalKos, updatedKos, destinationKos, nil
}

func getCrdSchemas(updated ko.KubeObjects, destination ko.KubeObjects) ([]byte, error) {
	// TODO: these should probably be merged, destination will always override updated this way
	kubeobjects := slices.Concat(updated, destination)
	_, crdObjects := merge3.FilterCrds(kubeobjects)
	crdSchemas, err := merge3.SchemasFromCrdKubeObjects(crdObjects)
	if err != nil {
		klog.Errorf("An error occurred during CRD extraction: %v", err)
		return nil, nil
	}

	if len(crdSchemas) == 0 {
		return nil, nil
	}

	addSchemas := map[string]map[string]spec.Schema{
		"definitions": crdSchemas,
	}
	marshalledSchemas, err := yaml.Marshal(addSchemas)
	if err != nil {
		return nil, err
	}

	return marshalledSchemas, nil
}

func loadResourcesFromDirectory(directoryPath string, mergeSourceAnnotation string) (ko.KubeObjects, error) {
	exclusions, err := findExclusions(directoryPath)
	if err != nil {
		return nil, err
	}
	reader := PruningLocalPackageReader{
		LocalPackageReader: kio.LocalPackageReader{
			PackagePath:        directoryPath,
			IncludeSubpackages: false,
			SetAnnotations:     map[string]string{"config.kubernetes.io/merge-source": mergeSourceAnnotation},
			PackageFileName:    kptfilev1.KptFileName,
			PreserveSeqIndent:  true,
			WrapBareSeqNode:    true,
		},
		Exclusions:    exclusions,
		ExcludeNonKRM: true,
	}
	nodes, err := reader.Read()
	if err != nil {
		return nil, errors.E(kptfilev1.UniquePath(directoryPath), err)
	}
	return ko.MoveToKubeObjects(nodes), err
}

func writeResourcesToDirectory(destPath string, kubeObjects ko.KubeObjects) error {
	destWriter := &kio.LocalPackageReadWriter{
		PackagePath:        destPath,
		IncludeSubpackages: false,
		PackageFileName:    kptfilev1.KptFileName,
		SetAnnotations:     map[string]string{"config.kubernetes.io/merge-source": "dest"},
		PreserveSeqIndent:  true,
		WrapBareSeqNode:    true,
		// Skip non-KRM files so Write never deletes them as
		// "read but not in the output"; ReplaceNonKRMFiles owns them.
		FileSkipFunc: skipNonKrmFileFunc(destPath),
	}
	_, err := destWriter.Read()
	if err != nil {
		return errors.E(kptfilev1.UniquePath(destPath), err)
	}
	err = destWriter.Write(kubeObjects.CopyToResourceNodes())
	if err != nil {
		return err
	}
	return nil
}

// skipNonKrmFileFunc returns a FileSkipFunc matching isKrmFile's
// classification, for readers that need to leave non-KRM files alone.
func skipNonKrmFileFunc(root string) func(relPath string) bool {
	return func(relPath string) bool {
		isKrm, err := isKrmFile(filepath.Join(root, relPath))
		return err != nil || !isKrm
	}
}
