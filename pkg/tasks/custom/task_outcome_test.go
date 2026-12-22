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

package custom

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kubevela/pkg/cue/cuex"
	cuexruntime "github.com/kubevela/pkg/cue/cuex/runtime"
	pkgruntime "github.com/kubevela/pkg/util/runtime"

	oamv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"

	"github.com/kubevela/workflow/api/v1alpha1"
	"github.com/kubevela/workflow/pkg/cue/process"
	providertypes "github.com/kubevela/workflow/pkg/providers/types"
	"github.com/kubevela/workflow/pkg/types"
)

// outcomeClaimingTemplate calls the provider named by provider, then fails to
// compile, so the task value carries an error after the action has claimed an
// outcome.
const outcomeClaimingTemplate = `
parameter: {}
process: {
	#provider: "test"
	#do: "%s"
	parameter
}
bad: int & "not an int"
`

// TestOutcomeClaimingActionWithATemplateError records what a step gets when an
// action claims an outcome and the template it ran in does not compile.
//
// The guard in makeTaskGenerator reports a template error only while wfStatus
// still holds the optimistic Succeeded default. Terminate and Resume both set
// Succeeded themselves, so neither is distinguishable from that default once it
// is set: the guard fires and replaces the outcome with Failed. A terminating
// step is reported as failed, and a resumed one likewise, even though its action
// asked for success.
func TestOutcomeClaimingActionWithATemplateError(t *testing.T) {
	for _, tc := range []struct {
		provider string
	}{
		{provider: "terminate"},
		{provider: "resume"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			r := require.New(t)
			wfCtx := newWorkflowContextForTest(t)
			// The provider records that it ran and claimed its outcome, so the
			// assertions below cannot pass on a step whose action never ran.
			var providerRan, claimed bool
			compiler := cuex.NewCompilerWithInternalPackages(
				pkgruntime.Must(cuexruntime.NewInternalPackage("test", "", map[string]cuexruntime.ProviderFn{
					"terminate": providertypes.LegacyGenericProviderFn[any, any](func(ctx context.Context, val *providertypes.LegacyParams[any]) (*any, error) {
						providerRan = true
						val.RuntimeParams.Action.Terminate("I am terminated")
						claimed = true
						return nil, nil
					}),
					"resume": providertypes.LegacyGenericProviderFn[any, any](func(ctx context.Context, val *providertypes.LegacyParams[any]) (*any, error) {
						providerRan = true
						val.RuntimeParams.Action.Resume("I am resumed")
						claimed = true
						return nil, nil
					}),
				},
				)),
			)
			pCtx := process.NewContext(process.ContextData{
				Name:      "app",
				Namespace: "default",
			})
			load := func(_ context.Context, _ string) (string, error) {
				return fmt.Sprintf(outcomeClaimingTemplate, tc.provider), nil
			}
			tasksLoader := NewTaskLoader(load, 0, pCtx, compiler)
			step := oamv1alpha1.WorkflowStep{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: tc.provider,
					Type: tc.provider,
				},
			}
			gen, err := tasksLoader.GetTaskGenerator(context.Background(), step.Type)
			r.NoError(err)
			run, err := gen(step, &types.TaskGeneratorOptions{})
			r.NoError(err)
			status, action, err := run.Run(wfCtx, &types.TaskRunOptions{})
			r.NoError(err)
			r.True(providerRan, "the provider ran, so its outcome claim is the one under test")
			r.True(claimed, "the provider claimed its outcome before the template error")
			r.Equal(v1alpha1.WorkflowStepPhaseFailed, status.Phase)
			r.Contains(status.Message, "conflicting values")
			switch tc.provider {
			case "terminate":
				// Terminate sets the reason itself, and err() only fills in a
				// reason that is still empty, so the step keeps Terminate as its
				// reason while its phase says Failed.
				r.Equal(types.StatusReasonTerminate, status.Reason)
				r.True(action.Terminated, "the action still claimed its outcome")
			case "resume":
				// Resume claims success without leaving a reason behind, so
				// err() fills in Execute and the step does not terminate.
				r.Equal(types.StatusReasonExecute, status.Reason)
				r.False(action.Terminated, "resume does not terminate the step")
			}
		})
	}
}

// TestResumeOutcomeWithoutATemplateError shows the outcome Resume asks for when
// nothing else goes wrong, so the case above reads as the error overriding it
// rather than as Resume never claiming success.
func TestResumeOutcomeWithoutATemplateError(t *testing.T) {
	r := require.New(t)
	wfCtx := newWorkflowContextForTest(t)
	compiler := cuex.NewCompilerWithInternalPackages(
		pkgruntime.Must(cuexruntime.NewInternalPackage("test", "", map[string]cuexruntime.ProviderFn{
			"resume": providertypes.LegacyGenericProviderFn[any, any](func(ctx context.Context, val *providertypes.LegacyParams[any]) (*any, error) {
				val.RuntimeParams.Action.Resume("I am resumed")
				return nil, nil
			}),
		},
		)),
	)
	pCtx := process.NewContext(process.ContextData{
		Name:      "app",
		Namespace: "default",
	})
	load := func(_ context.Context, _ string) (string, error) {
		return `
parameter: {}
process: {
	#provider: "test"
	#do: "resume"
	parameter
}
`, nil
	}
	tasksLoader := NewTaskLoader(load, 0, pCtx, compiler)
	step := oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name: "resume",
			Type: "resume",
		},
	}
	gen, err := tasksLoader.GetTaskGenerator(context.Background(), step.Type)
	r.NoError(err)
	run, err := gen(step, &types.TaskGeneratorOptions{})
	r.NoError(err)
	status, _, err := run.Run(wfCtx, &types.TaskRunOptions{})
	r.NoError(err)
	r.Equal(v1alpha1.WorkflowStepPhaseSucceeded, status.Phase)
	r.Equal("I am resumed", status.Message)
}
