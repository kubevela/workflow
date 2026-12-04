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
	"sync"
	"testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/crossplane/crossplane-runtime/v2/pkg/test"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kubevela/pkg/util/singleton"
)

func newStoreForTest() *inMemoryContextStorage {
	return &inMemoryContextStorage{contexts: map[string]*corev1.ConfigMap{}}
}

func newConfigMap(name, ns string) *corev1.ConfigMap {
	return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns}}
}

func TestInMemoryContextStorageKeepsCopies(t *testing.T) {
	r := require.New(t)
	store := newStoreForTest()

	created := newConfigMap("workflow-app-context", "prod")
	store.CreateInMemoryContext(created)
	created.Data[ConfigMapKeyVars] = "changed after create"
	r.Empty(store.GetInMemoryContext("workflow-app-context", "prod").Data)

	updated := newConfigMap("workflow-app-context", "prod")
	updated.Data = map[string]string{ConfigMapKeyVars: "vars"}
	store.UpdateInMemoryContext(updated)
	updated.Data[ConfigMapKeyVars] = "changed after update"
	r.Equal("vars", store.GetInMemoryContext("workflow-app-context", "prod").Data[ConfigMapKeyVars])

	got := store.GetInMemoryContext("workflow-app-context", "prod")
	got.Data[ConfigMapKeyVars] = "changed after get"
	r.Equal("vars", store.GetInMemoryContext("workflow-app-context", "prod").Data[ConfigMapKeyVars])

	fresh := newConfigMap("workflow-other-context", "prod")
	store.GetOrCreateInMemoryContext(fresh)
	fresh.Data[ConfigMapKeyVars] = "changed after get or create"
	r.Empty(store.GetInMemoryContext("workflow-other-context", "prod").Data)
}

func TestInMemoryContextStorageConcurrentGetOrCreate(t *testing.T) {
	store := newStoreForTest()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cm := newConfigMap("workflow-app-context", "prod")
			store.GetOrCreateInMemoryContext(cm)
			cm.Data[ConfigMapKeyVars] = "vars"
			store.UpdateInMemoryContext(cm)
			cm.Data[ConfigMapKeyVars] = "changed after update"
			store.GetInMemoryContext("workflow-app-context", "prod")
		}()
	}
	wg.Wait()
	require.Equal(t, "vars", store.GetInMemoryContext("workflow-app-context", "prod").Data[ConfigMapKeyVars])
}

func TestDeleteInMemoryContext(t *testing.T) {
	r := require.New(t)
	store := newStoreForTest()

	store.CreateInMemoryContext(newConfigMap(generateStoreName("app"), "prod"))
	store.CreateInMemoryContext(newConfigMap(generateStoreName("app"), "staging"))
	r.NotNil(store.GetInMemoryContext(generateStoreName("app"), "prod"))

	store.DeleteInMemoryContext("app", "prod")
	r.Nil(store.GetInMemoryContext(generateStoreName("app"), "prod"), "delete should remove the stored context")
	r.NotNil(store.GetInMemoryContext(generateStoreName("app"), "staging"), "delete should leave another namespace's context alone")

	// The key is defaulted the same way reads and writes default it, in both
	// directions: stored under "", deleted as "default", and the reverse.
	store.CreateInMemoryContext(newConfigMap(generateStoreName("app"), ""))
	store.DeleteInMemoryContext("app", "default")
	r.Nil(store.GetInMemoryContext(generateStoreName("app"), "default"), "an empty namespace is the default namespace")

	store.CreateInMemoryContext(newConfigMap(generateStoreName("app"), "default"))
	store.DeleteInMemoryContext("app", "")
	r.Nil(store.GetInMemoryContext(generateStoreName("app"), ""), "delete should default an empty namespace the same way")

	// Deleting something that was never stored is a no-op.
	store.DeleteInMemoryContext("missing", "prod")
	r.Nil(store.GetInMemoryContext(generateStoreName("missing"), "prod"))
}

func TestWorkflowContextInMemory(t *testing.T) {
	r := require.New(t)
	ctx := context.Background()

	origEnabled, origStore := EnableInMemoryContext, MemStore
	t.Cleanup(func() { EnableInMemoryContext, MemStore = origEnabled, origStore })
	EnableInMemoryContext = true
	MemStore = newStoreForTest()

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
