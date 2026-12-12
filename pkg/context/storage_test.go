/*
Copyright 2022 The KubeVela Authors.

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
	"errors"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/crossplane/crossplane-runtime/pkg/test"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	"github.com/kubevela/pkg/util/singleton"
)

func TestWorkflowContextInMemory(t *testing.T) {
	r := require.New(t)
	ctx := context.Background()

	origEnabled, origStore, origClient := EnableInMemoryContext, MemStore, singleton.KubeClient.Get()
	t.Cleanup(func() {
		EnableInMemoryContext, MemStore = origEnabled, origStore
		singleton.KubeClient.Set(origClient)
	})
	EnableInMemoryContext = true
	MemStore = &inMemoryContextStorage{contexts: map[string]*corev1.ConfigMap{}}

	// With in-memory context enabled, the context must not be read from, created in or patched in the API server.
	errUnexpected := errors.New("unexpected API server call")
	singleton.KubeClient.Set(&test.MockClient{
		MockGet:    test.NewMockGetFn(errUnexpected),
		MockCreate: test.NewMockCreateFn(errUnexpected),
		MockPatch:  test.NewMockPatchFn(errUnexpected),
	})

	wfCtx, err := NewContext(ctx, "prod", "app", nil)
	r.NoError(err)
	r.NoError(wfCtx.SetVar(cuecontext.New().CompileString(`"hello"`), "greeting"))
	r.NoError(wfCtx.Commit(ctx))
	r.NotNil(MemStore.GetInMemoryContext(generateStoreName("app"), "prod"))

	loaded, err := LoadContext(ctx, "prod", "app", generateStoreName("app"))
	r.NoError(err)
	v, err := loaded.GetVar("greeting")
	r.NoError(err)
	s, err := v.String()
	r.NoError(err)
	r.Equal("hello", s)
}
