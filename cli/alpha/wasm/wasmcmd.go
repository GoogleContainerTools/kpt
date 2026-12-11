// Copyright 2022 The kpt Authors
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

package wasm

import (
	"context"

	"github.com/kptdev/kpt/cli/alpha/wasm/pull"
	"github.com/kptdev/kpt/cli/alpha/wasm/push"
	"github.com/kptdev/kpt/internal/docs/generated/wasmdocs"
	"github.com/kptdev/kpt/pkg/wasm"
	"github.com/spf13/cobra"
)

func NewCommand(ctx context.Context, _ string) *cobra.Command {
	wasmcmd := &cobra.Command{
		Use:   "wasm",
		Short: "[Alpha] " + wasmdocs.WasmShort,
		Long:  "[Alpha] " + wasmdocs.WasmLong,

		Deprecated: wasm.ErrWasmSupportRemoved.Error(),
	}

	wasmcmd.AddCommand(
		pull.NewCommand(ctx),
		push.NewCommand(ctx),
	)

	return wasmcmd
}
