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
	"embed"
	"fmt"

	"github.com/kubevela/pkg/util/singleton"
	"github.com/pkg/errors"
	"k8s.io/apimachinery/pkg/runtime"

	wfupgrade "github.com/kubevela/workflow/pkg/cue/upgrade"
)

var (
	//go:embed static
	templateFS embed.FS
)

const (
	templateDir = "static"
)

type namespaceContextKey int

const (
	// DefinitionNamespace is context key to define workflow run namespace
	DefinitionNamespace namespaceContextKey = iota
	// SystemDefinitionNamespace is the system definition namespace
	systemDefinitionNamespace string = "vela-system"
)

// Loader load task definition template.
type Loader interface {
	LoadTemplate(ctx context.Context, name string) (string, error)
}

// WorkflowStepLoader load workflowStep task definition template.
type WorkflowStepLoader struct {
	loadDefinition func(ctx context.Context, capName string) (string, error)
}

// LoadTemplate gets the workflow step definition.
func (loader *WorkflowStepLoader) LoadTemplate(ctx context.Context, name string) (string, error) {
	files, err := templateFS.ReadDir(templateDir)
	if err != nil {
		return "", err
	}

	staticFilename := name + ".cue"
	for _, file := range files {
		if staticFilename == file.Name() {
			fileName := fmt.Sprintf("%s/%s", templateDir, file.Name())
			content, err := templateFS.ReadFile(fileName)
			return string(content), err
		}
	}

	tmpl, err := loader.loadDefinition(ctx, name)
	if err != nil {
		return "", err
	}
	upgraded, _ := wfupgrade.EnsureCueVersionCompatibility(tmpl, name, wfupgrade.WorkflowStepKind, wfupgrade.TemplateAreaMain)
	return upgraded, nil
}

// NewWorkflowStepTemplateLoader create a task template loader.
func NewWorkflowStepTemplateLoader() Loader {
	return &WorkflowStepLoader{
		loadDefinition: getDefinitionTemplate,
	}
}

type def struct {
	Spec struct {
		Schematic struct {
			CUE struct {
				Template string `json:"template"`
			} `json:"cue"`
		} `json:"schematic"`
	} `json:"spec,omitempty"`
}

// getDefinitionTemplate reads the template of the step definition a step type
// names, as a bare name or a crate reference, from the run's definition
// namespace and then vela-system.
func getDefinitionTemplate(ctx context.Context, stepType string) (string, error) {
	definition, err := getStepDefinition(ctx, singleton.KubeClient.Get(), stepType, getDefinitionNamespaceWithCtx(ctx), systemDefinitionNamespace)
	if err != nil {
		return "", err
	}
	d := new(def)
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(definition.Object, d); err != nil {
		return "", errors.Wrap(err, "invalid workflow step definition")
	}
	return d.Spec.Schematic.CUE.Template, nil
}

func getDefinitionNamespaceWithCtx(ctx context.Context) string {
	var ns string
	if run := ctx.Value(DefinitionNamespace); run == nil {
		ns = systemDefinitionNamespace
	} else {
		ns = run.(string)
	}
	return ns
}
