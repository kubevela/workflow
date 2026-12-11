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

package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/kubevela/workflow/pkg/features"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	featuregatetesting "k8s.io/component-base/featuregate/testing"

	"cuelang.org/go/cue/cuecontext"
	"github.com/google/go-cmp/cmp"
	"github.com/kubevela/pkg/util/slices"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	monitorContext "github.com/kubevela/pkg/monitor/context"
	"github.com/kubevela/workflow/api/v1alpha1"
	wfContext "github.com/kubevela/workflow/pkg/context"
	"github.com/kubevela/workflow/pkg/cue/process"
	"github.com/kubevela/workflow/pkg/providers"
	"github.com/kubevela/workflow/pkg/tasks/builtin"
	"github.com/kubevela/workflow/pkg/tasks/custom"
	"github.com/kubevela/workflow/pkg/types"
	"github.com/kubevela/workflow/pkg/utils"

	oamv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
)

var _ = Describe("Test Workflow", func() {

	defaultMode := oamv1alpha1.WorkflowExecuteMode{
		Steps:    v1alpha1.WorkflowModeStep,
		SubSteps: v1alpha1.WorkflowModeDAG,
	}

	dagMode := oamv1alpha1.WorkflowExecuteMode{
		Steps:    v1alpha1.WorkflowModeDAG,
		SubSteps: v1alpha1.WorkflowModeDAG,
	}

	BeforeEach(func() {
		cm := &corev1.ConfigMap{}
		cmJson, err := yaml.YAMLToJSON([]byte(cmYaml))
		Expect(err).ToNot(HaveOccurred())
		err = json.Unmarshal(cmJson, cm)
		Expect(err).ToNot(HaveOccurred())
		err = k8sClient.Create(context.Background(), cm)
		if err != nil && !kerrors.IsAlreadyExists(err) {
			Expect(err).ToNot(HaveOccurred())
		}
	})
	It("Workflow test for failed", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "failed",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:  "s2",
						Type:  "failed",
						Phase: v1alpha1.WorkflowStepPhaseFailed,
					},
				},
			},
		})).Should(BeEquivalentTo(""))

		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})

		instance.Status = v1alpha1.WorkflowRunStatus{}
		wf = New(instance)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s2",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test failed with sub steps", func() {
		By("Test failed with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "failed",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s2",
					Type:  "step-group",
					Phase: v1alpha1.WorkflowStepPhaseFailed,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:  "s2-sub2",
						Type:  "failed",
						Phase: v1alpha1.WorkflowStepPhaseFailed,
					},
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test forEach", func() {
		items := func(v string) *apiextensionsv1.JSON { return &apiextensionsv1.JSON{Raw: []byte(v)} }
		single := func(typ string, mode oamv1alpha1.WorkflowMode) oamv1alpha1.WorkflowStep {
			return oamv1alpha1.WorkflowStep{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "loop", Type: typ},
				ForEach:          &oamv1alpha1.ForEach{Items: items(`["a","b"]`), Mode: mode},
			}
		}
		group := func(forEachMode, groupMode oamv1alpha1.WorkflowMode, body ...oamv1alpha1.WorkflowStepBase) oamv1alpha1.WorkflowStep {
			return oamv1alpha1.WorkflowStep{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "loop", Type: "step-group"},
				Mode:             groupMode,
				ForEach:          &oamv1alpha1.ForEach{Items: items(`["a","b"]`), Mode: forEachMode},
				SubSteps:         body,
			}
		}
		subPhases := func(status v1alpha1.WorkflowRunStatus) map[string]v1alpha1.WorkflowStepPhase {
			phases := map[string]v1alpha1.WorkflowStepPhase{}
			for _, sub := range status.Steps[1].SubStepsStatus {
				phases[sub.Name] = sub.Phase
			}
			return phases
		}
		run := func(steps ...oamv1alpha1.WorkflowStep) (*types.WorkflowInstance, v1alpha1.WorkflowRunPhase) {
			instance, runners := makeTestCase(append([]oamv1alpha1.WorkflowStep{
				{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "s1", Type: "success"}},
			}, steps...))
			state, err := New(instance).ExecuteRunners(monitorContext.NewTraceContext(context.Background(), "test-app"), runners)
			Expect(err).ToNot(HaveOccurred())
			return instance, state
		}

		By("Test a single step runs once per item")
		instance, state := run(single("success", ""), oamv1alpha1.WorkflowStep{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "s3", Type: "success"}})
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status.Steps[1], v1alpha1.WorkflowStepStatus{
			StepStatus: v1alpha1.StepStatus{ID: "loop", Name: "loop", Type: "success", Phase: v1alpha1.WorkflowStepPhaseSucceeded},
			SubStepsStatus: []v1alpha1.StepStatus{
				{Name: "loop-0", Type: "success", Phase: v1alpha1.WorkflowStepPhaseSucceeded},
				{Name: "loop-1", Type: "success", Phase: v1alpha1.WorkflowStepPhaseSucceeded},
			},
		})).Should(BeEquivalentTo(""))
		Expect(instance.Status.Steps[2].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseSucceeded))

		By("Test step mode holds the next item while one is running")
		instance, state = run(single("running", ""))
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		Expect(instance.Status.Steps[1].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseRunning))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0": v1alpha1.WorkflowStepPhaseRunning,
		}))

		By("Test dag mode runs every item at once")
		instance, _ = run(single("running", v1alpha1.WorkflowModeDAG))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0": v1alpha1.WorkflowStepPhaseRunning,
			"loop-1": v1alpha1.WorkflowStepPhaseRunning,
		}))

		By("Test a failed item fails the loop and skips the rest")
		instance, state = run(single("terminate", ""), oamv1alpha1.WorkflowStep{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "s3", Type: "success"}})
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
		Expect(instance.Status.Steps[1].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseFailed))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0": v1alpha1.WorkflowStepPhaseFailed,
			"loop-1": v1alpha1.WorkflowStepPhaseSkipped,
		}))

		By("Test items in dag, sub-steps in step order within each item")
		instance, _ = run(group(v1alpha1.WorkflowModeDAG, v1alpha1.WorkflowModeStep,
			oamv1alpha1.WorkflowStepBase{Name: "deploy", Type: "running"},
			oamv1alpha1.WorkflowStepBase{Name: "verify", Type: "success"}))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0-deploy": v1alpha1.WorkflowStepPhaseRunning,
			"loop-1-deploy": v1alpha1.WorkflowStepPhaseRunning,
		}))

		By("Test items in step order, sub-steps in dag within each item")
		instance, _ = run(group("", v1alpha1.WorkflowModeDAG,
			oamv1alpha1.WorkflowStepBase{Name: "deploy", Type: "running"},
			oamv1alpha1.WorkflowStepBase{Name: "verify", Type: "success"}))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0-deploy": v1alpha1.WorkflowStepPhaseRunning,
			"loop-0-verify": v1alpha1.WorkflowStepPhaseSucceeded,
		}))

		By("Test a body dependsOn that fails skips its dependent")
		instance, _ = run(group(v1alpha1.WorkflowModeDAG, v1alpha1.WorkflowModeDAG,
			oamv1alpha1.WorkflowStepBase{Name: "deploy", Type: "failed-after-retries"},
			oamv1alpha1.WorkflowStepBase{Name: "verify", Type: "success", DependsOn: []string{"deploy"}}))
		Expect(subPhases(instance.Status)).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"loop-0-deploy": v1alpha1.WorkflowStepPhaseFailed,
			"loop-0-verify": v1alpha1.WorkflowStepPhaseSkipped,
			"loop-1-deploy": v1alpha1.WorkflowStepPhaseFailed,
			"loop-1-verify": v1alpha1.WorkflowStepPhaseSkipped,
		}))
	})

	It("Workflow test for timeout", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s2",
					If:      "status.s1.succeeded",
					Type:    "running",
					Timeout: "1s",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s4",
					If:   "status.s2.timeout",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		time.Sleep(1 * time.Second)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:   "s2",
						Type:   "running",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:   "s3",
						Type:   "success",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:  "s4",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
			},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test for timeout with suspend", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s2",
					If:      "status.s1.timeout",
					Type:    "suspend",
					Timeout: "1s",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s4",
					If:      "status.s1.succeeded",
					Type:    "suspend",
					Timeout: "1s",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s5",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		time.Sleep(1 * time.Second)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:   "s2",
						Type:   "suspend",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:  "s3",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:   "s4",
						Type:   "suspend",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					},
				}, {
					StepStatus: v1alpha1.StepStatus{
						Name:   "s5",
						Type:   "success",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					},
				},
			},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test for timeout with sub steps", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name:    "s2-sub2",
						Type:    "running",
						Timeout: "1s",
					},
					{
						Name:    "s2-suspend",
						Type:    "suspend",
						Timeout: "1s",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		time.Sleep(1 * time.Second)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTimeout,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						Type:   "running",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					}, {
						Name:   "s2-suspend",
						Type:   "suspend",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s3",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}},
		})).Should(BeEquivalentTo(""))

		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s2",
					Type:    "step-group",
					Timeout: "1s",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "running",
					},
					{
						Name: "s2-suspend",
						Type: "suspend",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		time.Sleep(1 * time.Second)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus = instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTimeout,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						Type:   "running",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					}, {
						Name:   "s2-suspend",
						Type:   "suspend",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTimeout,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s3",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test skipped with sub steps", func() {
		By("Test skipped with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "failed",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:   "s1",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:   "s2-sub1",
						Type:   "success",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					}, {
						Name:   "s2-sub2",
						Type:   "failed",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s3",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test if-always with sub steps", func() {
		By("Test if-always with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					If:   "always",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name:      "s2-sub1",
						DependsOn: []string{"s2-sub2"},
						If:        "always",
						Type:      "success",
					},
					{
						Name: "s2-sub2",
						Type: "failed-after-retries",
					},
					{
						Name: "s2-sub3",
						Type: "terminate",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Dependencies: written("s2-sub1", "s2-sub2"),
			Mode:         defaultMode,
			Terminated:   true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:   "s1",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						Type:   "failed-after-retries",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonFailedAfterRetries,
					}, {
						Name:   "s2-sub3",
						Type:   "terminate",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTerminate,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s3",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test success with sub steps", func() {
		By("Test success with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "success",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s2",
					Type:  "step-group",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:  "s2-sub2",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))

		By("Test success with step group and empty subSteps")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf = New(instance)
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s2",
					Type:  "step-group",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test for failed after retries with suspend", func() {
		By("Test failed-after-retries in StepByStep mode with suspend")
		featuregatetesting.SetFeatureGateDuringTest(GinkgoT(), utilfeature.DefaultFeatureGate, features.EnableSuspendOnFailure, true)
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:    defaultMode,
			Message: types.MessageSuspendFailedAfterRetries,
			Suspend: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}},
		})).Should(BeEquivalentTo(""))

		By("Test failed-after-retries in DAG mode with suspend")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		instance.Mode = &oamv1alpha1.WorkflowExecuteMode{
			Steps: v1alpha1.WorkflowModeDAG,
		}
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		workflowStatus = instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:    dagMode,
			Message: types.MessageSuspendFailedAfterRetries,
			Suspend: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test if always", func() {
		By("Test if always in StepByStep mode")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					If:   "always",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s4",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s5",
					If:   "always",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Suspend:    false,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s4",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s5",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))

		By("Test if always in DAG mode")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "failed-after-retries",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s3",
					DependsOn: []string{"s2"},
					If:        "always",
					Type:      "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s4",
					DependsOn: []string{"s3"},
					Type:      "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s5",
					DependsOn: []string{"s3"},
					If:        "always",
					Type:      "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s6",
					DependsOn: []string{"s1", "s5"},
					Type:      "success",
				},
			},
		})
		instance.Mode = &oamv1alpha1.WorkflowExecuteMode{
			Steps: v1alpha1.WorkflowModeDAG,
		}
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		workflowStatus = instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Dependencies: written("s3", "s2", "s4", "s3", "s5", "s3", "s6", "s1", "s6", "s5"),
			Mode:         dagMode,
			Terminated:   true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s4",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s5",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s6",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test if expressions", func() {
		By("Test if expressions in StepByStep mode")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					If:   "status.s1.failed",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					If:   "status.s1.succeeded",
					Type: "success",
					Outputs: oamv1alpha1.StepOutputs{
						{
							Name:      "test",
							ValueFrom: "context.name",
						},
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s4",
					Inputs: oamv1alpha1.StepInputs{
						{
							From:         "test",
							ParameterKey: "",
						},
					},
					If:   `inputs.test == "app"`,
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		workflowStatus := instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Mode:    defaultMode,
			Suspend: false,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s4",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))

		By("Test if expressions in DAG mode")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					If:   "status.s1.failed",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s3",
					DependsOn: []string{"s2"},
					If:        "status.s1.succeeded",
					Type:      "success",
					Outputs: oamv1alpha1.StepOutputs{
						{
							Name:      "test",
							ValueFrom: "context.name",
						},
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:      "s4",
					DependsOn: []string{"s3"},
					Inputs: oamv1alpha1.StepInputs{
						{
							From:         "test",
							ParameterKey: "",
						},
					},
					If:   `inputs.test == "app"`,
					Type: "success",
				},
			},
		})
		instance.Mode = &oamv1alpha1.WorkflowExecuteMode{
			Steps: v1alpha1.WorkflowModeDAG,
		}
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		workflowStatus = instance.Status
		Expect(workflowStatus.ContextBackend.Name).Should(BeEquivalentTo("workflow-" + instance.Name + "-context"))
		workflowStatus.ContextBackend = nil
		cleanStepTimeStamp(&workflowStatus)
		Expect(cmp.Diff(workflowStatus, v1alpha1.WorkflowRunStatus{
			Dependencies: written("s3", "s2", "s4", "s3"),
			Mode:         dagMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "success",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s4",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Workflow test if expressions with sub steps", func() {
		By("Test if expressions with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					If:   "status.s1.timeout",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2_sub1",
						If:   "always",
						Type: "success",
					},
					{
						Name: "s2_sub2",
						Type: "failed-after-retries",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					If:   "status.s1.succeeded",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s3_sub1",
						If:   "status.s2_sub1.skipped",
						Type: "success",
					},
					{
						Name: "s3_sub2",
						Type: "failed-after-retries",
					},
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateFailed))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:   "s2_sub1",
						Type:   "success",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					}, {
						Name:   "s2_sub2",
						Type:   "failed-after-retries",
						Phase:  v1alpha1.WorkflowStepPhaseSkipped,
						Reason: types.StatusReasonSkip,
					},
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s3",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s3_sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s3_sub2",
						Type:   "failed-after-retries",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonFailedAfterRetries,
					},
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Test failed after retries with sub steps", func() {
		By("Test failed-after-retries with step group in StepByStep mode")
		featuregatetesting.SetFeatureGateDuringTest(GinkgoT(), utilfeature.DefaultFeatureGate, features.EnableSuspendOnFailure, true)
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "failed-after-retries",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:    defaultMode,
			Message: types.MessageSuspendFailedAfterRetries,
			Suspend: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						Type:   "failed-after-retries",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonFailedAfterRetries,
					},
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("Test get backoff time and clean", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "wait-with-set-var",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		_, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		wfCtx, err := wfContext.LoadContext(ctx, instance.Namespace, instance.Name, instance.Status.ContextBackend.Name)
		Expect(err).ToNot(HaveOccurred())
		e := &engine{
			status: &instance.Status,
			wfCtx:  wfCtx,
		}
		interval := e.getBackoffWaitTime()
		Expect(interval).Should(BeEquivalentTo(minWorkflowBackoffWaitTime))

		By("Test get backoff time")
		for i := 0; i < 4; i++ {
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			interval := e.getBackoffWaitTime()
			Expect(interval).Should(BeEquivalentTo(minWorkflowBackoffWaitTime))
		}

		for i := 0; i < 6; i++ {
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			interval := e.getBackoffWaitTime()
			Expect(interval).Should(BeEquivalentTo(int(0.05 * math.Pow(2, float64(i+5)))))
		}

		for i := 0; i < 10; i++ {
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			interval = e.getBackoffWaitTime()
			Expect(interval).Should(BeEquivalentTo(types.MaxWorkflowWaitBackoffTime))
		}

		By("Test get backoff time after clean")
		wfContext.CleanupMemoryStore(instance.Name, instance.Namespace)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		wfCtx, err = wfContext.LoadContext(ctx, instance.Namespace, instance.Name, instance.Status.ContextBackend.Name)
		Expect(err).ToNot(HaveOccurred())
		e = &engine{
			status: &instance.Status,
			wfCtx:  wfCtx,
		}
		interval = e.getBackoffWaitTime()
		Expect(interval).Should(BeEquivalentTo(minWorkflowBackoffWaitTime))
	})

	It("Test get backoff time with timeout", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s1",
					Timeout: "30s",
					Type:    "wait-with-set-var",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		_, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())

		By("Test get backoff time")
		for i := 0; i < 10; i++ {
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
		}

		Expect(int(math.Ceil(wf.GetBackoffWaitTime().Seconds()))).Should(Equal(30))
	})

	It("Test forEach under EnableSuspendOnFailure behaves as the step-group it expands to", func() {
		featuregatetesting.SetFeatureGateDuringTest(GinkgoT(), utilfeature.DefaultFeatureGate, features.EnableSuspendOnFailure, true)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		run := func(step oamv1alpha1.WorkflowStep) (v1alpha1.WorkflowRunPhase, v1alpha1.WorkflowRunStatus) {
			instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{step})
			state, err := New(instance).ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			return state, instance.Status
		}
		loopState, loop := run(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "loop", Type: "failed-after-retries"},
			ForEach:          &oamv1alpha1.ForEach{Items: &apiextensionsv1.JSON{Raw: []byte(`["a","b"]`)}},
		})
		groupState, group := run(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "loop", Type: "step-group"},
			Mode:             v1alpha1.WorkflowModeStep,
			SubSteps: []oamv1alpha1.WorkflowStepBase{
				{Name: "loop-0", Type: "failed-after-retries"},
				{Name: "loop-1", Type: "failed-after-retries"},
			},
		})
		Expect(loopState).Should(Equal(groupState))
		Expect(loop.Message).Should(Equal(group.Message))
		Expect(loop.Steps[0].Phase).Should(Equal(group.Steps[0].Phase))
		Expect(subPhasesOf(loop.Steps[0])).Should(Equal(subPhasesOf(group.Steps[0])))
	})

	It("Test a new run drops the lists earlier runs pinned", func() {
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		loop := oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "loop", Type: "success"},
			ForEach:          &oamv1alpha1.ForEach{Items: &apiextensionsv1.JSON{Raw: []byte(`["a","b"]`)}},
		}
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{loop})
		_, err := New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		store := instance.Status.ContextBackend.Name
		wfCtx, err := wfContext.LoadContext(ctx, instance.Namespace, instance.Name, store)
		Expect(err).ToNot(HaveOccurred())
		Expect(wfCtx.GetStore().Data).Should(HaveKey(builtin.PinnedItemsKey("loop")))

		// the next run of the same workflow: fresh status, the same context ConfigMap
		next, runners := makeTestCase([]oamv1alpha1.WorkflowStep{{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "s1", Type: "success"}}})
		next.Name = instance.Name
		next.ChildOwnerReferences = instance.ChildOwnerReferences
		_, err = New(next).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(next.Status.ContextBackend.Name).Should(Equal(store))
		wfCtx, err = wfContext.LoadContext(ctx, next.Namespace, next.Name, store)
		Expect(err).ToNot(HaveOccurred())
		Expect(wfCtx.GetStore().Data).ShouldNot(HaveKey(builtin.PinnedItemsKey("loop")))
	})

	It("Test restarting a looped group from a failed sub-step keeps the item's succeeded ones", func() {
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		flakyFails = true
		defer func() { flakyFails = false }()
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "rollout", Type: "step-group"},
			Mode:             v1alpha1.WorkflowModeStep,
			ForEach:          &oamv1alpha1.ForEach{Items: &apiextensionsv1.JSON{Raw: []byte(`["a","b"]`)}},
			SubSteps: []oamv1alpha1.WorkflowStepBase{
				{Name: "deploy", Type: "counted"},
				{Name: "verify", Type: "flaky"},
			},
		}})
		delete(countedRuns, "rollout-0-deploy")
		delete(countedRuns, "rollout-1-deploy")
		state, err := New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
		Expect(subPhasesOf(instance.Status.Steps[0])["rollout-0-verify"]).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseFailed))

		By("restarting from the failed verify, as RestartFromStep does")
		instance.Status.Terminated = false
		instance.Status.Finished = false
		steps, _, err := utils.CleanStatusFromStep(instance.Steps, instance.Status.Steps, oamv1alpha1.WorkflowExecuteMode{}, nil, "rollout-0-verify")
		Expect(err).ToNot(HaveOccurred())
		instance.Status.Steps = steps
		flakyFails = false
		state, err = New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		Expect(countedRuns["rollout-0-deploy"]).Should(Equal(1), "the item's succeeded deploy is not run again")
		Expect(countedRuns["rollout-1-deploy"]).Should(Equal(1))
	})

	It("Test a keyed loop names its items by key and restarts from one by name", func() {
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		flakyFails = true
		defer func() { flakyFails = false }()
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "rollout", Type: "step-group"},
			Mode:             v1alpha1.WorkflowModeStep,
			ForEach: &oamv1alpha1.ForEach{
				Items: &apiextensionsv1.JSON{Raw: []byte(`[{"cluster":"prod-us"},{"cluster":"prod-us-shop"}]`)},
				Key:   []string{"cluster"},
			},
			SubSteps: []oamv1alpha1.WorkflowStepBase{
				{Name: "deploy", Type: "counted"},
				{Name: "verify", Type: "flaky"},
			},
		}})
		delete(countedRuns, "rollout-prod-us-deploy")
		delete(countedRuns, "rollout-prod-us-shop-deploy")
		_, err := New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(subPhasesOf(instance.Status.Steps[0])).Should(Equal(map[string]v1alpha1.WorkflowStepPhase{
			"rollout-prod-us-deploy":      v1alpha1.WorkflowStepPhaseSucceeded,
			"rollout-prod-us-verify":      v1alpha1.WorkflowStepPhaseFailed,
			"rollout-prod-us-shop-deploy": v1alpha1.WorkflowStepPhaseSkipped,
			"rollout-prod-us-shop-verify": v1alpha1.WorkflowStepPhaseSkipped,
		}))
		Expect(instance.Status.Steps[0].Message).Should(HavePrefix("item 0 (prod-us) failed at verify"))

		By("restarting from the failed verify by its keyed name, as RestartFromStep does")
		cm := &corev1.ConfigMap{}
		Expect(k8sClient.Get(context.Background(), client.ObjectKey{Namespace: instance.Namespace, Name: instance.Status.ContextBackend.Name}, cm)).Should(Succeed())
		instance.Status.Terminated = false
		instance.Status.Finished = false
		steps, cm, err := utils.CleanStatusFromStep(instance.Steps, instance.Status.Steps, oamv1alpha1.WorkflowExecuteMode{}, cm, "rollout-prod-us-verify")
		Expect(err).ToNot(HaveOccurred())
		Expect(k8sClient.Update(context.Background(), cm)).Should(Succeed())
		instance.Status.Steps = steps
		flakyFails = false
		state, err := New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		Expect(countedRuns["rollout-prod-us-deploy"]).Should(Equal(1), "the item's succeeded deploy is not run again")
		Expect(countedRuns["rollout-prod-us-shop-deploy"]).Should(Equal(1))
	})

	It("Test forEach reports a suspended or timed out loop", func() {
		items := &apiextensionsv1.JSON{Raw: []byte(`["a","b","c"]`)}
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")

		By("a suspended item suspends the loop, not only the last one")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "wait", Type: "suspend"},
			ForEach:          &oamv1alpha1.ForEach{Items: items},
		}})
		state, err := New(instance).ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		Expect(instance.Status.Steps[0].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseSuspending))

		By("a loop past its timeout fails, while an item is still pending")
		pending = true
		defer func() { pending = false }()
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "wait-for-it", Type: "pending", Timeout: "1m"},
			ForEach:          &oamv1alpha1.ForEach{Items: items},
		}})
		wf := New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(instance.Status.Steps[0].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseRunning))
		instance.Status.Steps[0].FirstExecuteTime = metav1.NewTime(time.Now().Add(-2 * time.Minute))
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(instance.Status.Steps[0].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseFailed))
		Expect(instance.Status.Steps[0].Reason).Should(BeEquivalentTo(types.StatusReasonTimeout))
	})

	It("Test get suspend backoff time inside a forEach", func() {
		run := func(steps ...oamv1alpha1.WorkflowStep) (*types.WorkflowInstance, WorkflowExecutor) {
			instance, runners := makeTestCase(steps)
			ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
			wf := New(instance)
			_, err := wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			return instance, wf
		}
		seconds := func(wf WorkflowExecutor) int {
			return int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))
		}
		backoff := func(steps ...oamv1alpha1.WorkflowStep) int {
			_, wf := run(steps...)
			return seconds(wf)
		}
		items := &apiextensionsv1.JSON{Raw: []byte(`["a","b"]`)}

		By("a looped suspend step with a duration")
		Expect(backoff(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
				Name:       "wait",
				Type:       "suspend",
				Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)},
			},
			ForEach: &oamv1alpha1.ForEach{Items: items},
		})).Should(Equal(30))

		By("a suspend sub-step with a duration in a looped group")
		Expect(backoff(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "rollout", Type: "step-group"},
			ForEach:          &oamv1alpha1.ForEach{Items: items},
			SubSteps: []oamv1alpha1.WorkflowStepBase{{
				Name:       "wait",
				Type:       "suspend",
				Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)},
			}},
		})).Should(Equal(30))

		By("a suspend sub-step's own timeout in a looped group")
		Expect(backoff(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "rollout", Type: "step-group"},
			ForEach:          &oamv1alpha1.ForEach{Items: items},
			SubSteps:         []oamv1alpha1.WorkflowStepBase{{Name: "wait", Type: "suspend", Timeout: "1m"}},
		})).Should(Equal(60))

		By("a loop behind another step reads only its own passes")
		looped := oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "wait", Type: "suspend", Timeout: "1m"},
			ForEach:          &oamv1alpha1.ForEach{Items: items},
		}
		Expect(backoff(oamv1alpha1.WorkflowStep{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "first", Type: "success"},
		}, looped)).Should(Equal(60))

		By("a pass the body does not hold is not read")
		instance, wf := run(looped)
		loop := &instance.Status.Steps[0]
		loop.SubStepsStatus = append(loop.SubStepsStatus, v1alpha1.StepStatus{
			Name:             "wait-0-renamed",
			Phase:            v1alpha1.WorkflowStepPhaseSuspending,
			FirstExecuteTime: metav1.NewTime(time.Now().Add(-59 * time.Second)),
		})
		Expect(seconds(wf)).Should(Equal(60))
	})

	It("Test cases do not share a workflow context", func() {
		run := func(step oamv1alpha1.WorkflowStep) *workflowExecutor {
			instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{step})
			ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
			wf := New(instance)
			_, err := wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			_, err = wf.ExecuteRunners(ctx, runners)
			Expect(err).ToNot(HaveOccurred())
			return wf.(*workflowExecutor)
		}
		run(oamv1alpha1.WorkflowStep{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
			Name:       "s1",
			Type:       "suspend",
			Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)},
		}})
		wf := run(oamv1alpha1.WorkflowStep{WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "s1", Type: "suspend"}})
		Expect(wf.GetSuspendBackoffWaitTime()).Should(BeZero(), "the first case's resume time must not reach the second")
	})

	It("Test get suspend backoff time takes a partly elapsed timeout", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{{
			WorkflowStepBase: oamv1alpha1.WorkflowStepBase{Name: "group", Type: "step-group"},
			SubSteps: []oamv1alpha1.WorkflowStepBase{
				{Name: "sub1", Type: "suspend", Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)}},
				{Name: "sub2", Type: "suspend", Timeout: "1m"},
			},
		}})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		_, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())

		// sub2 started 50s ago, so 10s of its minute remain: sooner than sub1's 30s.
		subs := instance.Status.Steps[0].SubStepsStatus
		Expect(subs).Should(HaveLen(2))
		for i := range subs {
			if subs[i].Name == "sub2" {
				subs[i].FirstExecuteTime = metav1.NewTime(time.Now().Add(-50 * time.Second))
			}
		}
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(10))
	})

	It("Test get suspend backoff time", func() {
		By("if there's no timeout and duration, return 0")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "suspend",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		_, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(0))

		By("return timeout if it's specified")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s1",
					Type:    "suspend",
					Timeout: "1m",
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(60))

		By("return duration if it's specified")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:       "s1",
					Type:       "suspend",
					Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)},
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(30))

		By("return the minimum of the timeout and duration")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:       "s1",
					Type:       "suspend",
					Timeout:    "1m",
					Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"30s"}`)},
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(30))

		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:       "s1",
					Type:       "suspend",
					Timeout:    "30s",
					Properties: &runtime.RawExtension{Raw: []byte(`{"duration":"1m"}`)},
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(30))

		By("return 0 if the value is invalid")
		instance, runners = makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name:    "s1",
					Type:    "suspend",
					Timeout: "test",
				},
			},
		})
		ctx = monitorContext.NewTraceContext(context.Background(), "test-app")
		wf = New(instance)
		_, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(int(math.Ceil(wf.GetSuspendBackoffWaitTime().Seconds()))).Should(Equal(0))
	})

	It("test for suspend", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "suspend",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		wfStatus := instance.Status
		wfStatus.ContextBackend = nil
		cleanStepTimeStamp(&wfStatus)
		Expect(cmp.Diff(wfStatus, v1alpha1.WorkflowRunStatus{
			Mode:    defaultMode,
			Suspend: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					ID:     "s2",
					Type:   "suspend",
					Reason: types.StatusReasonSuspend,
					Phase:  v1alpha1.WorkflowStepPhaseSuspending,
				},
			}},
		})).Should(BeEquivalentTo(""))

		// check suspend...
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))

		// check resume
		instance.Status.Suspend = false
		instance.Status.Steps[1].Phase = v1alpha1.WorkflowStepPhaseSucceeded
		// check app meta changed
		instance.Labels = map[string]string{"for-test": "changed"}
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					ID:     "s2",
					Type:   "suspend",
					Reason: types.StatusReasonSuspend,
					Phase:  v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s3",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))

		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
	})

	It("test for suspend with sub steps", func() {
		By("Test suspend with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "suspend",
					},
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSuspending))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:    defaultMode,
			Suspend: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:  "s2",
					Type:  "step-group",
					Phase: v1alpha1.WorkflowStepPhaseSuspending,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						ID:     "s2-sub2",
						Type:   "suspend",
						Reason: types.StatusReasonSuspend,
						Phase:  v1alpha1.WorkflowStepPhaseSuspending,
					},
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("test for terminate", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "terminate",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "terminate",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTerminate,
				},
			}},
		})).Should(BeEquivalentTo(""))

		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
	})

	It("test for terminate with sub steps", func() {

		By("Test terminate with step group")
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "step-group",
				},
				SubSteps: []oamv1alpha1.WorkflowStepBase{
					{
						Name: "s2-sub1",
						Type: "success",
					},
					{
						Name: "s2-sub2",
						Type: "terminate",
					},
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode:       defaultMode,
			Terminated: true,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}, {
				StepStatus: v1alpha1.StepStatus{
					Name:   "s2",
					Type:   "step-group",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTerminate,
				},
				SubStepsStatus: []v1alpha1.StepStatus{
					{
						Name:  "s2-sub1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					}, {
						Name:   "s2-sub2",
						Type:   "terminate",
						Phase:  v1alpha1.WorkflowStepPhaseFailed,
						Reason: types.StatusReasonTerminate,
					},
				},
			}},
		})).Should(BeEquivalentTo(""))

		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateTerminated))
	})

	It("test for error", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "error",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).To(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: defaultMode,
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		})).Should(BeEquivalentTo(""))
	})

	It("skip workflow", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
	})

	It("skip workflow when cached step count exceeds status", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "success",
				},
			},
		})
		instance.Name = "app-skip-cache"
		instance.Status = v1alpha1.WorkflowRunStatus{
			Mode:      defaultMode,
			StartTime: metav1.Now(),
			Steps: []v1alpha1.WorkflowStepStatus{{
				StepStatus: v1alpha1.StepStatus{
					Name:  "s1",
					Type:  "success",
					Phase: v1alpha1.WorkflowStepPhaseSucceeded,
				},
			}},
		}

		cacheKey := StepStatusCacheKey(instance.Name, instance.Namespace)
		InitStepStatusCache(context.Background())
		StepStatusCache.Delete(cacheKey)
		DeferCleanup(func() {
			StepStatusCache.Delete(cacheKey)
		})
		StepStatusCache.Put(cacheKey, 2, stepStatusCacheTTL)

		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSkipped))
	})

	It("test for DAG", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "success",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "pending",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s3",
					Type: "success",
				},
			},
		})
		pending = true //nolint
		instance.Mode = &oamv1alpha1.WorkflowExecuteMode{
			Steps: v1alpha1.WorkflowModeDAG,
		}
		wf := New(instance)
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: dagMode,
			Steps: []v1alpha1.WorkflowStepStatus{
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s3",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s2",
						Type:  "pending",
						Phase: v1alpha1.WorkflowStepPhasePending,
					},
				},
			},
		})).Should(BeEquivalentTo(""))

		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))

		pending = false
		state, err = wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateSucceeded))
		instance.Status.ContextBackend = nil
		cleanStepTimeStamp(&instance.Status)
		Expect(cmp.Diff(instance.Status, v1alpha1.WorkflowRunStatus{
			Mode: dagMode,
			Steps: []v1alpha1.WorkflowStepStatus{
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s1",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s3",
						Type:  "success",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
				{
					StepStatus: v1alpha1.StepStatus{
						Name:  "s2",
						Type:  "pending",
						Phase: v1alpha1.WorkflowStepPhaseSucceeded,
					},
				},
			},
		})).Should(BeEquivalentTo(""))
	})

	It("step commit data without success", func() {
		instance, runners := makeTestCase([]oamv1alpha1.WorkflowStep{
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s1",
					Type: "wait-with-set-var",
				},
			},
			{
				WorkflowStepBase: oamv1alpha1.WorkflowStepBase{
					Name: "s2",
					Type: "success",
				},
			},
		})
		ctx := monitorContext.NewTraceContext(context.Background(), "test-app")
		wf := New(instance)
		state, err := wf.ExecuteRunners(ctx, runners)
		Expect(err).ToNot(HaveOccurred())
		Expect(state).Should(BeEquivalentTo(v1alpha1.WorkflowStateExecuting))
		Expect(instance.Status.Steps[0].Phase).Should(BeEquivalentTo(v1alpha1.WorkflowStepPhaseRunning))
		wfCtx, err := wfContext.LoadContext(ctx, instance.Namespace, instance.Name, instance.Status.ContextBackend.Name)
		Expect(err).ToNot(HaveOccurred())
		v, err := wfCtx.GetVar("saved")
		Expect(err).ToNot(HaveOccurred())
		saved, err := v.Bool()
		Expect(err).ToNot(HaveOccurred())
		Expect(saved).Should(BeEquivalentTo(true))
	})
})

// testCases numbers the instances makeTestCase builds. The workflow context and the
// step status cache are both keyed by the instance name, so each case gets its own.
var testCases int

func makeTestCase(steps []oamv1alpha1.WorkflowStep) (*types.WorkflowInstance, []types.TaskRunner) {
	testCases++
	name := fmt.Sprintf("app-%d", testCases)
	instance := &types.WorkflowInstance{
		WorkflowMeta: types.WorkflowMeta{
			ChildOwnerReferences: []metav1.OwnerReference{
				{
					APIVersion: v1alpha1.SchemeGroupVersion.String(),
					Kind:       v1alpha1.WorkflowRunKind,
					Name:       name,
					UID:        "test-uid",
					Controller: ptr.To(true),
				},
			},
			Name:      name,
			Namespace: "default",
		},
		Steps:  steps,
		Status: v1alpha1.WorkflowRunStatus{},
	}
	runners := []types.TaskRunner{}
	for _, step := range steps {
		if step.ForEach != nil {
			runners = append(runners, makeForEachRunner(step))
			continue
		}
		if step.SubSteps != nil {
			subStepRunners := []types.TaskRunner{}
			for _, subStep := range step.SubSteps {
				step := oamv1alpha1.WorkflowStep{
					WorkflowStepBase: subStep,
				}
				subStepRunners = append(subStepRunners, makeRunner(step, nil))
			}
			runners = append(runners, makeRunner(step, subStepRunners))
		} else {
			runners = append(runners, makeRunner(step, nil))
		}
	}
	return instance, runners
}

var pending bool

// flakyFails makes a "flaky" step fail while it is set; countedRuns counts how often
// each "counted" step ran.
var (
	flakyFails  bool
	countedRuns = map[string]int{}
)

func subPhasesOf(step v1alpha1.WorkflowStepStatus) map[string]v1alpha1.WorkflowStepPhase {
	phases := map[string]v1alpha1.WorkflowStepPhase{}
	for _, sub := range step.SubStepsStatus {
		phases[sub.Name] = sub.Phase
	}
	return phases
}

func makeForEachRunner(step oamv1alpha1.WorkflowStep) types.TaskRunner {
	mode := step.Mode
	if mode == "" {
		mode = v1alpha1.WorkflowModeDAG
	}
	loop, _ := builtin.ForEach(step, &types.TaskGeneratorOptions{
		ID:                 step.Name,
		ProcessContext:     process.NewContext(process.ContextData{}),
		SubStepExecuteMode: mode,
		SubTaskGenerator: func(sub oamv1alpha1.WorkflowStepBase, _ string) (types.TaskRunner, error) {
			return makeRunner(oamv1alpha1.WorkflowStep{WorkflowStepBase: sub}, nil), nil
		},
	})
	return loop
}

func makeRunner(step oamv1alpha1.WorkflowStep, subTaskRunners []types.TaskRunner) types.TaskRunner {
	var run func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error)
	switch step.Type {
	case "suspend":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			if step.Properties != nil {
				var v map[string]string
				b, _ := json.Marshal(step.Properties)
				_ = json.Unmarshal(b, &v)
				if v["duration"] != "" {
					d, _ := time.ParseDuration(v["duration"])
					ctx.SetMutableValue(time.Now().Add(d).Format(time.RFC3339), step.Name, "resumeTimeStamp")
				}
			}
			return v1alpha1.StepStatus{
					Name:   step.Name,
					Type:   "suspend",
					ID:     step.Name,
					Phase:  v1alpha1.WorkflowStepPhaseSuspending,
					Reason: types.StatusReasonSuspend,
				}, &types.Operation{
					Suspend: true,
				}, nil
		}
	case "terminate":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
					Name:   step.Name,
					Type:   "terminate",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTerminate,
				}, &types.Operation{
					Terminated: true,
				}, nil
		}
	case "counted":
		run = func(wfContext.Context, *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			countedRuns[step.Name]++
			return v1alpha1.StepStatus{Name: step.Name, Type: step.Type, Phase: v1alpha1.WorkflowStepPhaseSucceeded}, &types.Operation{}, nil
		}
	case "flaky":
		run = func(wfContext.Context, *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			if flakyFails {
				return v1alpha1.StepStatus{Name: step.Name, Type: step.Type, Phase: v1alpha1.WorkflowStepPhaseFailed, Reason: types.StatusReasonTerminate}, &types.Operation{Terminated: true}, nil
			}
			return v1alpha1.StepStatus{Name: step.Name, Type: step.Type, Phase: v1alpha1.WorkflowStepPhaseSucceeded}, &types.Operation{}, nil
		}
	case "success":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			v := cuecontext.New().CompileString(`"app"`)
			if err := ctx.SetVar(v, "test"); err != nil {
				return v1alpha1.StepStatus{}, nil, err
			}
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  "success",
				Phase: v1alpha1.WorkflowStepPhaseSucceeded,
			}, &types.Operation{}, nil
		}
	case "failed":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  "failed",
				Phase: v1alpha1.WorkflowStepPhaseFailed,
			}, &types.Operation{}, nil
		}
	case "failed-after-retries":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
					Name:   step.Name,
					Type:   "failed-after-retries",
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonFailedAfterRetries,
				}, &types.Operation{
					FailedAfterRetries: true,
				}, nil
		}
	case "error":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  "error",
				Phase: v1alpha1.WorkflowStepPhaseRunning,
			}, &types.Operation{}, errors.New("error for test")
		}
	case "wait-with-set-var":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			v := cuecontext.New().CompileString(`saved: true`)
			err := ctx.SetVar(v)
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  "wait-with-set-var",
				Phase: v1alpha1.WorkflowStepPhaseRunning,
			}, &types.Operation{}, err
		}
	case "step-group":
		group, _ := builtin.StepGroup(step, &types.TaskGeneratorOptions{SubTaskRunners: subTaskRunners, SubStepExecuteMode: step.Mode, ProcessContext: process.NewContext(process.ContextData{})})
		run = group.Run
	case "running":
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  "running",
				Phase: v1alpha1.WorkflowStepPhaseRunning,
			}, &types.Operation{}, nil
		}
	default:
		run = func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
			return v1alpha1.StepStatus{
				Name:  step.Name,
				Type:  step.Type,
				Phase: v1alpha1.WorkflowStepPhaseSucceeded,
			}, &types.Operation{}, nil
		}

	}
	return &testTaskRunner{
		step: step,
		run:  run,
		fillContext: func(ctx monitorContext.Context, processCtx process.Context) types.ContextDataResetter {
			metas := []process.StepMetaKV{process.WithName(step.Name), process.WithSessionID("id"), process.WithSpanID(ctx.GetID())}
			manager := process.NewStepRunTimeMeta()
			manager.Fill(processCtx, metas)
			return func(processCtx process.Context) {
				manager.Remove(processCtx, slices.Map(metas,
					func(t process.StepMetaKV) string {
						return t.Key
					}))
			}
		},
		checkPending: func(ctx monitorContext.Context, wfCtx wfContext.Context, stepStatus map[string]v1alpha1.StepStatus) (bool, v1alpha1.StepStatus) {
			if step.Type != "pending" {
				return false, v1alpha1.StepStatus{}
			}
			if pending == true {
				return true, v1alpha1.StepStatus{
					Phase: v1alpha1.WorkflowStepPhasePending,
					Name:  step.Name,
					Type:  step.Type,
				}
			}
			return false, v1alpha1.StepStatus{}
		},
	}
}

type testTaskRunner struct {
	step         oamv1alpha1.WorkflowStep
	run          func(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error)
	checkPending func(ctx monitorContext.Context, wfCtx wfContext.Context, stepStatus map[string]v1alpha1.StepStatus) (bool, v1alpha1.StepStatus)
	fillContext  func(ctx monitorContext.Context, processCtx process.Context) types.ContextDataResetter
}

// Name return step name.
func (tr *testTaskRunner) Name() string {
	return tr.step.Name
}

// Run execute task.
func (tr *testTaskRunner) Run(ctx wfContext.Context, options *types.TaskRunOptions) (v1alpha1.StepStatus, *types.Operation, error) {
	logCtx := monitorContext.NewTraceContext(context.Background(), "test-app")
	if options.PCtx == nil {
		options.PCtx = process.NewContext(process.ContextData{})
	}
	resetter := tr.fillContext(logCtx, options.PCtx)
	defer resetter(options.PCtx)

	basicVal, err := custom.MakeBasicValue(logCtx, providers.DefaultCompiler.Get(), nil, options.PCtx)
	if err != nil {
		return v1alpha1.StepStatus{}, nil, err
	}
	if tr.step.Type != "step-group" && options != nil {
		for _, hook := range options.PreCheckHooks {
			result, err := hook(tr.step, &types.PreCheckOptions{
				BasicValue: basicVal,
			})
			if err != nil {
				return v1alpha1.StepStatus{
					Name:    tr.step.Name,
					Type:    tr.step.Type,
					Phase:   v1alpha1.WorkflowStepPhaseSkipped,
					Reason:  types.StatusReasonSkip,
					Message: err.Error(),
				}, &types.Operation{Skip: true}, nil
			}
			if result.Skip {
				return v1alpha1.StepStatus{
					Name:   tr.step.Name,
					Type:   tr.step.Type,
					Phase:  v1alpha1.WorkflowStepPhaseSkipped,
					Reason: types.StatusReasonSkip,
				}, &types.Operation{Skip: true}, nil
			}
			if result.Timeout {
				return v1alpha1.StepStatus{
					Name:   tr.step.Name,
					Type:   tr.step.Type,
					Phase:  v1alpha1.WorkflowStepPhaseFailed,
					Reason: types.StatusReasonTimeout,
				}, &types.Operation{Terminated: true}, nil
			}
		}
	}
	return tr.run(ctx, options)
}

// Pending check task should be executed or not.
func (tr *testTaskRunner) Pending(ctx monitorContext.Context, wfCtx wfContext.Context, stepStatus map[string]v1alpha1.StepStatus) (bool, v1alpha1.StepStatus) {
	return tr.checkPending(ctx, wfCtx, stepStatus)
}

// FillRunTime fill runtime data to context.
func (tr *testTaskRunner) FillContextData(ctx monitorContext.Context, processCtx process.Context) types.ContextDataResetter {
	return tr.fillContext(ctx, processCtx)
}

// written is the dependencies a run's status records for written dependsOn, as
// step, dependsOn pairs.
func written(pairs ...string) []v1alpha1.StepDependency {
	var out []v1alpha1.StepDependency
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, v1alpha1.StepDependency{Step: pairs[i], DependsOn: pairs[i+1], Source: v1alpha1.StepDependencySourceDependsOn})
	}
	return out
}

func cleanStepTimeStamp(wfStatus *v1alpha1.WorkflowRunStatus) {
	wfStatus.StartTime = metav1.Time{}
	for index, step := range wfStatus.Steps {
		wfStatus.Steps[index].FirstExecuteTime = metav1.Time{}
		wfStatus.Steps[index].LastExecuteTime = metav1.Time{}
		if step.SubStepsStatus != nil {
			for indexSubStep := range step.SubStepsStatus {
				wfStatus.Steps[index].SubStepsStatus[indexSubStep].FirstExecuteTime = metav1.Time{}
				wfStatus.Steps[index].SubStepsStatus[indexSubStep].LastExecuteTime = metav1.Time{}
			}
		}
	}
}

const cmYaml = `apiVersion: v1
data:
  components: '{"server":"{\"Scopes\":null,\"StandardWorkload\":\"{\\\"apiVersion\\\":\\\"v1\\\",\\\"kind\\\":\\\"Pod\\\",\\\"metadata\\\":{\\\"labels\\\":{\\\"app\\\":\\\"nginx\\\"}},\\\"spec\\\":{\\\"containers\\\":[{\\\"env\\\":[{\\\"name\\\":\\\"APP\\\",\\\"value\\\":\\\"nginx\\\"}],\\\"image\\\":\\\"nginx:1.14.2\\\",\\\"imagePullPolicy\\\":\\\"IfNotPresent\\\",\\\"name\\\":\\\"main\\\",\\\"ports\\\":[{\\\"containerPort\\\":8080,\\\"protocol\\\":\\\"TCP\\\"}]}]}}\",\"Traits\":[\"{\\\"apiVersion\\\":\\\"v1\\\",\\\"kind\\\":\\\"Service\\\",\\\"metadata\\\":{\\\"name\\\":\\\"my-service\\\"},\\\"spec\\\":{\\\"ports\\\":[{\\\"port\\\":80,\\\"protocol\\\":\\\"TCP\\\",\\\"targetPort\\\":8080}],\\\"selector\\\":{\\\"app\\\":\\\"nginx\\\"}}}\"]}"}'
kind: ConfigMap
metadata:
  name: app-v1
  namespace: default
`
