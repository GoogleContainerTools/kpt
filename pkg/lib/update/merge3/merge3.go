// Copyright 2025,2026 The kpt Authors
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

package merge3

import (
	"sync"

	ko "github.com/kptdev/kpt/api/kubeobject"
	pkgerrors "github.com/pkg/errors"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/kio/filters"
	"sigs.k8s.io/kustomize/kyaml/openapi"
)

// openapiMu serializes access to kyaml's global OpenAPI schema registry across
// concurrent Merge calls so per-merge CRD schemas stay isolated.
var openapiMu sync.Mutex

// Merge performs a 3-way merge of original, updated and destination resources.
func Merge(original, updated, destination ko.KubeObjects, additionalSchemas []byte, preserveNulls bool) (ko.KubeObjects, error) {
	openapiMu.Lock()
	defer openapiMu.Unlock()

	// Isolate kyaml's global OpenAPI registry per merge so CRD schemas from one
	// package never leak into subsequent merges (including merges with no CRDs).
	openapi.ResetOpenAPI()
	defer openapi.ResetOpenAPI()

	if additionalSchemas != nil {
		if err := openapi.AddSchema(additionalSchemas); err != nil {
			return nil, pkgerrors.Wrap(err, "error adding schema")
		}
	}
	o, u, d := original.CopyToResourceNodes(), updated.CopyToResourceNodes(), destination.CopyToResourceNodes()

	tl := tuples{matcher: &resourceMergeMatcher{}, preserveNulls: preserveNulls}
	for i := range o {
		if err := tl.addOriginal(o[i]); err != nil {
			return nil, err
		}
	}
	for i := range u {
		if err := tl.addUpdated(u[i]); err != nil {
			return nil, err
		}
	}
	for i := range d {
		if err := tl.addDest(d[i]); err != nil {
			return nil, err
		}
	}
	merged, err := MergeTuples(tl)
	if err != nil {
		return nil, err
	}
	return ko.MoveToKubeObjects(merged), nil
}

func MergeTuples(tl tuples) (kio.ResourceNodeSlice, error) {
	var output kio.ResourceNodeSlice
	for i := range tl.tuplelist {
		t := tl.tuplelist[i]
		strategy := GetHandlingStrategy(t.original, t.updated, t.dest)
		switch strategy {
		case filters.Merge:
			node, err := t.merge()
			if err != nil {
				return nil, err
			}
			if node != nil {
				output = append(output, node)
			}
		case filters.KeepDest:
			output = append(output, t.dest)
		case filters.KeepUpdated:
			output = append(output, t.updated)
		case filters.KeepOriginal:
			output = append(output, t.original)
		case filters.Skip:
			// do nothing
		}
	}
	return output, nil
}
