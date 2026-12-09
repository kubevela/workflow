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

package executor

import "testing"

// The step guard is keyed per workflow. Names and namespaces may contain
// dashes but never a slash, so namespace/name cannot collide.
func TestStepStatusCacheKeyIsUnambiguous(t *testing.T) {
	victim := StepStatusCacheKey("x-a", "b")
	other := StepStatusCacheKey("x", "a-b")
	if victim == other {
		t.Fatalf("workflows x-a/b and x/a-b share the step guard key %q", victim)
	}
	if got, want := StepStatusCacheKey("web", "team-a"), "team-a/web"; got != want {
		t.Fatalf("StepStatusCacheKey(web, team-a) = %q, want %q", got, want)
	}
}
