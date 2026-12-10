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

package update

import (
	"strings"
	"testing"

	ko "github.com/kptdev/kpt/api/kubeobject"
	"github.com/stretchr/testify/require"
)

func TestGetCrdSchemas(t *testing.T) {
	const upstreamCRD = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: widgets.example.com
spec:
  group: example.com
  scope: Namespaced
  names:
    kind: Widget
    plural: widgets
  versions:
  - name: v1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        description: upstream schema
`
	updated, err := ko.ParseKubeObjects([]byte(upstreamCRD))
	require.NoError(t, err)
	destination, err := ko.ParseKubeObjects([]byte(strings.Replace(upstreamCRD, "upstream schema", "local schema", 1)))
	require.NoError(t, err)

	for _, tc := range []struct {
		name        string
		destination ko.KubeObjects
		description string
	}{
		{name: "upstream only", description: "upstream schema"},
		{name: "destination overrides upstream", destination: destination, description: "local schema"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := getCrdSchemas(updated, tc.destination)
			require.NoError(t, err)

			require.Contains(t, string(data), "example.com.v1.Widget:")
			require.Contains(t, string(data), "description: "+tc.description)
		})
	}
}
