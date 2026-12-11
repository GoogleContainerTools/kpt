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

package wasm

import (
	"context"
	"errors"
	"io"
)

var ErrWasmSupportRemoved = errors.New("support for WASM functions has been removed from kpt")

type Client struct{}

func NewClient(_ string) (*Client, error) {
	return nil, ErrWasmSupportRemoved
}

func (*Client) PushWasm(_ context.Context, _, _ string) error {
	return ErrWasmSupportRemoved
}

func (*Client) LoadWasm(_ context.Context, _ string) (io.ReadCloser, error) {
	return nil, ErrWasmSupportRemoved
}
