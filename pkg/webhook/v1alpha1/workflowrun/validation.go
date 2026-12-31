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

package workflowrun

import (
	"context"
	"fmt"
	"time"

	"k8s.io/apimachinery/pkg/util/validation/field"
	feature "k8s.io/apiserver/pkg/util/feature"

	oamv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"

	"github.com/kubevela/workflow/api/v1alpha1"
	"github.com/kubevela/workflow/pkg/expressions"
	"github.com/kubevela/workflow/pkg/features"
	"github.com/kubevela/workflow/pkg/tasks/builtin"
	"github.com/kubevela/workflow/pkg/types"
	"github.com/kubevela/workflow/pkg/utils"
)

// ValidateWorkflow validates the Application workflow
func (h *ValidatingHandler) ValidateWorkflow(ctx context.Context, wr *v1alpha1.WorkflowRun) field.ErrorList {
	var errs field.ErrorList
	var steps []oamv1alpha1.WorkflowStep
	mode := wr.Spec.Mode
	if wr.Spec.WorkflowSpec != nil {
		steps = wr.Spec.WorkflowSpec.Steps
	} else {
		w, err := utils.GetWorkflow(ctx, h.Reader, wr.Namespace, wr.Spec.WorkflowRef)
		if err != nil {
			errs = append(errs, field.Invalid(field.NewPath("spec", "workflowRef"), wr.Spec.WorkflowRef, fmt.Sprintf("failed to get workflow ref: %v", err)))
			return errs
		}
		steps = w.Steps
		if mode == nil {
			mode = w.Mode
		}
	}
	stepName := make(map[string]interface{})
	for _, step := range steps {
		if step.Name == "" {
			errs = append(errs, field.Invalid(field.NewPath("spec", "workflowSpec", "steps", "name"), step.Name, "empty step name"))
		}
		if _, ok := stepName[step.Name]; ok {
			errs = append(errs, field.Invalid(field.NewPath("spec", "workflowSpec", "steps"), step.Name, "duplicated step name"))
		}
		stepName[step.Name] = nil
		if step.Timeout != "" {
			errs = append(errs, h.ValidateTimeout(field.NewPath("spec", "workflowSpec", "steps").Child("timeout"), step.Name, step.Timeout)...)
		}
		for _, sub := range step.SubSteps {
			if sub.Name == "" {
				errs = append(errs, field.Invalid(field.NewPath("spec", "workflowSpec", "steps", "subSteps", "name"), sub.Name, "empty step name"))
			}
			if _, ok := stepName[sub.Name]; ok {
				errs = append(errs, field.Invalid(field.NewPath("spec", "workflowSpec", "steps", "subSteps"), sub.Name, "duplicated step name"))
			}
			stepName[sub.Name] = nil
			if sub.Timeout != "" {
				errs = append(errs, h.ValidateTimeout(field.NewPath("spec", "workflowSpec", "steps").Child("subSteps", "timeout"), sub.Name, sub.Timeout)...)
			}
		}
	}
	// Name the steps where the user wrote them: inline, or in the referenced Workflow.
	stepsPath := field.NewPath("spec", "workflowSpec", "steps")
	if wr.Spec.WorkflowSpec == nil {
		stepsPath = field.NewPath("spec", "workflowRef").Key(wr.Spec.WorkflowRef).Child("steps")
	}
	enabled := expressions.EnabledFor(wr.Annotations)
	errs = append(errs, builtin.ValidateForEachSteps(stepsPath, steps, enabled)...)
	errs = append(errs, expressions.MisplacedConditions(stepsPath, steps)...)
	if enabled {
		// No host roots: a WorkflowRun is resolved by the workflow alone, so a root
		// only a host answers, such as KubeVela's source, is undeclared here. KubeVela
		// admits its own Applications in its own webhook.
		errs = append(errs, expressions.Validate(stepsPath, steps, mode)...)
	} else {
		errs = append(errs, expressions.ConditionsWithoutExpressions(stepsPath, steps, conditionsDisabledMessage())...)
	}
	return errs
}

// conditionsDisabledMessage says which of the two switches is off.
func conditionsDisabledMessage() string {
	if !feature.DefaultMutableFeatureGate.Enabled(features.EnableCelExpressions) {
		return "a $( ) condition needs expressions, which are not enabled on this cluster; " +
			"an operator enables them with the EnableCelExpressions feature gate"
	}
	return fmt.Sprintf("a $( ) condition needs expressions, and this WorkflowRun has not opted in to them; "+
		"set the %s annotation to \"true\"", types.AnnotationCelExpressions)
}

// ValidateTimeout validates the timeout of the step or sub-step called name, whose field is at path
func (h *ValidatingHandler) ValidateTimeout(path *field.Path, name, timeout string) field.ErrorList {
	var errs field.ErrorList
	_, err := time.ParseDuration(timeout)
	if err != nil {
		errs = append(errs, field.Invalid(path, name, "invalid timeout, please use the format of timeout like 1s, 1m or 1h"))
	}
	return errs
}
