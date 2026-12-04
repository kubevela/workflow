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
	"sync"

	v1 "k8s.io/api/core/v1"
)

var (
	// EnableInMemoryContext optimize workflow context storage by storing it in memory instead of etcd
	EnableInMemoryContext = false
)

// inMemoryContextStorage holds live workflow contexts. It keeps its own copies,
// so callers can keep changing the ConfigMaps they pass in or get back without
// racing with other readers.
type inMemoryContextStorage struct {
	// mu guards contexts, and makes GetOrCreateInMemoryContext atomic.
	mu       sync.Mutex
	contexts map[string]*v1.ConfigMap
}

// MemStore store in-memory context
var MemStore = &inMemoryContextStorage{
	contexts: map[string]*v1.ConfigMap{},
}

func contextKey(name, ns string) string {
	if ns == "" {
		ns = "default"
	}
	return ns + "/" + name
}

func (o *inMemoryContextStorage) getKey(cm *v1.ConfigMap) string {
	return contextKey(cm.GetName(), cm.GetNamespace())
}

func (o *inMemoryContextStorage) GetOrCreateInMemoryContext(cm *v1.ConfigMap) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if obj := o.contexts[o.getKey(cm)]; obj != nil {
		obj.DeepCopyInto(cm)
		return
	}
	cm.Data = map[string]string{}
	o.contexts[o.getKey(cm)] = cm.DeepCopy()
}

func (o *inMemoryContextStorage) GetInMemoryContext(name, ns string) *v1.ConfigMap {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.contexts[contextKey(name, ns)].DeepCopy()
}

func (o *inMemoryContextStorage) CreateInMemoryContext(cm *v1.ConfigMap) {
	o.mu.Lock()
	defer o.mu.Unlock()
	cm.Data = map[string]string{}
	o.contexts[o.getKey(cm)] = cm.DeepCopy()
}

func (o *inMemoryContextStorage) UpdateInMemoryContext(cm *v1.ConfigMap) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.contexts[o.getKey(cm)] = cm.DeepCopy()
}

// DeleteInMemoryContext drops the stored context of an application. The key
// has to be built the same way getKey builds it, with the namespace included,
// or the delete silently matches nothing.
func (o *inMemoryContextStorage) DeleteInMemoryContext(appName, namespace string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.contexts, contextKey(generateStoreName(appName), namespace))
}
