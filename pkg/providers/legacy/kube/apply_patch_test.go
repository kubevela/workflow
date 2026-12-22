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

package kube

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
)

// #Apply used to advertise a patch and drop it when the parameters were
// decoded, so a template that set one was applied without it and no error was
// reported. It is refused now, in the provider and, where the template is
// closed, in the template itself.

func TestApplyTemplateRefusesAPatch(t *testing.T) {
	ctx := cuecontext.New()
	tmpl := ctx.CompileString(template)
	if err := tmpl.Err(); err != nil {
		t.Fatalf("compiling the template: %v", err)
	}
	apply := tmpl.LookupPath(cue.ParsePath("#Apply"))

	// The legacy template is an open struct, so a patch is accepted here and
	// has to be refused by the provider instead.
	patched := ctx.CompileString(`
value: {
	apiVersion: "v1"
	kind:       "ConfigMap"
}
patch: metadata: name: "patched"
`)
	if err := apply.Unify(patched).Err(); err != nil {
		t.Fatalf("the legacy template refused the patch itself, so the provider check is not what catches it: %v", err)
	}
}

func TestApplyRefusesAPatch(t *testing.T) {
	_, err := Apply(context.Background(), &ResourceParams{
		Params: ResourceVars{Patch: json.RawMessage(`{"metadata":{"name":"patched"}}`)},
	})
	if err == nil {
		t.Fatal("Apply accepted a patch")
	}
	if !strings.Contains(err.Error(), "use #Patch instead") {
		t.Fatalf("unexpected error: %v", err)
	}
}
