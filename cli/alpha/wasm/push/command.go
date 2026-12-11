// Copyright 2022,2026 The kpt Authors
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

package push

import (
	"context"
	"fmt"

	"github.com/kptdev/kpt/internal/docs/generated/wasmdocs"
	"github.com/kptdev/kpt/pkg/wasm"
	"github.com/spf13/cobra"
)

func NewCommand(_ context.Context) *cobra.Command {
	return &cobra.Command{
		Use:     "push [LOCAL_PATH] [IMAGE]",
		Short:   wasmdocs.PushShort,
		Long:    wasmdocs.PushShort + "\n" + wasmdocs.PushLong,
		Example: wasmdocs.PushExamples,
		RunE: func(*cobra.Command, []string) error {
			return fmt.Errorf("%w, thus this command is deprecated", wasm.ErrWasmSupportRemoved)
		},

		Deprecated: wasm.ErrWasmSupportRemoved.Error(),
	}
}
