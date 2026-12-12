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

package template

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/crossplane/crossplane-runtime/v2/pkg/test"
	"github.com/kubevela/pkg/util/singleton"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/yaml"
)

func TestLoad(t *testing.T) {
	cli := &test.MockClient{
		MockGet: func(ctx context.Context, key client.ObjectKey, obj client.Object) error {
			o, ok := obj.(*unstructured.Unstructured)
			if !ok {
				return nil
			}
			var d map[string]interface{}
			js, err := yaml.YAMLToJSON([]byte(stepDefYaml))
			if err != nil {
				return err
			}
			if err := json.Unmarshal(js, &d); err != nil {
				return err
			}
			o.Object = d
			return nil
		},
	}
	singleton.KubeClient.Set(cli)
	loader := NewWorkflowStepTemplateLoader()

	r := require.New(t)
	tmpl, err := loader.LoadTemplate(context.Background(), "builtin-apply-component")
	r.NoError(err)
	expected, err := os.ReadFile("./static/builtin-apply-component.cue")
	r.NoError(err)
	r.Equal(tmpl, string(expected))

	tmpl, err = loader.LoadTemplate(context.Background(), "apply-oam-component")
	r.NoError(err)
	r.Equal(tmpl, `import (
	"vela/op"
)

// apply components and traits
apply: op.#ApplyComponent & {
	component: parameter.component
}
parameter: {
	// +usage=Declare the name of the component
	component: string
}`)
}

// TestLoadUpgradesLegacyCUESyntax verifies that LoadTemplate applies CUE version
// compatibility upgrades to templates fetched from the cluster, so legacy syntax
// (e.g. list1 + list2) is rewritten to canonical form (list.Concat) before the
// template reaches the workflow engine.
func TestLoadUpgradesLegacyCUESyntax(t *testing.T) {
	cli := &test.MockClient{
		MockGet: func(ctx context.Context, key client.ObjectKey, obj client.Object) error {
			o, ok := obj.(*unstructured.Unstructured)
			if !ok {
				return nil
			}
			var d map[string]interface{}
			js, err := yaml.YAMLToJSON([]byte(legacyStepDefYaml))
			if err != nil {
				return err
			}
			if err := json.Unmarshal(js, &d); err != nil {
				return err
			}
			o.Object = d
			return nil
		},
	}
	singleton.KubeClient.Set(cli)
	loader := NewWorkflowStepTemplateLoader()

	r := require.New(t)
	tmpl, err := loader.LoadTemplate(context.Background(), "legacy-step")
	r.NoError(err)
	// Legacy list1 + list2 must be rewritten to list.Concat([list1, list2]).
	r.True(strings.Contains(tmpl, "list.Concat"), "expected upgraded template to contain list.Concat, got: %s", tmpl)
	r.False(strings.Contains(tmpl, "list1 + list2"), "expected legacy list arithmetic to be rewritten, got: %s", tmpl)
}

var (
	stepDefYaml = `apiVersion: core.oam.dev/v1beta1
kind: WorkflowStepDefinition
metadata:
  annotations:
    definition.oam.dev/description: Apply components and traits for your workflow steps
  name: apply-oam-component
  namespace: vela-system
spec:
  schematic:
    cue:
      template: |
        import (
        	"vela/op"
        )

        // apply components and traits
        apply: op.#ApplyComponent & {
        	component: parameter.component
        }
        parameter: {
        	// +usage=Declare the name of the component
        	component: string
        }`

	// legacyStepDefYaml simulates a WorkflowStepDefinition stored in the cluster
	// that was authored against old CUE syntax (list concatenation via +).
	legacyStepDefYaml = `apiVersion: core.oam.dev/v1beta1
kind: WorkflowStepDefinition
metadata:
  name: legacy-step
  namespace: vela-system
spec:
  schematic:
    cue:
      template: |
        list1: [1, 2, 3]
        list2: [4, 5, 6]
        combined: list1 + list2`
)

// crateStepDefinition is a WorkflowStepDefinition that crate installs on line
// apiVersion under name, as KubeVela stores it.
func crateStepDefinition(ns, crate, apiVersion, name, tmpl string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(stepDefinitionKind)
	u.SetNamespace(ns)
	u.SetName(crateDefinitionName(crate, apiVersion, name))
	u.SetLabels(map[string]string{
		labelCrateKey:      crate,
		labelAPIVersionKey: apiVersion,
		labelNameKey:       truncateWithHash(name, maxLabelValueLen),
	})
	u.SetAnnotations(map[string]string{annoFullNameKey: crateFullName(crate, apiVersion, name)})
	_ = unstructured.SetNestedField(u.Object, crate, "spec", "crate")
	_ = unstructured.SetNestedField(u.Object, apiVersion, "spec", "apiVersion")
	_ = unstructured.SetNestedField(u.Object, tmpl, "spec", "schematic", "cue", "template")
	return u
}

func stepDefinitionClient(objs ...client.Object) client.Client {
	s := runtime.NewScheme()
	s.AddKnownTypeWithName(stepDefinitionKind, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(stepDefinitionKind.GroupVersion().WithKind(stepDefinitionKind.Kind+"List"), &unstructured.UnstructuredList{})
	return fake.NewClientBuilder().WithScheme(s).WithObjects(objs...).Build()
}

// A step typed crate/apiVersion/name runs the definition its crate installed.
func TestLoadResolvesACrateStepType(t *testing.T) {
	singleton.KubeClient.Set(stepDefinitionClient(
		crateStepDefinition("vela-system", "kit", "v1", "note", "note: \"system v1\""),
		crateStepDefinition("team-a", "kit", "v2", "note", "note: \"team v2\""),
		crateStepDefinition("vela-system", "kit", "v2", "note", "note: \"system v2\""),
	))
	loader := NewWorkflowStepTemplateLoader()
	ctx := context.WithValue(context.Background(), DefinitionNamespace, "team-a")

	r := require.New(t)
	tmpl, err := loader.LoadTemplate(ctx, "kit/v1/note")
	r.NoError(err)
	r.Equal("note: \"system v1\"", tmpl)

	tmpl, err = loader.LoadTemplate(ctx, "kit/v2/note")
	r.NoError(err)
	r.Equal("note: \"team v2\"", tmpl, "the run's definition namespace comes before vela-system")
}

// A crate step type that is not installed is reported in its crate's terms.
func TestLoadNamesWhatAMissingCrateStepLacks(t *testing.T) {
	singleton.KubeClient.Set(stepDefinitionClient(
		crateStepDefinition("vela-system", "kit", "v2", "note", "note: \"v2\""),
	))
	loader := NewWorkflowStepTemplateLoader()
	ctx := context.WithValue(context.Background(), DefinitionNamespace, "team-a")

	r := require.New(t)
	_, err := loader.LoadTemplate(ctx, "kit/v1/note")
	r.EqualError(err, "no definition kit/v1/note: crate kit has no line v1 installed (installed: v2)")

	_, err = loader.LoadTemplate(ctx, "kit/v2/page")
	r.EqualError(err, "no definition kit/v2/page: line v2 of crate kit has no workflow step page")

	_, err = loader.LoadTemplate(ctx, "kit/note")
	r.ErrorContains(err, "two-segment references are not supported")
}

// A built-in step type is served before any definition is read, so a
// crate-backed step of the same short name changes nothing.
func TestLoadServesABuiltinBeforeCrateSteps(t *testing.T) {
	cli := &faultyReader{Client: stepDefinitionClient(
		crateStepDefinition("vela-system", "kit", "v1", "suspend", "note: \"kit\""),
	)}
	singleton.KubeClient.Set(cli)
	loader := NewWorkflowStepTemplateLoader()
	ctx := context.WithValue(context.Background(), DefinitionNamespace, "team-a")

	r := require.New(t)
	tmpl, err := loader.LoadTemplate(ctx, "suspend")
	r.NoError(err)
	r.NotContains(tmpl, "kit")
	r.Zero(cli.gets, "no definition is read for a built-in")
	r.Zero(cli.lists, "no definition is listed for a built-in")

	_, err = loader.LoadTemplate(ctx, "note")
	r.True(apierrors.IsNotFound(err), "a bare name with no crate step of that name keeps the plain not-found")
	r.NotZero(cli.gets, "a step that is not built in is read from the cluster")
}
