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

package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	fnresultv1 "github.com/kptdev/kpt/api/fnresult/v1"
	kptfilev1 "github.com/kptdev/kpt/api/kptfile/v1"
	"github.com/kptdev/kpt/api/runneroptions"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/kustomize/kyaml/filesys"
)

func TestNewRunnerDockerCredentials(t *testing.T) {
	for _, tc := range []struct {
		name     string
		explicit bool
	}{
		{name: "explicit file overrides conflicting defaults", explicit: true},
		{name: "empty option uses default credentials"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var authenticated atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				user, password, ok := r.BasicAuth()
				if !ok || user != "test-user" || password != "test-password" {
					w.Header().Set("WWW-Authenticate", `Basic realm="test-registry"`)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/v2/":
					_, _ = w.Write([]byte(`{}`))
				case "/v2/function/tags/list":
					authenticated.Add(1)
					_, _ = w.Write([]byte(`{"name":"function","tags":["v1.0.0","v1.2.0","v2.0.0"]}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			registry := strings.TrimPrefix(server.URL, "https://")
			writeConfig := func(dir, password string) string {
				t.Helper()
				config := map[string]any{"auths": map[string]any{registry: map[string]string{
					"auth": base64.StdEncoding.EncodeToString([]byte("test-user:" + password)),
				}}}
				data, err := json.Marshal(config)
				require.NoError(t, err)
				file := filepath.Join(dir, "config.json")
				require.NoError(t, os.WriteFile(file, data, 0600))
				return file
			}
			defaultDir := t.TempDir()
			defaultPassword := "test-password"
			if tc.explicit {
				defaultPassword = "wrong-password"
			}
			writeConfig(defaultDir, defaultPassword)
			t.Setenv("DOCKER_CONFIG", defaultDir)
			// Disable the local container tag lister so resolution exercises the registry.
			t.Setenv(ContainerRuntimeEnv, "invalid-test-runtime")
			opts := runneroptions.RunnerOptions{
				ExtraTlsCerts: [][]byte{pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})},
			}
			if tc.explicit {
				opts.DockerCredsFile = writeConfig(t.TempDir(), "test-password")
			}
			function := &kptfilev1.Function{Image: registry + "/function", Tag: "v1.*"}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			runner, err := NewRunner(ctx, filesys.MakeFsInMemory(), function, "", &fnresultv1.ResultList{}, opts, nil)
			require.NoError(t, err)
			require.NotNil(t, runner)
			require.Equal(t, registry+"/function:v1.2.0", function.Image)
			require.Positive(t, authenticated.Load(), "tag resolution must authenticate to the registry")
		})
	}
}
