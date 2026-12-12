/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package context

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Workflows "x-a" in namespace "b" and "x" in namespace "a-b" both joined to
// "x-a-b" under the old name-namespace key, so they shared one memory store.
func TestMemoryStoreIsPerWorkflow(t *testing.T) {
	newCliForTest(t, nil)
	r := require.New(t)
	ctx := context.Background()

	victim, err := NewContext(ctx, "b", "x-a", nil)
	r.NoError(err)
	other, err := NewContext(ctx, "a-b", "x", nil)
	r.NoError(err)
	t.Cleanup(func() {
		CleanupMemoryStore("x-a", "b")
		CleanupMemoryStore("x", "a-b")
	})

	victim.SetValueInMemory("victim", "step", "key")
	_, seen := other.GetValueInMemory("step", "key")
	r.False(seen, "another namespace's workflow read the victim's memory store")

	CleanupMemoryStore("x", "a-b")
	reloaded, err := NewContext(ctx, "b", "x-a", nil)
	r.NoError(err)
	v, ok := reloaded.GetValueInMemory("step", "key")
	r.True(ok, "cleaning up another namespace's workflow removed the victim's memory store")
	r.Equal("victim", v)
}
