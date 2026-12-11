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

package kptfileutil

import (
	"bytes"
	goerrors "errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	kptfilev1 "github.com/kptdev/kpt/api/kptfile/v1"
	schema "github.com/kptdev/kpt/api/schema/v1"
	imageutils "github.com/kptdev/kpt/api/utils/image"
	"github.com/kptdev/kpt/pkg/lib/errors"
	gitutil "github.com/kptdev/kpt/pkg/lib/util/git"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/kustomize/kyaml/sets"
	"sigs.k8s.io/kustomize/kyaml/yaml"
	"sigs.k8s.io/kustomize/kyaml/yaml/merge3"
)

var DeprecatedKptfileVersions = []schema.GroupVersionKind{
	kptfilev1.KptFileGVK().GroupKind().WithVersion("v1alpha1"),
	kptfilev1.KptFileGVK().GroupKind().WithVersion("v1alpha2"),
}

var SupportedKptfileVersions = []schema.GroupVersionKind{
	kptfilev1.KptFileGVK(),
}

// KptfileError records errors regarding reading or parsing of a Kptfile.
type KptfileError struct {
	Path kptfilev1.UniquePath
	Err  error
}

func (k *KptfileError) Error() string {
	return fmt.Sprintf("error reading Kptfile at %q: %v", k.Path.String(), k.Err)
}

func (k *KptfileError) Unwrap() error {
	return k.Err
}

// DeprecatedKptfileError is an implementation of the error interface that is
// returned whenever kpt encounters a Kptfile using the legacy format.
type DeprecatedKptfileError struct {
	Version string
}

func (e *DeprecatedKptfileError) Error() string {
	return fmt.Sprintf("old resource version %q found in Kptfile", e.Version)
}

type UnknownKptfileResourceError struct {
	GVK schema.GroupVersionKind
}

func (e *UnknownKptfileResourceError) Error() string {
	return fmt.Sprintf("unknown resource type %q found in Kptfile", e.GVK.String())
}

func WriteFile(dir string, k any) error {
	const op errors.Op = "kptfileutil.WriteFile"
	b, err := marshalKptfile(k)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, kptfilev1.KptFileName)); err != nil && !goerrors.Is(err, os.ErrNotExist) {
		return errors.E(op, errors.IO, kptfilev1.UniquePath(dir), err)
	}

	// fyi: perm is ignored if the file already exists
	err = os.WriteFile(filepath.Join(dir, kptfilev1.KptFileName), b, 0600)
	if err != nil {
		return errors.E(op, errors.IO, kptfilev1.UniquePath(dir), err)
	}
	return nil
}

// WriteKptfileToFS writes a Kptfile to the given filesystem at the specified directory.
func WriteKptfileToFS(fs filesys.FileSystem, dir string, k any) error {
	const op errors.Op = "kptfileutil.WriteKptfileToFS"
	b, err := marshalKptfile(k)
	if err != nil {
		return err
	}
	err = fs.WriteFile(filepath.Join(dir, kptfilev1.KptFileName), b)
	if err != nil {
		return errors.E(op, errors.IO, kptfilev1.UniquePath(dir), err)
	}
	return nil
}

// marshalKptfile marshals a Kptfile struct to YAML bytes.
func marshalKptfile(k any) ([]byte, error) {
	return yaml.MarshalWithOptions(k, &yaml.EncoderOptions{SeqIndent: yaml.WideSequenceStyle})
}

// ValidateInventory returns true and a nil error if the passed inventory
// is valid; otherwiste, false and the reason the inventory is not valid
// is returned. A valid inventory must have a non-empty namespace, name,
// and id.
func ValidateInventory(inv *kptfilev1.Inventory) (bool, error) {
	const op errors.Op = "kptfileutil.ValidateInventory"
	if inv == nil {
		return false, errors.E(op, errors.MissingParam,
			fmt.Errorf("kptfile missing inventory section"))
	}
	// Validate the name, namespace, and inventory id
	if strings.TrimSpace(inv.Name) == "" {
		return false, errors.E(op, errors.MissingParam,
			fmt.Errorf("kptfile inventory empty name"))
	}
	if strings.TrimSpace(inv.Namespace) == "" {
		return false, errors.E(op, errors.MissingParam,
			fmt.Errorf("kptfile inventory empty namespace"))
	}
	if strings.TrimSpace(inv.InventoryID) == "" {
		return false, errors.E(op, errors.MissingParam,
			fmt.Errorf("kptfile inventory missing inventoryID"))
	}
	return true, nil
}

func Equal(kf1, kf2 *kptfilev1.KptFile) (bool, error) {
	const op errors.Op = "kptfileutil.Equal"
	kf1Bytes, err := yaml.Marshal(kf1)
	if err != nil {
		return false, errors.E(op, errors.YAML, err)
	}

	kf2Bytes, err := yaml.Marshal(kf2)
	if err != nil {
		return false, errors.E(op, errors.YAML, err)
	}

	return bytes.Equal(kf1Bytes, kf2Bytes), nil
}

// DefaultKptfile returns a new minimal Kptfile.
func DefaultKptfile(name string) *kptfilev1.KptFile {
	return &kptfilev1.KptFile{
		ResourceMeta: yaml.ResourceMeta{
			TypeMeta: yaml.TypeMeta{
				APIVersion: kptfilev1.TypeMeta.APIVersion,
				Kind:       kptfilev1.TypeMeta.Kind,
			},
			ObjectMeta: yaml.ObjectMeta{
				NameMeta: yaml.NameMeta{
					Name: name,
				},
			},
		},
	}
}

// readKptfileOrEmpty reads the Kptfile at the given path, returning an empty
// KptFile if the file does not exist. Any other error is returned as-is.
func readKptfileOrEmpty(path string) (*kptfilev1.KptFile, error) {
	kf, err := ReadKptfile(filesys.FileSystemOrOnDisk{}, path)
	if err != nil {
		if !goerrors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return &kptfilev1.KptFile{}, nil
	}
	return kf, nil
}

// UpdateKptfileWithoutOrigin updates the Kptfile in the package specified by
// localPath with values from the package specified by updatedPath using a 3-way
// merge strategy, but where origin does not have any values.
// If updateUpstream is true, the values from the upstream and upstreamLock
// sections will also be copied into local.
func UpdateKptfileWithoutOrigin(localPath, updatedPath string, updateUpstream bool) error {
	const op errors.Op = "kptfileutil.UpdateKptfileWithoutOrigin"
	localKf, err := readKptfileOrEmpty(localPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	updatedKf, err := readKptfileOrEmpty(updatedPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(updatedPath), err)
	}

	if err = MergeKptfiles(localKf, updatedKf, &kptfilev1.KptFile{}); err != nil {
		return err
	}

	if updateUpstream {
		updateUpstreamAndUpstreamLock(localKf, updatedKf)
	}

	if err = WriteFile(localPath, localKf); err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}
	return nil
}

// UpdateKptfile updates the Kptfile in the package specified by localPath with
// values from the packages specified in updatedPath using the package specified
// by originPath as the common ancestor.
// If updateUpstream is true, the values from the upstream and upstreamLock
// sections will also be copied into local.
func UpdateKptfile(localPath, updatedPath, originPath string, updateUpstream bool) error {
	const op errors.Op = "kptfileutil.UpdateKptfile"
	localKf, err := readKptfileOrEmpty(localPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	updatedKf, err := readKptfileOrEmpty(updatedPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	originKf, err := readKptfileOrEmpty(originPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	if err = MergeKptfiles(localKf, updatedKf, originKf); err != nil {
		return err
	}

	if updateUpstream {
		updateUpstreamAndUpstreamLock(localKf, updatedKf)
	}

	if err = WriteFile(localPath, localKf); err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}
	return nil
}

// ReplaceKptfile replaces the Kptfile at localPath with content from the
// package at updatedPath. Unlike UpdateKptfile, it does not perform a 3-way
// merge — it takes all content fields directly from the updated Kptfile.
// This is appropriate for update strategies that discard local changes
// (fast-forward, force-delete-replace).
// The package name and namespace from local are preserved. The inventory
// field is preserved if the updated Kptfile does not define one (since
// inventory is typically set locally by kpt live init).
func ReplaceKptfile(localPath, updatedPath string) error {
	const op errors.Op = "kptfileutil.ReplaceKptfile"
	localKf, err := readKptfileOrEmpty(localPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	updatedKf, err := readKptfileOrEmpty(updatedPath)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}

	// Take content fields directly from upstream.
	localKf.Annotations = updatedKf.Annotations
	localKf.Labels = updatedKf.Labels
	localKf.Info = updatedKf.Info
	localKf.Pipeline = updatedKf.Pipeline
	localKf.Status = updatedKf.Status

	// Preserve local inventory if upstream doesn't define one, since
	// inventory is typically set locally by kpt live init.
	if updatedKf.Inventory != nil {
		localKf.Inventory = updatedKf.Inventory
	}

	// Always update upstream tracking fields.
	updateUpstreamAndUpstreamLock(localKf, updatedKf)

	if err = WriteFile(localPath, localKf); err != nil {
		return errors.E(op, kptfilev1.UniquePath(localPath), err)
	}
	return nil
}

// UpdateUpstreamLockFromGit updates the upstreamLock of the package specified
// by path by using the values from spec. It will also populate the commit
// field in upstreamLock using the latest commit of the git repo given
// by spec.
func UpdateUpstreamLockFromGit(path string, spec *gitutil.RepoSpec) error {
	const op errors.Op = "kptfileutil.UpdateUpstreamLockFromGit"
	// read KptFile cloned with the package if it exists
	kpgfile, err := ReadKptfile(filesys.FileSystemOrOnDisk{}, path)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(path), err)
	}

	// populate the cloneFrom values so we know where the package came from
	kpgfile.UpstreamLock = &kptfilev1.Locator{
		Type: kptfilev1.GitOrigin,
		Git: &kptfilev1.GitLock{
			Repo:      spec.OrgRepo,
			Directory: spec.Path,
			Ref:       spec.Ref,
			Commit:    spec.Commit,
		},
	}
	err = WriteFile(path, kpgfile)
	if err != nil {
		return errors.E(op, kptfilev1.UniquePath(path), err)
	}
	return nil
}

// ReadKptfile reads the KptFile in the given pkg.
// TODO(droot): This method exists for current version of Kptfile.
// Need to reconcile with the team how we want to handle multiple versions
// of Kptfile in code. One option is to follow Kubernetes approach to
// have an internal version of Kptfile that all the code uses. In that case,
// we will have to implement pieces for IO/Conversion with right interfaces.
func ReadKptfile(fs filesys.FileSystem, p string) (*kptfilev1.KptFile, error) {
	f, err := fs.Open(filepath.Join(p, kptfilev1.KptFileName))
	if err != nil {
		return nil, &KptfileError{
			Path: kptfilev1.UniquePath(p),
			Err:  err,
		}
	}
	defer f.Close()

	kf, err := DecodeKptfile(f)
	if err != nil {
		return nil, &KptfileError{
			Path: kptfilev1.UniquePath(p),
			Err:  err,
		}
	}
	return kf, nil
}

func DecodeKptfile(in io.Reader) (*kptfilev1.KptFile, error) {
	kf := &kptfilev1.KptFile{}
	c, err := io.ReadAll(in)
	if err != nil {
		return kf, err
	}
	if err := checkKptfileVersion(c); err != nil {
		return kf, err
	}

	d := yaml.NewDecoder(bytes.NewBuffer(c))
	d.KnownFields(true)
	if err := d.Decode(kf); err != nil {
		return kf, err
	}
	return kf, nil
}

// checkKptfileVersion verifies the apiVersion and kind of the resource
// within the Kptfile. If the legacy version is found, the DeprecatedKptfileError
// is returned. If the currently supported apiVersion and kind is found, no
// error is returned.
func checkKptfileVersion(content []byte) error {
	r, err := yaml.Parse(string(content))
	if err != nil {
		return err
	}

	m, err := r.GetMeta()
	if err != nil {
		return err
	}

	kind := m.Kind
	gv, err := schema.ParseGroupVersion(m.APIVersion)
	if err != nil {
		return err
	}
	gvk := gv.WithKind(kind)

	switch {
	// If the resource type matches what we are looking for, just return nil.
	case isSupportedKptfileVersion(gvk):
		return nil
	// If the kind and group is correct and the version is a known deprecated
	// schema for the Kptfile, return DeprecatedKptfileError.
	case isDeprecatedKptfileVersion(gvk):
		return &DeprecatedKptfileError{
			Version: gv.Version,
		}
	// If the combination of group, version and kind are unknown to us, return
	// UnknownKptfileResourceError.
	default:
		return &UnknownKptfileResourceError{
			GVK: gv.WithKind(kind),
		}
	}
}

func isDeprecatedKptfileVersion(gvk schema.GroupVersionKind) bool {
	return slices.Contains(DeprecatedKptfileVersions, gvk)
}

func isSupportedKptfileVersion(gvk schema.GroupVersionKind) bool {
	return slices.Contains(SupportedKptfileVersions, gvk)
}

// MergeKptfiles merges the Kptfiles from various sources and updates localKf with output
// please refer to https://github.com/kptdev/kpt/blob/main/docs/design-docs/03-pipeline-merge.md
// for related design
func MergeKptfiles(localKf, updatedKf, originalKf *kptfilev1.KptFile) error {
	shouldAddSyntheticMergeName := shouldAddFnKey(localKf, updatedKf, originalKf)
	if shouldAddSyntheticMergeName {
		addNameForMerge(localKf, updatedKf, originalKf)
	}

	localBytes, err := yaml.Marshal(localKf)
	if err != nil {
		return err
	}

	updatedBytes, err := yaml.Marshal(updatedKf)
	if err != nil {
		return err
	}

	originalBytes, err := yaml.Marshal(originalKf)
	if err != nil {
		return err
	}

	mergedBytes, err := merge3.MergeStrings(string(localBytes), string(originalBytes), string(updatedBytes), true)
	if err != nil {
		return err
	}

	var mergedKf kptfilev1.KptFile
	err = yaml.Unmarshal([]byte(mergedBytes), &mergedKf)
	if err != nil {
		return err
	}

	if shouldAddSyntheticMergeName {
		removeFnKey(localKf, updatedKf, originalKf, &mergedKf)
	}

	// Copy the merged content into the local Kptfile struct. We don't copy
	// name, namespace, Upstream or UpstreamLock, since we don't want those
	// merged.
	localKf.Annotations = mergedKf.Annotations
	localKf.Labels = mergedKf.Labels
	localKf.Info = mergedKf.Info
	localKf.Pipeline = mergedKf.Pipeline
	localKf.Inventory = mergedKf.Inventory
	localKf.Status = mergedKf.Status
	return nil
}

// shouldAddFnKey returns true iff all the functions from all sources
// doesn't have name field set and there are no duplicate function declarations,
// it means the user is unaware of name field, and we use image name or exec field
// value as mergeKey instead of name in such cases
func shouldAddFnKey(kfs ...*kptfilev1.KptFile) bool {
	for _, kf := range kfs {
		if kf == nil || kf.Pipeline == nil {
			continue
		}
		if !shouldAddFnKeyUtil(kf.Pipeline.Mutators) || !shouldAddFnKeyUtil(kf.Pipeline.Validators) {
			return false
		}
	}
	return true
}

// shouldAddFnKeyUtil returns true iff all the functions from input list
// doesn't have name field set and there are no duplicate function declarations,
// it means the user is unaware of name field, and we use image name or exec field
// value as mergeKey instead of name in such cases
func shouldAddFnKeyUtil(fns []kptfilev1.Function) bool {
	keySet := sets.String{}
	for _, fn := range fns {
		if fn.Name != "" {
			return false
		}
		var key string
		if fn.Exec != "" {
			key = fn.Exec
		} else {
			key = imageMergeKey(fn.Image)
		}
		if keySet.Has(key) {
			return false
		}
		keySet.Insert(key)
	}
	return true
}

// imageMergeKey returns the function image without its tag or digest,
// keeping the port of the registry.
func imageMergeKey(image string) string {
	return imageutils.Parse(image).Repository()
}

// addNameForMerge adds name field for all the functions if empty
// name is primarily used as MergeKptfiles-key
func addNameForMerge(kfs ...*kptfilev1.KptFile) {
	for _, kf := range kfs {
		if kf == nil || kf.Pipeline == nil {
			continue
		}
		for i, mutator := range kf.Pipeline.Mutators {
			kf.Pipeline.Mutators[i] = addName(mutator)
		}
		for i, validator := range kf.Pipeline.Validators {
			kf.Pipeline.Validators[i] = addName(validator)
		}
	}
}

// addName adds name field to the input function if empty
// name is nothing but image name in this case as we use it as fall back mergeKey
func addName(fn kptfilev1.Function) kptfilev1.Function {
	if fn.Name != "" {
		return fn
	}
	var key string
	if fn.Exec != "" {
		key = fn.Exec
	} else {
		key = imageMergeKey(fn.Image)
	}
	fn.Name = fmt.Sprintf("_kpt-merge_%s", key)
	return fn
}

// removeFnKey remove the synthesized function name field before writing
func removeFnKey(kfs ...*kptfilev1.KptFile) {
	for _, kf := range kfs {
		if kf == nil || kf.Pipeline == nil {
			continue
		}
		for i := range kf.Pipeline.Mutators {
			if strings.HasPrefix(kf.Pipeline.Mutators[i].Name, "_kpt-merge_") {
				kf.Pipeline.Mutators[i].Name = ""
			}
		}
		for i := range kf.Pipeline.Validators {
			if strings.HasPrefix(kf.Pipeline.Validators[i].Name, "_kpt-merge_") {
				kf.Pipeline.Validators[i].Name = ""
			}
		}
	}
}

func updateUpstreamAndUpstreamLock(localKf, updatedKf *kptfilev1.KptFile) {
	preserveNulls := localKf != nil && localKf.Upstream != nil && localKf.Upstream.PreserveNulls

	if updatedKf.Upstream != nil {
		localKf.Upstream = updatedKf.Upstream
	}

	if localKf.Upstream != nil {
		localKf.Upstream.PreserveNulls = preserveNulls
	}

	if updatedKf.UpstreamLock != nil {
		localKf.UpstreamLock = updatedKf.UpstreamLock
	}
}
