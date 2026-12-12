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

// Package pipeline provides struct definitions for Pipeline and utility
// methods to read and write a pipeline resource.
package runtime

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	fnresultv1 "github.com/kptdev/kpt/api/fnresult/v1"
	kptfilev1 "github.com/kptdev/kpt/api/kptfile/v1"
	"github.com/kptdev/kpt/api/runneroptions"
	apiutils "github.com/kptdev/kpt/api/utils"
	"github.com/kptdev/kpt/pkg/printer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/fn/runtime/runtimeutil"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func TestFunctionConfig(t *testing.T) {
	type input struct {
		name              string
		fn                kptfilev1.Function
		configFileContent string
		expected          string
	}

	cases := []input{
		{
			name:     "no config",
			fn:       kptfilev1.Function{},
			expected: "",
		},
		{
			name: "file config",
			fn:   kptfilev1.Function{},
			configFileContent: `apiVersion: cft.dev/v1alpha1
kind: ResourceHierarchy
metadata:
  name: root-hierarchy
  namespace: hierarchy`,
			expected: `apiVersion: cft.dev/v1alpha1
kind: ResourceHierarchy
metadata:
  name: root-hierarchy
  namespace: hierarchy
`,
		},
		{
			name: "map config",
			fn: kptfilev1.Function{
				ConfigMap: map[string]string{
					"foo": "bar",
				},
			},
			expected: `apiVersion: v1
kind: ConfigMap
metadata:
  name: function-input
data: {foo: bar}
`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.configFileContent != "" {
				tmp, err := os.CreateTemp("", "kpt-pipeline-*")
				assert.NoError(t, err, "unexpected error")
				_, err = tmp.WriteString(c.configFileContent)
				assert.NoError(t, err, "unexpected error")
				c.fn.ConfigPath = filepath.Base(tmp.Name())
			}
			fsys := filesys.MakeFsOnDisk()
			cn, err := newFnConfig(fsys, &c.fn, kptfilev1.UniquePath(os.TempDir()))
			assert.NoError(t, err, "unexpected error")
			actual, err := cn.String()
			assert.NoError(t, err, "unexpected error")
			assert.Equal(t, c.expected, actual, "unexpected result")
		})
	}
}
func TestSingleLineFormatter(t *testing.T) {
	type testcase struct {
		sf       *apiutils.SingleLineFormatter
		expected string
	}

	testcases := map[string]testcase{
		"single line without quotes and comma separator": {
			sf: &apiutils.SingleLineFormatter{
				Title:     "Summary",
				Lines:     []string{"line1", "line2", "line3"},
				UseQuote:  false,
				Separator: ", ",
			},
			expected: "Summary:\nline1, line2, line3",
		},
		"single line with quotes and space separator": {
			sf: &apiutils.SingleLineFormatter{
				Title:     "Summary",
				Lines:     []string{"line1", "line2", "line3"},
				UseQuote:  true,
				Separator: " ",
			},
			expected: "Summary:\n\"line1\" \"line2\" \"line3\"",
		},
		"single line with newline suppression": {
			sf: &apiutils.SingleLineFormatter{
				Title:     "Summary",
				Lines:     []string{"line1\n", "line2\nextra", "line3"},
				UseQuote:  false,
				Separator: ", ",
			},
			expected: "Summary:\nline1, line2 extra, line3",
		},
		"empty lines": {
			sf: &apiutils.SingleLineFormatter{
				Title:     "Empty",
				Lines:     []string{},
				UseQuote:  false,
				Separator: ", ",
			},
			expected: "Empty:\n",
		},
	}

	for name, c := range testcases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.expected, c.sf.String())
		})
	}
}

func TestEnforcePathInvariants(t *testing.T) {
	tests := map[string]struct {
		input       string // input
		expectedErr string // expected result
	}{
		"duplicate": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/custom.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/custom.yaml'
    config.kubernetes.io/index: '0'
`,
			expectedErr: `resource at path "my/path/custom.yaml" and index "0" already exists`,
		},
		"duplicate with `./` prefix": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/custom.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: './my/path/custom.yaml'
    config.kubernetes.io/index: '0'
`,
			expectedErr: `resource at path "my/path/custom.yaml" and index "0" already exists`,
		},
		"duplicate path, not index": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/custom.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/custom.yaml'
    config.kubernetes.io/index: '1'
`,
		},
		"duplicate index, not path": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/a.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '0'
`,
		},
		"larger number of resources with duplicate": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/a.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/a.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '2'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/c.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/c.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '1'
`,
			expectedErr: `resource at path "my/path/b.yaml" and index "1" already exists`,
		},
		"larger number of resources without duplicates": {
			input: `apiVersion: v1
kind: Custom
metadata:
  name: a
  annotations:
    config.kubernetes.io/path: 'my/path/a.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/a.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '2'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/c.yaml'
    config.kubernetes.io/index: '0'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/c.yaml'
    config.kubernetes.io/index: '1'
---
apiVersion: v1
kind: Custom
metadata:
  name: b
  annotations:
    config.kubernetes.io/path: 'my/path/b.yaml'
    config.kubernetes.io/index: '3'
`,
		},

		"no error": {
			input: `
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: my-stateful-set
  annotations:
    config.kubernetes.io/path: my-stateful-set.yaml
spec:
  replicas: 3
`,
		},
		"with ../ prefix": {
			input: `
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: my-stateful-set
  annotations:
    config.kubernetes.io/path: ../my-stateful-set.yaml
spec:
  replicas: 3

`,
			expectedErr: "function must not modify resources outside of package: resource has path ../my-stateful-set.yaml",
		},
		"with nested ../ in path": {
			input: `
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: my-stateful-set
  annotations:
    config.kubernetes.io/path: a/b/../../../my-stateful-set.yaml
spec:
  replicas: 3
`,
			expectedErr: "function must not modify resources outside of package: resource has path a/b/../../../my-stateful-set.yaml",
		},
	}
	for _, tc := range tests {
		out := &bytes.Buffer{}
		r := kio.ByteReadWriter{
			Reader:                bytes.NewBufferString(tc.input),
			Writer:                out,
			KeepReaderAnnotations: true,
			OmitReaderAnnotations: true,
			WrapBareSeqNode:       true,
		}
		n, err := r.Read()
		if err != nil {
			t.FailNow()
		}
		err = enforcePathInvariants(n)
		if err != nil && tc.expectedErr == "" {
			t.Errorf("unexpected error %s", err.Error())
			t.FailNow()
		}
		if tc.expectedErr != "" && err == nil {
			t.Errorf("expected error %s", tc.expectedErr)
			t.FailNow()
		}
		if tc.expectedErr != "" && !strings.Contains(err.Error(), tc.expectedErr) {
			t.Errorf("wanted error %s, got %s", tc.expectedErr, err.Error())
			t.FailNow()
		}
	}
}

func TestGetResourceRefMetadata(t *testing.T) {
	tests := map[string]struct {
		input    string // input
		expected string // expected result
	}{
		"new format with name": {
			input: `
message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
field:
  path: selector
file:
  path: resources.yaml
`,
			expected: `message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
field:
  path: selector
file:
  path: resources.yaml
`,
		},
		"new format with namespace": {
			input: `
message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
  namespace: my-namespace
field:
  path: selector
file:
  path: resources.yaml
`,
			expected: `message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
  namespace: my-namespace
field:
  path: selector
file:
  path: resources.yaml
`,
		},
		"old format with name": {
			input: `
message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  metadata:
    name: nginx-deployment
field:
  path: selector
file:
  path: resources.yaml
`,
			expected: `message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
field:
  path: selector
file:
  path: resources.yaml
`,
		},
		"old format with namespace": {
			input: `
message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  metadata:
    name: nginx-deployment
    namespace: my-namespace
field:
  path: selector
file:
  path: resources.yaml
`,
			expected: `message: selector is required
severity: error
resourceRef:
  apiVersion: apps/v1
  kind: Deployment
  name: nginx-deployment
  namespace: my-namespace
field:
  path: selector
file:
  path: resources.yaml
`,
		},
		"no resourceRef": {
			input: `
message: selector is required
severity: error
field:
  path: selector
file:
  path: resources.yaml
`,
			expected: `message: selector is required
severity: error
field:
  path: selector
file:
  path: resources.yaml
`,
		},
	}
	for _, tc := range tests {
		yml, err := yaml.Parse(tc.input)
		assert.NoError(t, err)

		result := &fnresultv1.ResultItem{}
		err = yaml.Unmarshal([]byte(tc.input), result)
		assert.NoError(t, err)
		assert.NoError(t, populateResourceRef(yml, result))

		out, err := yaml.Marshal(result)
		assert.NoError(t, err)
		assert.Equal(t, tc.expected, string(out))
	}
}

func TestPrintFnStderr(t *testing.T) {
	tests := map[string]struct {
		input          string // input
		truncateOutput bool   // whether to truncate output
		expected       string // expected result
	}{
		"no output": {
			input:          ``,
			truncateOutput: true,
			expected:       ``,
		},
		"truncated output": {
			input: `0
1
2
3
4
5`,
			truncateOutput: true,
			expected:       "  Stderr:\n    0\n    1\n    2\n    3\n    4\n    5\n",
		},
		"non-truncated output": {
			input: `0
1
2
3
4
5`,
			truncateOutput: false,
			expected:       "  Stderr:\n    0\n    1\n    2\n    3\n    4\n    5\n",
		},
	}
	cleanupFunc := func() func() {
		origTruncateOutput := printer.TruncateOutput
		return func() {
			printer.TruncateOutput = origTruncateOutput
		}
	}()
	defer cleanupFunc()
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			printer.TruncateOutput = tc.truncateOutput
			out := &bytes.Buffer{}
			err := &bytes.Buffer{}
			ctx := printer.WithContext(context.Background(), printer.New(out, err))

			printFnStderr(ctx, tc.input)

			assert.Equal(t, tc.expected, err.String())
			assert.Equal(t, "", out.String())
		})
	}
}

func TestRunnerOptions_InitDefaults(t *testing.T) {
	tests := map[string]struct {
		prefix string
	}{
		"empty":             {prefix: ""},
		"trailing_slash":    {prefix: "example.org/kpt-fn/"},
		"no_trailing_slash": {prefix: "example.org/kpt-fn"},
	}

	const fnName = "my-krm-function"

	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			opts := &runneroptions.RunnerOptions{}
			opts.InitDefaults(tc.prefix)

			result := opts.ResolveToImage(fnName)
			assert.Equal(t, getExpectedPrefix(tc.prefix)+fnName, result)
		})
	}
}

func getExpectedPrefix(prefix string) string {
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		return prefix + "/"
	}
	return prefix
}

func TestHasTagOrDigest(t *testing.T) {
	tests := []struct {
		name  string
		image string
		want  bool
	}{
		// With explicit tag
		{"tag", "nginx:1.25", true},
		{"latest tag", "nginx:latest", true},
		{"full path with tag", "ghcr.io/kptdev/krm-functions-catalog/set-labels:v0.1.5", true},

		// With digest
		{"digest only", "nginx@sha256:abc123", true},
		{"full path with digest", "ghcr.io/kptdev/krm-functions-catalog/set-labels@sha256:abc123", true},
		{"tag and digest", "nginx:1.25@sha256:abc123", true},

		// Without tag or digest
		{"bare image", "nginx", false},
		{"full path no tag", "ghcr.io/kptdev/krm-functions-catalog/set-labels", false},
		{"two-part no tag", "library/nginx", false},

		// Registry with port (should not confuse port colon with tag colon)
		{"registry port no tag", "localhost:5000/myimage", false},
		{"registry port with tag", "localhost:5000/myimage:v1", true},
		{"registry port with digest", "localhost:5000/myimage@sha256:abc123", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasTagOrDigest(tt.image); got != tt.want {
				t.Errorf("hasTagOrDigest(%q) = %v, want %v", tt.image, got, tt.want)
			}
		})
	}
}

func TestMigrateLegacyResults(t *testing.T) {
	testCases := map[string]struct {
		input    string
		expected []fnresultv1.ResultItem
	}{
		"no field or resourceRef": {
			input: `
name: "apply-setters"
items:
  - severity: info
    message: test
`,
			expected: []fnresultv1.ResultItem{
				{
					Severity: framework.Info,
					Message:  "test",
				},
			},
		},
		"int suggestedValue": {
			input: `
name: "apply-setters"
items:
  - severity: info
    message: test
    field:
      path: ".spec.replicas"
      currentValue: 0
      suggestedValue: 3
`,
			expected: []fnresultv1.ResultItem{
				{
					Severity: framework.Info,
					Message:  "test",
					Field: &fnresultv1.Field{
						Path:          ".spec.replicas",
						CurrentValue:  "0",
						ProposedValue: "3",
					},
				},
			},
		},
		"complex suggestedValue": {
			input: `
name: "apply-setters"
items:
  - severity: info
    message: test
    field:
      path: ".spec.containers[0].resources"
      currentValue:
        requests:
          memory: 512Mi
          cpu: 1000m
      suggestedValue:
        requests:
          memory: 1Gi
          cpu: 1
`,
			expected: []fnresultv1.ResultItem{
				{
					Severity: framework.Info,
					Message:  "test",
					Field: &fnresultv1.Field{
						Path: ".spec.containers[0].resources",
						CurrentValue: `requests:
  memory: 512Mi
  cpu: 1000m`,
						ProposedValue: `requests:
  memory: 1Gi
  cpu: 1`,
					},
				},
			},
		},
		"resourceRef": {
			input: `
name: "apply-setters"
items:
  - severity: info
    message: test
    resourceRef:
      metadata:
        name: test-deployment
        namespace: test-namespace
`,
			expected: []fnresultv1.ResultItem{
				{
					Severity: framework.Info,
					Message:  "test",
					ResourceRef: &yaml.ResourceIdentifier{
						NameMeta: yaml.NameMeta{
							Name:      "test-deployment",
							Namespace: "test-namespace",
						},
					},
				},
			},
		},
		"non-legacy": {
			input: `
- severity: info
  message: test
  field:
    path: ".spec.replicas"
    proposedValue: 3
    currentValue: 0
  resourceRef:
    name: test-deployment
    namespace: test-namespace
    apiVersion: apps/v1
    kind: Deployment
`,
			expected: []fnresultv1.ResultItem{
				{
					Severity: framework.Info,
					Message:  "test",
					ResourceRef: &yaml.ResourceIdentifier{
						NameMeta: yaml.NameMeta{
							Name:      "test-deployment",
							Namespace: "test-namespace",
						},
						TypeMeta: yaml.TypeMeta{
							APIVersion: "apps/v1",
							Kind:       "Deployment",
						},
					},
					Field: &fnresultv1.Field{
						Path:          ".spec.replicas",
						CurrentValue:  "0",
						ProposedValue: "3",
					},
				},
			},
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			expected := &fnresultv1.Result{
				Results: tc.expected,
			}
			actual := &fnresultv1.Result{}
			rnode, err := yaml.Parse(tc.input)
			require.NoError(t, err)

			err = parseStructuredResult(rnode, actual)
			require.NoError(t, err)
			assert.Equal(t, expected, actual)
		})
	}
}

func TestBaseNameAndTag(t *testing.T) {
	const digest = "sha256:7d89a74f106241391f687fc2985c8e6de597bb21f0d0014def5edc730618d9cc"
	testCases := map[string]struct {
		input        string
		expectedName string
		expectedTag  string
	}{
		"just basename": {
			input:        "apply-setters",
			expectedName: "apply-setters",
		},
		"basename and tag": {
			input:        "apply-setters:v0.2.3",
			expectedName: "apply-setters",
			expectedTag:  "v0.2.3",
		},
		"with registry, no tag": {
			input:        runneroptions.GHCRImagePrefix + "/apply-setters",
			expectedName: "apply-setters",
		},
		"with registry, with tag": {
			input:        runneroptions.GHCRImagePrefix + "/apply-setters:v0.2.3",
			expectedName: "apply-setters",
			expectedTag:  "v0.2.3",
		},
		"with digest, no tag": {
			input:        "apply-setters@" + digest,
			expectedName: "apply-setters",
		},
		"with digest, with tag": {
			input:        "apply-setters:v0.2.3@" + digest,
			expectedName: "apply-setters",
			expectedTag:  "v0.2.3",
		},
		"fully qualified": {
			input:        runneroptions.GHCRImagePrefix + "/apply-setters:v0.2.3@" + digest,
			expectedName: "apply-setters",
			expectedTag:  "v0.2.3",
		},
		"executable path": {
			input:        "/usr/bin/apply-setters",
			expectedName: "apply-setters",
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			baseName, tag := baseNameAndTag(tc.input)
			assert.Equal(t, tc.expectedName, baseName)
			assert.Equal(t, tc.expectedTag, tag)
		})
	}
}

func TestResolveConfigRef(t *testing.T) {
	// Helper to create a resource RNode from YAML.
	makeResource := func(t *testing.T, y string) *yaml.RNode {
		t.Helper()
		node, err := yaml.Parse(y)
		require.NoError(t, err)
		return node
	}

	resources := []*yaml.RNode{
		makeResource(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-config
data:
  namespace: production
`),
		makeResource(t, `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app
  namespace: default
spec:
  replicas: 3
`),
		makeResource(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: other-config
  namespace: staging
data:
  key: value
`),
	}

	tests := []struct {
		name       string
		ref        *kptfilev1.ResourceReference
		expectName string
		expectErr  string
	}{
		{
			name: "match by kind and name",
			ref: &kptfilev1.ResourceReference{
				Kind: "ConfigMap",
				Name: "my-config",
			},
			expectName: "my-config",
		},
		{
			name: "match by apiVersion, kind, and name",
			ref: &kptfilev1.ResourceReference{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       "my-app",
			},
			expectName: "my-app",
		},
		{
			name: "match with namespace filter",
			ref: &kptfilev1.ResourceReference{
				Kind:      "ConfigMap",
				Name:      "other-config",
				Namespace: "staging",
			},
			expectName: "other-config",
		},
		{
			name: "no match - wrong name",
			ref: &kptfilev1.ResourceReference{
				Kind: "ConfigMap",
				Name: "nonexistent",
			},
			expectErr: `configRef: resource ConfigMap "nonexistent" not found in package`,
		},
		{
			name: "no match - wrong kind",
			ref: &kptfilev1.ResourceReference{
				Kind: "Secret",
				Name: "my-config",
			},
			expectErr: `configRef: resource Secret "my-config" not found in package`,
		},
		{
			name: "no match - apiVersion mismatch",
			ref: &kptfilev1.ResourceReference{
				APIVersion: "v2",
				Kind:       "ConfigMap",
				Name:       "my-config",
			},
			expectErr: `configRef: resource v2/ConfigMap "my-config" not found in package`,
		},
		{
			name: "no match - namespace mismatch",
			ref: &kptfilev1.ResourceReference{
				Kind:      "ConfigMap",
				Name:      "other-config",
				Namespace: "production",
			},
			expectErr: `configRef: resource ConfigMap "other-config" in namespace "production" not found in package`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ResolveConfigRef(tc.ref, "", resources)
			if tc.expectErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.expectErr)
				return
			}
			require.NoError(t, err)
			meta, err := result.GetMeta()
			require.NoError(t, err)
			assert.Equal(t, tc.expectName, meta.Name)
		})
	}
}

func TestResolveConfigRef_MultipleMatches(t *testing.T) {
	makeResource := func(t *testing.T, y string) *yaml.RNode {
		t.Helper()
		node, err := yaml.Parse(y)
		require.NoError(t, err)
		return node
	}

	// Two ConfigMaps with the same name but different namespaces
	resources := []*yaml.RNode{
		makeResource(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-config
  namespace: ns-a
data:
  key: a
`),
		makeResource(t, `
apiVersion: v1
kind: ConfigMap
metadata:
  name: my-config
  namespace: ns-b
data:
  key: b
`),
	}

	t.Run("ambiguous match without namespace", func(t *testing.T) {
		ref := &kptfilev1.ResourceReference{
			Kind: "ConfigMap",
			Name: "my-config",
		}
		_, err := ResolveConfigRef(ref, "", resources)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "matched 2 resources")
	})

	t.Run("disambiguate with namespace", func(t *testing.T) {
		ref := &kptfilev1.ResourceReference{
			Kind:      "ConfigMap",
			Name:      "my-config",
			Namespace: "ns-b",
		}
		result, err := ResolveConfigRef(ref, "", resources)
		require.NoError(t, err)
		meta, err := result.GetMeta()
		require.NoError(t, err)
		assert.Equal(t, "ns-b", meta.Namespace)
	})
}

func TestPrintFnResult(t *testing.T) {
	results := []fnresultv1.ResultItem{
		{Severity: framework.Info, Message: "first"},
		{Severity: framework.Error, Message: "second"},
	}

	tests := map[string]struct {
		results   []fnresultv1.ResultItem
		separator string
		expected  string
	}{
		"no results produces no output": {
			results:   nil,
			separator: "",
			expected:  "",
		},
		"empty separator preserves newline output": {
			results:   results,
			separator: "",
			expected:  "  [Results]:\n    [info]: first\n    [error]: second\n",
		},
		"custom separator joins result items": {
			results:   results,
			separator: "; ",
			expected:  "  [Results]:\n    [info]: first;     [error]: second\n",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			out := &bytes.Buffer{}
			errOut := &bytes.Buffer{}
			ctx := printer.WithContext(context.Background(), printer.New(out, errOut))

			printFnResult(ctx, &fnresultv1.Result{Results: tc.results}, tc.separator)

			// printFnResult writes to the printer's stderr stream.
			assert.Equal(t, tc.expected, errOut.String())
			assert.Equal(t, "", out.String())
		})
	}
}

// TestFunctionRunner_do_AcceptsNamelessList: a nameless *List-kind
// resource (e.g. ConfigMapList) must pass do()'s validation on both
// the input and output side, matching krmvalidate.IsKRM's exemption
// rather than the stricter, name-requiring validator this used before.
func TestFunctionRunner_do_AcceptsNamelessList(t *testing.T) {
	input := `apiVersion: v1
kind: ConfigMapList
items: []
`
	r := kio.ByteReadWriter{
		Reader:          bytes.NewBufferString(input),
		WrapBareSeqNode: true,
	}
	nodes, err := r.Read()
	require.NoError(t, err)

	fr := &FunctionRunner{
		filter: &runtimeutil.FunctionFilter{
			// Pass-through: echoes the wrapped ResourceList back unchanged.
			Run: func(reader io.Reader, writer io.Writer) error {
				_, err := io.Copy(writer, reader)
				return err
			},
		},
		fnResult:  &fnresultv1.Result{},
		fnResults: fnresultv1.NewResultList(),
	}

	_, err = fr.do(nodes)
	assert.NoError(t, err, "a nameless *List resource must not be rejected as non-KRM")
}

func TestFunctionRunnerPreservesDocumentComments(t *testing.T) {
	input := `# START A
apiVersion: v1
kind: Pod
metadata:
  name: a
spec:
  containers:
  - name: nginx
    image: nginx:latest # inline

# END A
---
# START B
apiVersion: v1
kind: Pod
metadata:
  name: b

# END B
`
	fnErr := errors.New("function failed")
	for _, tc := range []struct {
		name  string
		input string
		err   error
	}{
		{name: "multiple mutators", input: input},
		{name: "empty input"},
		{name: "failed mutators", input: input, err: fnErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes, err := (&kio.ByteReader{Reader: strings.NewReader(tc.input)}).Read()
			require.NoError(t, err)
			fr := &FunctionRunner{
				filter: &runtimeutil.FunctionFilter{
					GlobalScope: true,
					Run: func(reader io.Reader, writer io.Writer) error {
						_, err := io.Copy(writer, reader)
						if err != nil {
							return err
						}
						return tc.err
					},
				},
				fnResult:  &fnresultv1.Result{},
				fnResults: fnresultv1.NewResultList(),
			}
			for range 3 {
				nodes, err = fr.do(nodes)
				require.ErrorIs(t, err, tc.err)
			}
			var out bytes.Buffer
			err = (kio.ByteWriter{
				Writer: &out,
				ClearAnnotations: []string{
					PathAnnotation, "config.kubernetes.io/path",
				},
			}).Write(nodes)
			require.NoError(t, err)
			assert.Equal(t, tc.input, out.String())
		})
	}
}

func TestFunctionRunnerPreservesHeaderAfterCommentStripping(t *testing.T) {
	input := "# START A\n\napiVersion: v1\nkind: Pod\nmetadata:\n  name: a\n\n# END A\n"
	nodes, err := (&kio.ByteReader{Reader: strings.NewReader(input)}).Read()
	require.NoError(t, err)
	calls := 0
	fr := &FunctionRunner{
		filter: &runtimeutil.FunctionFilter{GlobalScope: true, Run: func(reader io.Reader, writer io.Writer) error {
			calls++
			if calls == 1 {
				_, err := io.Copy(writer, reader)
				return err
			}
			data, err := io.ReadAll(reader)
			if err != nil {
				return err
			}
			resourceList, err := yaml.Parse(string(data))
			if err != nil {
				return err
			}
			var strip func(*yaml.Node)
			strip = func(n *yaml.Node) {
				n.HeadComment = ""
				n.FootComment = ""
				n.LineComment = ""
				for _, child := range n.Content {
					strip(child)
				}
			}
			strip(resourceList.Document())
			result, err := resourceList.String()
			if err != nil {
				return err
			}
			_, err = io.WriteString(writer, result)
			return err
		}},
		fnResult: &fnresultv1.Result{}, fnResults: fnresultv1.NewResultList(),
	}
	for range 3 {
		nodes, err = fr.do(nodes)
		require.NoError(t, err)
	}
	var out bytes.Buffer
	err = (kio.ByteWriter{Writer: &out, ClearAnnotations: []string{PathAnnotation, "config.kubernetes.io/path"}}).Write(nodes)
	require.NoError(t, err)
	assert.Equal(t, input, out.String())
}
