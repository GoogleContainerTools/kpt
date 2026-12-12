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
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/cli-utils/pkg/apis/actuation"
	"sigs.k8s.io/cli-utils/pkg/apply/event"
	"sigs.k8s.io/cli-utils/pkg/inventory"
	"sigs.k8s.io/cli-utils/pkg/object"
)

func TestExplainInventoryApplyErrors(t *testing.T) {
	for _, tt := range []struct {
		name         string
		status       inventory.IDMatchStatus
		policy       inventory.Policy
		want         string
		suggestAdopt bool
	}{
		{
			name:         "unowned resource",
			status:       inventory.Empty,
			policy:       inventory.PolicyMustMatch,
			want:         "the live resource has no inventory owner",
			suggestAdopt: true,
		},
		{
			name:   "different inventory",
			status: inventory.NoMatch,
			policy: inventory.PolicyAdoptIfNoInventory,
			want:   "the live resource has a different inventory ID from this package",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			originalErr := &inventory.PolicyPreventedActuationError{
				Strategy: actuation.ActuationStrategyApply,
				Policy:   tt.policy,
				Status:   tt.status,
			}
			unrelatedErr := errors.New("apply failed")
			identifier := object.ObjMetadata{Name: "example", Namespace: "default"}
			events := make(chan event.Event, 2)
			events <- event.Event{
				Type: event.ApplyType,
				ApplyEvent: event.ApplyEvent{
					Identifier: identifier,
					Status:     event.ApplySkipped,
					Error:      fmt.Errorf("filter: %w", originalErr),
				},
			}
			events <- event.Event{
				Type:       event.ApplyType,
				ApplyEvent: event.ApplyEvent{Status: event.ApplyFailed, Error: unrelatedErr},
			}
			close(events)

			printable := explainInventoryApplyErrors(t.Context(), events)
			got := <-printable
			require.Equal(t, identifier, got.ApplyEvent.Identifier)
			require.Equal(t, event.ApplySkipped, got.ApplyEvent.Status)
			require.ErrorIs(t, got.ApplyEvent.Error, originalErr)
			require.ErrorContains(t, got.ApplyEvent.Error, tt.want)
			if tt.suggestAdopt {
				require.ErrorContains(t, got.ApplyEvent.Error, "--inventory-policy=adopt")
			} else {
				require.NotContains(t, got.ApplyEvent.Error.Error(), "--inventory-policy=adopt")
			}
			require.Equal(t, unrelatedErr, (<-printable).ApplyEvent.Error)
			_, open := <-printable
			require.False(t, open)
		})
	}
}

func TestExplainInventoryApplyErrorsClosesAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	printable := explainInventoryApplyErrors(ctx, make(chan event.Event))
	cancel()
	_, open := <-printable
	require.False(t, open)
}
