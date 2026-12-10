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

package apply

import (
	"context"
	"errors"
	"fmt"

	"sigs.k8s.io/cli-utils/pkg/apply/event"
	"sigs.k8s.io/cli-utils/pkg/inventory"
)

// explainInventoryApplyErrors adds context for the human-readable printers.
func explainInventoryApplyErrors(ctx context.Context, events <-chan event.Event) <-chan event.Event {
	output := make(chan event.Event)
	go func() {
		defer close(output)
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-events:
				if !ok {
					return
				}
				if e.Type == event.ApplyType {
					e.ApplyEvent.Error = explainInventoryError(e.ApplyEvent.Error)
				}
				select {
				case output <- e:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return output
}

func explainInventoryError(err error) error {
	var prevented *inventory.PolicyPreventedActuationError
	if !errors.As(err, &prevented) {
		return err
	}

	switch prevented.Status {
	case inventory.Empty:
		return fmt.Errorf("the live resource has no inventory owner. Use --inventory-policy=adopt if this package should manage it (%w)", err)
	case inventory.NoMatch:
		return fmt.Errorf("the live resource has a different inventory ID from this package (%w)", err)
	default:
		return err
	}
}
