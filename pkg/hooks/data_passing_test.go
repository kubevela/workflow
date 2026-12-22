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

package hooks

import (
	"context"
	"fmt"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/crossplane/crossplane-runtime/v2/pkg/test"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubevela/pkg/util/singleton"

	"github.com/kubevela/workflow/api/v1alpha1"
	wfContext "github.com/kubevela/workflow/pkg/context"
	"github.com/kubevela/workflow/pkg/providers"

	oamv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
)

func TestInput(t *testing.T) {
	wfCtx := mockContext(t)
	r := require.New(t)
	cuectx := cuecontext.New()
	paramValue := cuectx.CompileString(`"name": "foo"`)
	err := wfCtx.SetVar(cuectx.CompileString(`score: 99`), "foo")
	r.NoError(err)
	val, err := Input(wfCtx, paramValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			DependsOn: []string{"mystep"},
			Inputs: oamv1alpha1.StepInputs{{
				From:         "foo.score",
				ParameterKey: "myscore",
			}},
		},
	})
	r.NoError(err)
	result := val.LookupPath(cue.ParsePath("parameter.myscore"))
	resultInt, err := result.Int64()
	r.NoError(err)
	r.Equal(int(resultInt), 99)

	// test set value
	paramValue = cuectx.CompileString(`parameter: {myscore: "test"}`)
	r.NoError(err)
	val, err = Input(wfCtx, paramValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			DependsOn: []string{"mystep"},
			Inputs: oamv1alpha1.StepInputs{{
				From:         "foo.score",
				ParameterKey: "myscore",
			}},
		},
	})
	r.NoError(err)
	result = val.LookupPath(cue.ParsePath("parameter.myscore"))
	resultInt, err = result.Int64()
	r.NoError(err)
	r.Equal(int(resultInt), 99)
	paramValue = cuectx.CompileString(`context: {name: "test"}`)
	val, err = Input(wfCtx, paramValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Inputs: oamv1alpha1.StepInputs{{
				From:         "context.name",
				ParameterKey: "contextname",
			}},
		},
	})
	r.NoError(err)
	result = val.LookupPath(cue.ParsePath("parameter.contextname"))
	r.NoError(err)
	s, err := result.String()
	r.NoError(err)
	r.Equal(s, "test")
}

// A skipped step is never rendered, so its post-step hooks get the stand-in the task
// loader builds: its parameters with the template's source filled over them, which
// conflicts. Its outputs are recorded as null, not looked up in that value.
func TestOutputOfASkippedStep(t *testing.T) {
	r := require.New(t)
	wfCtx := mockContext(t)
	cuectx := cuecontext.New()
	basicVal := cuectx.CompileString(`parameter: message: "hi"`)
	standIn := basicVal.FillPath(cue.ParsePath(""), "parameter: message: string\nvalue: parameter.message\n")
	r.Error(standIn.Err(), "the stand-in is a conflict, as a skipped step's hooks get it")
	stepStatus := make(map[string]v1alpha1.StepStatus)
	err := Output(wfCtx, standIn, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:       "producer",
			Properties: &runtime.RawExtension{Raw: []byte(`{"message":"hi"}`)},
			Outputs:    oamv1alpha1.StepOutputs{{Name: "x", ValueFrom: "parameter.message"}},
		},
	}, v1alpha1.StepStatus{Name: "producer", Phase: v1alpha1.WorkflowStepPhaseSkipped}, stepStatus)
	r.NoError(err, "a skipped step's missing output is not an error")
	x, err := wfCtx.GetVar("x")
	r.NoError(err)
	r.Equal("null", fmt.Sprint(x))
}

func TestOutput(t *testing.T) {
	wfCtx := mockContext(t)
	r := require.New(t)
	cuectx := cuecontext.New()
	taskValue := cuectx.CompileString(`output: score: 99`)
	stepStatus := make(map[string]v1alpha1.StepStatus)
	err := Output(wfCtx, taskValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Properties: &runtime.RawExtension{
				Raw: []byte("{\"name\":\"mystep\"}"),
			},
			Outputs: oamv1alpha1.StepOutputs{{
				ValueFrom: "output.score",
				Name:      "myscore",
			}},
		},
	}, v1alpha1.StepStatus{
		Phase: v1alpha1.WorkflowStepPhaseSucceeded,
	}, stepStatus)
	r.NoError(err)
	result, err := wfCtx.GetVar("myscore")
	r.NoError(err)
	resultInt, err := result.Int64()
	r.NoError(err)
	r.Equal(int(resultInt), 99)
	r.Equal(stepStatus["mystep"].Phase, v1alpha1.WorkflowStepPhaseSucceeded)

	taskValue = cuectx.CompileString(`output: $returns: score: 99`)
	stepStatus = make(map[string]v1alpha1.StepStatus)
	err = Output(wfCtx, taskValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Properties: &runtime.RawExtension{
				Raw: []byte("{\"name\":\"mystep\"}"),
			},
			Outputs: oamv1alpha1.StepOutputs{{
				ValueFrom: "output.$returns.score",
				Name:      "myscore2",
			}},
		},
	}, v1alpha1.StepStatus{
		Phase: v1alpha1.WorkflowStepPhaseSucceeded,
	}, stepStatus)
	r.NoError(err)
	result, err = wfCtx.GetVar("myscore2")
	r.NoError(err)
	resultInt, err = result.Int64()
	r.NoError(err)
	r.Equal(int(resultInt), 99)
	r.Equal(stepStatus["mystep"].Phase, v1alpha1.WorkflowStepPhaseSucceeded)

	taskValue = cuectx.CompileString(`output: $returns: score: 99`)
	stepStatus = make(map[string]v1alpha1.StepStatus)
	err = Output(wfCtx, taskValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Properties: &runtime.RawExtension{
				Raw: []byte("{\"name\":\"mystep\"}"),
			},
			Outputs: oamv1alpha1.StepOutputs{{
				ValueFrom: "output.score",
				Name:      "myscore3",
			}},
		},
	}, v1alpha1.StepStatus{
		Phase: v1alpha1.WorkflowStepPhaseSucceeded,
	}, stepStatus)
	r.NoError(err)
	result, err = wfCtx.GetVar("myscore3")
	r.NoError(err)
	resultInt, err = result.Int64()
	r.NoError(err)
	r.Equal(int(resultInt), 99)
	r.Equal(stepStatus["mystep"].Phase, v1alpha1.WorkflowStepPhaseSucceeded)
}

func mockContext(t *testing.T) wfContext.Context {
	cli := &test.MockClient{
		MockCreate: func(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
			return nil
		},
		MockPatch: func(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			return nil
		},
		MockGet: func(ctx context.Context, key client.ObjectKey, obj client.Object) error {
			return nil
		},
	}
	singleton.KubeClient.Set(cli)
	wfCtx, err := wfContext.NewContext(context.Background(), "default", "v1", nil)
	require.NoError(t, err)
	return wfCtx
}

// A template with a definition holding a hidden field, once a provider has
// filled its $returns, does not survive being exported and compiled again.
const definitionAfterAProvider = `
import "vela/time"

#A: {
	r:    int
	_why: "!"
	out: [if r > 1 {"big\(_why)"}, "small"][0]
}
id: "x"
t: time.#DateToTimestamp & {$params: date: "2026-12-03T10:00:00Z"}
`

// compileOffline compiles src as a step template, with the provider packages
// built in and no external ones read from a cluster.
func compileOffline(t *testing.T, src string) cue.Value {
	t.Helper()
	enabled := providers.EnableExternalPackageForDefaultCompiler
	providers.EnableExternalPackageForDefaultCompiler = false
	t.Cleanup(func() { providers.EnableExternalPackageForDefaultCompiler = enabled })
	v, err := providers.DefaultCompiler.Get().CompileString(context.Background(), src)
	require.NoError(t, err)
	return v
}

func TestOutputBesideADefinitionWithAHiddenField(t *testing.T) {
	r := require.New(t)
	taskValue := compileOffline(t, definitionAfterAProvider)
	wfCtx := mockContext(t)
	err := Output(wfCtx, taskValue, oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:    "record",
			Outputs: oamv1alpha1.StepOutputs{{Name: "dep", ValueFrom: "id"}},
		},
	}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
	r.NoError(err)
	dep, err := wfCtx.GetVar("dep")
	r.NoError(err)
	s, err := dep.String()
	r.NoError(err)
	r.Equal("x", s)
}

func TestOutputReportsTheFirstLookupError(t *testing.T) {
	r := require.New(t)
	err := Output(mockContext(t), cuecontext.New().CompileString(`id: "x"`), oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:    "record",
			Outputs: oamv1alpha1.StepOutputs{{Name: "dep", ValueFrom: "missing"}},
		},
	}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
	r.Error(err)
	r.Contains(err.Error(), "var(path=missing) not exist")
	r.NotContains(err.Error(), "$returns")
}

func TestOutputReportsTheErrorOfAPathThatHoldsOne(t *testing.T) {
	r := require.New(t)
	err := Output(mockContext(t), cuecontext.New().CompileString(`a: {}, id: a.b`), oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:    "record",
			Outputs: oamv1alpha1.StepOutputs{{Name: "dep", ValueFrom: "id"}},
		},
	}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
	r.Error(err)
	r.Contains(err.Error(), "undefined field: b")
	r.NotContains(err.Error(), "$returns")
}

func TestOutputFallsBackToAProvidersReturns(t *testing.T) {
	for valueFrom, src := range map[string]string{
		"output.score":      `output: $returns: score: 99`,
		"step.output.score": `step: output: $returns: score: 99`,
	} {
		t.Run(valueFrom, func(t *testing.T) {
			r := require.New(t)
			wfCtx := mockContext(t)
			err := Output(wfCtx, cuecontext.New().CompileString(src), oamv1alpha1.WorkflowStep{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "record",
					Outputs: oamv1alpha1.StepOutputs{{Name: "score", ValueFrom: valueFrom}},
				},
			}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
			r.NoError(err)
			score, err := wfCtx.GetVar("score")
			r.NoError(err)
			n, err := score.Int64()
			r.NoError(err)
			r.Equal(int64(99), n)
		})
	}
}

// A script, unlike a path, is evaluated against the whole task value exported
// and compiled again, which still loses a definition's hidden fields once a
// provider has filled the value.
func TestOutputScriptBesideADefinitionWithAHiddenField(t *testing.T) {
	t.Skip("known gap (#393): script outputs export and recompile the whole task value, losing hidden fields on definitions after a provider fills $returns")
	r := require.New(t)
	wfCtx := mockContext(t)
	err := Output(wfCtx, compileOffline(t, definitionAfterAProvider), oamv1alpha1.WorkflowStep{
		WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:    "record",
			Outputs: oamv1alpha1.StepOutputs{{Name: "dep", ValueFrom: `id + "!"`}},
		},
	}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
	r.NoError(err)
	dep, err := wfCtx.GetVar("dep")
	r.NoError(err)
	s, err := dep.String()
	r.NoError(err)
	r.Equal("x!", s)
}

func TestOutputDoesNotFallBackToAnErroredReturns(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		valueFrom string
		wantErr   string
	}{
		{
			name:      "script against missing field in $returns",
			src:       `output: $returns: {}`,
			valueFrom: `output.score + 1`,
			wantErr:   "score",
		},
		{
			name:      "script against undefined nested field in $returns",
			src:       `output: $returns: a: {}`,
			valueFrom: `output.a.b + "!"`,
			wantErr:   "a",
		},
		{
			name:      "script against mismatched $returns type",
			src:       `output: $returns: score: "bad"`,
			valueFrom: `output.score + 1`,
			wantErr:   "score",
		},
		{
			name:      "path against conflicted $returns field",
			src:       `output: $returns: score: 1 & 2`,
			valueFrom: `output.score`,
			wantErr:   "conflicting values",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := require.New(t)
			wfCtx := mockContext(t)
			err := Output(wfCtx, cuecontext.New().CompileString(tc.src), oamv1alpha1.WorkflowStep{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "record",
					Outputs: oamv1alpha1.StepOutputs{{Name: "score", ValueFrom: tc.valueFrom}},
				},
			}, v1alpha1.StepStatus{Name: "record", Phase: v1alpha1.WorkflowStepPhaseSucceeded}, map[string]v1alpha1.StepStatus{})
			r.Error(err)
			r.Contains(err.Error(), tc.wantErr)
		})
	}
}
