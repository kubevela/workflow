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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kubevela/pkg/util/singleton"
)

// LoadOwnContext loads only the context ConfigMap the workflow's own NewContext makes: named for
// the workflow (with or without the five-character suffix) and owned as the workflow owns its
// children. Any other reference is not loaded, so the caller starts a context of its own.
func TestLoadOwnContext(t *testing.T) {
	owner := []metav1.OwnerReference{{APIVersion: "core.oam.dev/v1beta1", Kind: "Application", Name: "app", UID: "uid-1"}}
	cm := func(name string, owners []metav1.OwnerReference) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", OwnerReferences: owners},
			Data: map[string]string{ConfigMapKeyVars: `a: 1`}}
	}
	cli := fake.NewClientBuilder().WithObjects(
		cm("workflow-app-context", owner),
		cm("workflow-app-context-abcde", owner),
		cm("workflow-app-context-toolong", owner),
		cm("workflow-other-context", owner),
		cm("not-a-context", owner),
		cm("workflow-app-context-xyzwv", []metav1.OwnerReference{{Name: "someone-else", UID: "uid-2"}}),
	).Build()
	singleton.KubeClient.Set(cli)
	ctx := context.Background()

	for _, name := range []string{"workflow-app-context", "workflow-app-context-abcde"} {
		wfCtx, ok, err := LoadOwnContext(ctx, "default", "app", name, owner)
		require.NoError(t, err, name)
		require.True(t, ok, name)
		v, err := wfCtx.GetVar("a")
		require.NoError(t, err)
		n, _ := v.Int64()
		require.Equal(t, int64(1), n, name)
	}
	for _, name := range []string{"workflow-app-context-toolong", "workflow-other-context", "not-a-context", "workflow-app-context-xyzwv"} {
		_, ok, err := LoadOwnContext(ctx, "default", "app", name, owner)
		require.NoError(t, err, name)
		require.False(t, ok, name)
	}
	_, _, err := LoadOwnContext(ctx, "default", "app", "workflow-app-context-zzzzz", owner)
	require.Error(t, err, "a missing ConfigMap is an error, as LoadContext reports it")
}

// The owner is checked before the vars are compiled: a ConfigMap the workflow does not own is
// not loaded whatever it holds, while the workflow's own is still refused when nested too deep.
func TestLoadOwnContextChecksOwnerFirst(t *testing.T) {
	owner := []metav1.OwnerReference{{APIVersion: "core.oam.dev/v1beta1", Kind: "Application", Name: "app", UID: "uid-1"}}
	deep := "x: " + strings.Repeat("[", maxVarsDepth+1) + strings.Repeat("]", maxVarsDepth+1)
	cm := func(name string, owners []metav1.OwnerReference) *corev1.ConfigMap {
		return &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", OwnerReferences: owners},
			Data: map[string]string{ConfigMapKeyVars: deep}}
	}
	singleton.KubeClient.Set(fake.NewClientBuilder().WithObjects(
		cm("workflow-app-context-other", []metav1.OwnerReference{{Name: "someone-else", UID: "uid-2"}}),
		cm("workflow-app-context-owned", owner),
	).Build())
	ctx := context.Background()

	_, ok, err := LoadOwnContext(ctx, "default", "app", "workflow-app-context-other", owner)
	require.NoError(t, err)
	require.False(t, ok)

	_, _, err = LoadOwnContext(ctx, "default", "app", "workflow-app-context-owned", owner)
	require.ErrorContains(t, err, "nested")
}

// Vars nested deeper than any value a step stores are refused before they are compiled.
func TestLoadFromConfigMapRefusesDeepVars(t *testing.T) {
	deep := strings.Repeat("{a:", maxVarsDepth+1) + "1" + strings.Repeat("}", maxVarsDepth+1)
	wf := &WorkflowContext{}
	require.ErrorContains(t, wf.LoadFromConfigMap(context.Background(), corev1.ConfigMap{Data: map[string]string{ConfigMapKeyVars: "x: " + deep}}), "nested")

	shallow := `x: {a: {b: [{c: "}}}}}}{{{{{{\"{{{{"}]}}` + "\n" + `y: """
		{{{{{{{{
		"""`
	wf = &WorkflowContext{}
	require.NoError(t, wf.LoadFromConfigMap(context.Background(), corev1.ConfigMap{Data: map[string]string{ConfigMapKeyVars: shallow}}))
}

// Depth is counted on CUE's own tokens, so brackets in comments, byte strings, raw strings and
// interpolations count as the parser sees them.
func TestNestingCountsTokens(t *testing.T) {
	deep := strings.Repeat("{a:", maxVarsDepth+1) + "1" + strings.Repeat("}", maxVarsDepth+1)
	opens := strings.Repeat("{[(", maxVarsDepth)
	closes := strings.Repeat("}])", maxVarsDepth)
	for name, src := range map[string]string{
		"closers in a comment":          "// " + closes + "\nx: " + deep,
		"closers in bytes":              "x: '" + closes + "'\ny: " + deep,
		"closers in a raw string":       "x: #\"" + closes + "\"#\ny: " + deep,
		"escaped quote in a raw string": "x: #\"\\\"#\ny: " + deep,
		"stray closers first":           closes + "\nx: " + deep,
		"value in an interpolation":     `x: "\(` + deep + `)"`,
	} {
		require.Greater(t, nesting(src), maxVarsDepth, name)
	}
	for name, src := range map[string]string{
		"openers in a comment":            "// " + opens + "\nx: {a: 1}",
		"openers in bytes":                "x: '" + opens + "'",
		"openers in a raw string":         "x: #\"" + opens + "\"#",
		"openers in a multi-line string":  "x: \"\"\"\n" + opens + "\n\"\"\"",
		"openers beside an interpolation": `a: 1, x: "\(a) ` + opens + ` \(a) ` + opens + `"`,
	} {
		require.LessOrEqual(t, nesting(src), 2, name)
		wf := &WorkflowContext{}
		require.NoError(t, wf.LoadFromConfigMap(context.Background(), corev1.ConfigMap{Data: map[string]string{ConfigMapKeyVars: src}}), name)
	}
}
