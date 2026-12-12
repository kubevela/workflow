/*
Copyright 2026 The KubeVela Authors.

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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The identity labels and annotation of a crate-backed definition; mirrors the keys in pkg/crate/naming in kubevela.
const (
	labelCrateKey      = "definition.oam.dev/crate"
	labelAPIVersionKey = "definition.oam.dev/crate-api-version"
	labelNameKey       = "definition.oam.dev/name"
	annoFullNameKey    = "definition.oam.dev/crate-full-name"

	maxObjectNameLen = 253
	maxLabelValueLen = 63
)

// stepDefinitionKind is the kind a custom step type names.
var stepDefinitionKind = schema.GroupVersionKind{Group: "core.oam.dev", Version: "v1beta1", Kind: "WorkflowStepDefinition"}

// apiVersionPattern mirrors pkg/crate/naming.apiVersionPattern in kubevela.
var apiVersionPattern = regexp.MustCompile(`^v\d+(alpha\d+|beta\d+)?$`)

// crateDefinitionName mirrors pkg/crate/naming.DefinitionName in kubevela.
func crateDefinitionName(crate, apiVersion, name string) string {
	return truncateWithHash(crateFullName(crate, apiVersion, name), maxObjectNameLen)
}

// crateFullName mirrors pkg/crate/naming.FullName in kubevela.
func crateFullName(crate, apiVersion, name string) string {
	return crate + "-" + apiVersion + "-" + name
}

// truncateWithHash mirrors pkg/crate/naming.TruncateWithHash in kubevela.
func truncateWithHash(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	if len(s) <= limit {
		return s
	}
	if limit <= 9 {
		return s[:limit]
	}
	sum := sha256.Sum256([]byte(s))
	suffix := "-" + hex.EncodeToString(sum[:])[:8]
	prefix := strings.TrimRight(s[:limit-len(suffix)], ".")
	if prefix == "" {
		return s[:limit]
	}
	return prefix + suffix
}

// parseCrateReference mirrors the Form 3 case of pkg/appfile.parseTypeRef in kubevela.
func parseCrateReference(s string) (crate, apiVersion, name string, ok bool) {
	parts := strings.Split(s, "/")
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" || !apiVersionPattern.MatchString(parts[1]) {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// validateTypeReference mirrors the refusals of pkg/appfile.parseTypeRef in kubevela.
func validateTypeReference(s string) error {
	parts := strings.Split(s, "/")
	switch len(parts) {
	case 1:
		return nil
	case 2:
		return fmt.Errorf(
			"invalid type reference %q: two-segment references are not supported; "+
				"expected either 1 segment (name, Form 1) or 3 segments (crate/v<N>/name, Form 3)", s)
	case 3:
		if !apiVersionPattern.MatchString(parts[1]) {
			return fmt.Errorf(
				"invalid type reference %q: %q is not a valid API version; "+
					"expected v<N>, v<N>alpha<N>, or v<N>beta<N> (e.g. v1, v1alpha1, v2beta2)", s, parts[1])
		}
		if parts[0] == "" || parts[2] == "" {
			return fmt.Errorf("invalid type reference %q: the crate and name segments must not be empty; "+
				"expected crate/v<N>/name (Form 3)", s)
		}
		return nil
	default:
		return fmt.Errorf(
			"invalid type reference %q: expected either 1 segment (name, Form 1) "+
				"or 3 segments (crate/v<N>/name, Form 3)", s)
	}
}

// getStepDefinition reads the WorkflowStepDefinition a step type names, a bare
// name or crate/apiVersion/name, from the first of namespaces that holds it.
func getStepDefinition(ctx context.Context, cli client.Reader, stepType string, namespaces ...string) (*unstructured.Unstructured, error) {
	if err := validateTypeReference(stepType); err != nil {
		return nil, err
	}
	stored := stepType
	if crate, apiVersion, name, ok := parseCrateReference(stepType); ok {
		stored = crateDefinitionName(crate, apiVersion, name)
	}
	var notFound error
	seen := map[string]bool{}
	var searched []string
	for _, ns := range namespaces {
		if seen[ns] {
			continue
		}
		seen[ns] = true
		searched = append(searched, ns)
		obj := &unstructured.Unstructured{}
		obj.SetGroupVersionKind(stepDefinitionKind)
		err := cli.Get(ctx, types.NamespacedName{Namespace: ns, Name: stored}, obj)
		if err == nil {
			if err := checkCrateIdentity(stepType, obj); err != nil {
				return nil, err
			}
			return obj, nil
		}
		if !apierrors.IsNotFound(err) {
			return nil, err
		}
		notFound = err
	}
	if missing := missingCrateStep(ctx, cli, stepType, searched); missing != nil {
		return nil, missing
	}
	if refs := crateReferencesNamed(ctx, cli, stepType, searched); len(refs) > 0 {
		return nil, crateNameRefusal(stepType, refs)
	}
	return nil, notFound
}

// checkCrateIdentity mirrors pkg/appfile.resolveForm3 and pkg/crate/naming.CheckStamp in kubevela:
// a definition found under a Form 3 reference's stored name must carry the identity it names.
func checkCrateIdentity(stepType string, obj *unstructured.Unstructured) error {
	crate, apiVersion, name, ok := parseCrateReference(stepType)
	if !ok {
		return nil
	}
	gotCrate, _, _ := unstructured.NestedString(obj.Object, "spec", "crate")
	gotAPIVersion, _, _ := unstructured.NestedString(obj.Object, "spec", "apiVersion")
	if gotCrate == "" {
		return fmt.Errorf("type %q: definition %q is not in a crate (no spec.crate)", stepType, obj.GetName())
	}
	inconsistent := func(format string, args ...any) error {
		return fmt.Errorf("type %q: definition %q has an inconsistent crate identity: %s",
			stepType, obj.GetName(), fmt.Sprintf(format, args...))
	}
	full := obj.GetAnnotations()[annoFullNameKey]
	if full == "" {
		return inconsistent("annotation %s is missing: a crate-backed definition must carry %q",
			annoFullNameKey, gotCrate+"-"+gotAPIVersion+"-<name>")
	}
	prefix := gotCrate + "-" + gotAPIVersion + "-"
	short := strings.TrimPrefix(full, prefix)
	if short == "" {
		return inconsistent("annotation %s %q has no name after %q", annoFullNameKey, full, prefix)
	}
	if short == full {
		return inconsistent("annotation %s %q does not start with %q, as spec.crate %q and spec.apiVersion %q require",
			annoFullNameKey, full, prefix, gotCrate, gotAPIVersion)
	}
	if want := crateDefinitionName(gotCrate, gotAPIVersion, short); obj.GetName() != want {
		return inconsistent("metadata.name %q must be %q, derived from spec.crate, spec.apiVersion and annotation %s",
			obj.GetName(), want, annoFullNameKey)
	}
	labels := obj.GetLabels()
	for _, l := range []struct{ key, want string }{
		{labelCrateKey, gotCrate},
		{labelAPIVersionKey, gotAPIVersion},
		{labelNameKey, truncateWithHash(short, maxLabelValueLen)},
	} {
		if labels[l.key] != l.want {
			return inconsistent("label %s is %q, must be %q", l.key, labels[l.key], l.want)
		}
	}
	if gotCrate != crate || gotAPIVersion != apiVersion || short != name {
		return fmt.Errorf("type %q names definition %q, which is %s/%s/%s", stepType, obj.GetName(), gotCrate, gotAPIVersion, short)
	}
	return nil
}

// missingCrateStep mirrors pkg/appfile.missingCrateDefinition in kubevela for
// workflow steps: it says whether the crate, the line or the step is missing,
// and is nil for a bare name or when the crate's steps cannot be listed.
func missingCrateStep(ctx context.Context, cli client.Reader, stepType string, namespaces []string) error {
	crate, apiVersion, name, ok := parseCrateReference(stepType)
	if !ok {
		return nil
	}
	lines := map[string]bool{}
	for _, ns := range namespaces {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(stepDefinitionKind.GroupVersion().WithKind(stepDefinitionKind.Kind + "List"))
		if err := cli.List(ctx, list, client.InNamespace(ns), client.MatchingLabels{labelCrateKey: crate}); err != nil {
			return nil
		}
		for _, o := range list.Items {
			line := o.GetLabels()[labelAPIVersionKey]
			lines[line] = true
			if line == apiVersion && o.GetAnnotations()[annoFullNameKey] == crateFullName(crate, apiVersion, name) {
				return nil
			}
		}
	}
	switch {
	case len(lines) == 0:
		return fmt.Errorf("no definition %s: crate %s is not installed", stepType, crate)
	case !lines[apiVersion]:
		installed := make([]string, 0, len(lines))
		for l := range lines {
			installed = append(installed, l)
		}
		sort.Strings(installed)
		return fmt.Errorf("no definition %s: crate %s has no line %s installed (installed: %s)",
			stepType, crate, apiVersion, strings.Join(installed, ", "))
	default:
		return fmt.Errorf("no definition %s: line %s of crate %s has no workflow step %s",
			stepType, apiVersion, crate, name)
	}
}

// crateNameRefusal mirrors pkg/appfile.CrateNameRefusal in kubevela: the
// refusal of a bare name that names no definition but is the short name of
// the crate-backed definitions refs lists, as Form 3 references.
func crateNameRefusal(name string, refs []string) error {
	return fmt.Errorf(
		"no definition named %q; crate-backed definitions of that name: %s; use {crate}/{apiVersion}/{name} (Form 3)",
		name, strings.Join(refs, ", "))
}

// crateReferencesNamed mirrors pkg/appfile.crateReferencesNamed in kubevela
// for workflow steps: the crate-backed steps in namespaces whose short name is
// the bare name stepType, as sorted Form 3 references, leaving out any whose
// labels do not make one. It is nil for a crate reference or when the steps
// cannot be listed.
func crateReferencesNamed(ctx context.Context, cli client.Reader, stepType string, namespaces []string) []string {
	if stepType == "" || strings.Contains(stepType, "/") {
		return nil
	}
	seen := map[string]bool{}
	var refs []string
	for _, ns := range namespaces {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(stepDefinitionKind.GroupVersion().WithKind(stepDefinitionKind.Kind + "List"))
		if err := cli.List(ctx, list, client.InNamespace(ns),
			client.MatchingLabels{labelNameKey: truncateWithHash(stepType, maxLabelValueLen)},
			client.HasLabels{labelCrateKey}); err != nil {
			return nil
		}
		for _, o := range list.Items {
			l := o.GetLabels()
			ref := l[labelCrateKey] + "/" + l[labelAPIVersionKey] + "/" + stepType
			if _, _, _, ok := parseCrateReference(ref); !ok {
				continue
			}
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	sort.Strings(refs)
	return refs
}
