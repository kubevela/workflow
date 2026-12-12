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
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The derived names must match kubevela's pkg/crate/naming byte for byte; these
// values were produced by it.
func TestCrateNamesMatchKubeVela(t *testing.T) {
	name := "notify-" + strings.Repeat("x", 250)
	assert.Equal(t, "kit-v1-notify-"+strings.Repeat("x", 230)+"-d903d363", crateDefinitionName("kit", "v1", name))
	assert.Equal(t, "notify-"+strings.Repeat("x", 47)+"-5fa2ebca", truncateWithHash(name, maxLabelValueLen))
	assert.Equal(t, "kit-v1-note", crateDefinitionName("kit", "v1", "note"))
}

func TestTruncateWithHash(t *testing.T) {
	assert.Equal(t, "bucket", truncateWithHash("bucket", 63))
	assert.Equal(t, "", truncateWithHash("bucket", 0))
	assert.Equal(t, "bucketbuc", truncateWithHash("bucketbucket", 9))
	dotted := truncateWithHash(strings.Repeat("a", 50)+strings.Repeat(".", 50), maxLabelValueLen)
	assert.NotContains(t, dotted, ".-", "trailing dots before the hash are trimmed")
}

func TestParseCrateReference(t *testing.T) {
	type ref struct{ crate, apiVersion, name string }
	for in, want := range map[string]ref{
		"s3/v1/bucket":        {"s3", "v1", "bucket"},
		"aws-s3/v2/my-bucket": {"aws-s3", "v2", "my-bucket"},
		"kit/v1alpha1/note":   {"kit", "v1alpha1", "note"},
	} {
		c, v, n, ok := parseCrateReference(in)
		require.True(t, ok, in)
		assert.Equal(t, want, ref{c, v, n}, in)
	}
	for _, in := range []string{"", "bucket", "my-component", "s3/bucket", "s3/v1-bucket", "a/b/c/d",
		"s3/v1.2/bucket", "s3/latest/bucket", "s3/V1/bucket", "v1/s3/bucket", "s3//bucket", "s3/v1alpha/bucket",
		"/v1/bucket", "s3/v1/", "/v1/"} {
		_, _, _, ok := parseCrateReference(in)
		assert.False(t, ok, in)
	}
}

func TestValidateTypeReference(t *testing.T) {
	for _, in := range []string{"", "bucket", "s3/v1/bucket"} {
		assert.NoError(t, validateTypeReference(in), in)
	}
	for in, want := range map[string]string{
		"s3/bucket":      `invalid type reference "s3/bucket": two-segment references are not supported`,
		"s3/v1-bucket":   "two-segment references are not supported",
		"a/b/c/d":        `invalid type reference "a/b/c/d": expected either 1 segment (name, Form 1) or 3 segments (crate/v<N>/name, Form 3)`,
		"s3/v1.2/bucket": `invalid type reference "s3/v1.2/bucket": "v1.2" is not a valid API version; expected v<N>, v<N>alpha<N>, or v<N>beta<N>`,
		"s3/latest/x":    "is not a valid API version",
		"/v1/note":       `invalid type reference "/v1/note": the crate and name segments must not be empty; expected crate/v<N>/name (Form 3)`,
		"kit/v1/":        "the crate and name segments must not be empty",
	} {
		err := validateTypeReference(in)
		require.Error(t, err, in)
		assert.Contains(t, err.Error(), want, in)
	}
}

// faultyReader counts the Gets and Lists it serves and can fail them.
type faultyReader struct {
	client.Client
	gets    int
	lists   int
	getErr  error
	listErr error
}

func (f *faultyReader) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	f.gets++
	if f.getErr != nil {
		return f.getErr
	}
	return f.Client.Get(ctx, key, obj, opts...)
}

func (f *faultyReader) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	f.lists++
	if f.listErr != nil {
		return f.listErr
	}
	return f.Client.List(ctx, list, opts...)
}

func TestGetStepDefinitionRefusesAnInvalidReferenceWithoutReading(t *testing.T) {
	cli := &faultyReader{Client: stepDefinitionClient()}
	_, err := getStepDefinition(context.Background(), cli, "kit/latest/note", "team-a", "vela-system")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `"latest" is not a valid API version`)
	assert.Zero(t, cli.gets)
}

func TestGetStepDefinitionKeepsABareNotFound(t *testing.T) {
	_, err := getStepDefinition(context.Background(), stepDefinitionClient(), "missing", "team-a", "vela-system")
	assert.True(t, apierrors.IsNotFound(err))
}

// A bare name that names no step but is the short name of crate-backed steps
// is refused with those steps as Form 3 references, as KubeVela refuses it.
func TestGetStepDefinitionSuggestsCrateStepsForABareName(t *testing.T) {
	long := "notify-" + strings.Repeat("x", 250)
	cli := stepDefinitionClient(
		crateStepDefinition("vela-system", "kit", "v2", "note", ""),
		crateStepDefinition("team-a", "kit", "v1", "note", ""),
		crateStepDefinition("vela-system", "kit", "v1", "note", ""),
		crateStepDefinition("team-a", "aws", "v1alpha1", "note", ""),
		crateStepDefinition("team-b", "gcs", "v1", "note", ""),
		crateStepDefinition("vela-system", "kit", "v1", long, ""),
	)
	_, err := getStepDefinition(context.Background(), cli, "note", "team-a", "vela-system")
	assert.EqualError(t, err,
		`no definition named "note"; crate-backed definitions of that name: aws/v1alpha1/note, kit/v1/note, kit/v2/note; use {crate}/{apiVersion}/{name} (Form 3)`,
		"only the namespaces searched are listed, each reference once")
	_, err = getStepDefinition(context.Background(), cli, long, "team-a", "vela-system")
	assert.EqualError(t, err,
		`no definition named "`+long+`"; crate-backed definitions of that name: kit/v1/`+long+`; use {crate}/{apiVersion}/{name} (Form 3)`,
		"a name longer than a label value is found by its truncated label")
}

// A crate-labelled step whose labels do not make a Form 3 reference is never
// suggested, since the reference could not be used.
func TestGetStepDefinitionSuggestsOnlyValidCrateReferences(t *testing.T) {
	noLine := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	noLine.SetName("kit-noline-note")
	labels := noLine.GetLabels()
	labels[labelAPIVersionKey] = ""
	noLine.SetLabels(labels)
	badLine := crateStepDefinition("vela-system", "kit", "latest", "note", "")
	noCrate := crateStepDefinition("team-a", "", "v1", "note", "")
	noCrate.SetName("nocrate-v1-note")

	_, err := getStepDefinition(context.Background(), stepDefinitionClient(noLine, badLine, noCrate), "note", "team-a", "vela-system")
	assert.True(t, apierrors.IsNotFound(err), "got %v", err)

	_, err = getStepDefinition(context.Background(),
		stepDefinitionClient(noLine, badLine, noCrate, crateStepDefinition("vela-system", "kit", "v2", "note", "")),
		"note", "team-a", "vela-system")
	assert.EqualError(t, err,
		`no definition named "note"; crate-backed definitions of that name: kit/v2/note; use {crate}/{apiVersion}/{name} (Form 3)`)
}

func TestGetStepDefinitionListsNothingForAFoundBareName(t *testing.T) {
	plain := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	plain.SetName("note")
	plain.SetLabels(nil)
	plain.SetAnnotations(nil)
	unstructured.RemoveNestedField(plain.Object, "spec", "crate")
	cli := &faultyReader{Client: stepDefinitionClient(plain, crateStepDefinition("team-a", "kit", "v1", "note", ""))}
	obj, err := getStepDefinition(context.Background(), cli, "note", "team-a", "vela-system")
	require.NoError(t, err)
	assert.Equal(t, "note", obj.GetName())
	assert.Zero(t, cli.lists)
}

func TestGetStepDefinitionKeepsTheBareNotFoundWhenStepsCannotBeListed(t *testing.T) {
	cli := &faultyReader{
		Client:  stepDefinitionClient(crateStepDefinition("vela-system", "kit", "v1", "note", "")),
		listErr: errors.New("apiserver unavailable"),
	}
	_, err := getStepDefinition(context.Background(), cli, "note", "team-a", "vela-system")
	assert.True(t, apierrors.IsNotFound(err))
}

func TestGetStepDefinitionKeepsTheNotFoundWhenTheCrateCannotBeListed(t *testing.T) {
	cli := &faultyReader{Client: stepDefinitionClient(), listErr: errors.New("apiserver unavailable")}
	_, err := getStepDefinition(context.Background(), cli, "kit/v1/note", "team-a", "vela-system")
	assert.True(t, apierrors.IsNotFound(err))
}

func TestGetStepDefinitionStopsOnAFailedRead(t *testing.T) {
	cli := &faultyReader{Client: stepDefinitionClient(), getErr: apierrors.NewServiceUnavailable("apiserver unavailable")}
	_, err := getStepDefinition(context.Background(), cli, "kit/v1/note", "team-a", "vela-system")
	assert.True(t, apierrors.IsServiceUnavailable(err))
	assert.Equal(t, 1, cli.gets)
}

func TestGetStepDefinitionReadsEachNamespaceOnce(t *testing.T) {
	cli := &faultyReader{Client: stepDefinitionClient()}
	_, err := getStepDefinition(context.Background(), cli, "missing", "vela-system", "vela-system")
	require.Error(t, err)
	assert.Equal(t, 1, cli.gets)
}

func TestGetStepDefinitionNamesTheMissingStepOfAnInstalledLine(t *testing.T) {
	cli := stepDefinitionClient(
		crateStepDefinition("team-a", "kit", "v3alpha1", "page", ""),
		crateStepDefinition("vela-system", "kit", "v2", "page", ""),
		crateStepDefinition("team-b", "kit", "v1", "note", ""),
	)
	_, err := getStepDefinition(context.Background(), cli, "kit/v1/note", "team-a", "vela-system")
	assert.EqualError(t, err, "no definition kit/v1/note: crate kit has no line v1 installed (installed: v2, v3alpha1)",
		"only the namespaces searched are listed")
	_, err = getStepDefinition(context.Background(), cli, "gcs/v1/note", "team-a", "vela-system")
	assert.EqualError(t, err, "no definition gcs/v1/note: crate gcs is not installed")
}

// The stored name alone cannot tell kit/v1/a-v1-b from kit-v1-a/v1/b, so a
// definition found under it must carry the identity the reference names.
func TestGetStepDefinitionRefusesADefinitionWithAnotherIdentity(t *testing.T) {
	plain := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	delete(plain.Object["spec"].(map[string]interface{}), "crate")
	other := crateStepDefinition("vela-system", "kit-v1-a", "v1", "b", "")
	broken := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	broken.SetLabels(map[string]string{labelCrateKey: "kit"})
	noAnnotation := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	noAnnotation.SetAnnotations(nil)
	renamed := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	renamed.SetAnnotations(map[string]string{annoFullNameKey: "gcs-v1-note"})
	bare := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	bare.SetAnnotations(map[string]string{annoFullNameKey: "kit-v1-"})
	misnamed := crateStepDefinition("vela-system", "kit", "v1", "other", "")
	misnamed.SetName("kit-v1-note")
	mislabelled := crateStepDefinition("vela-system", "kit", "v1", "note", "")
	mislabelled.SetLabels(map[string]string{labelCrateKey: "kit", labelAPIVersionKey: "v1", labelNameKey: "other"})
	cases := map[string]struct {
		installed client.Object
		ref       string
		want      string
	}{
		"a definition outside any crate": {
			installed: plain, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" is not in a crate (no spec.crate)`,
		},
		"a definition of another crate": {
			installed: other, ref: "kit/v1/a-v1-b",
			want: `type "kit/v1/a-v1-b" names definition "kit-v1-a-v1-b", which is kit-v1-a/v1/b`,
		},
		"a definition with a broken label": {
			installed: broken, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: label definition.oam.dev/crate-api-version is "", must be "v1"`,
		},
		"a definition without its full name": {
			installed: noAnnotation, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: annotation definition.oam.dev/crate-full-name is missing: a crate-backed definition must carry "kit-v1-<name>"`,
		},
		"a definition whose full name is of another crate": {
			installed: renamed, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: annotation definition.oam.dev/crate-full-name "gcs-v1-note" does not start with "kit-v1-", as spec.crate "kit" and spec.apiVersion "v1" require`,
		},
		"a definition whose full name is only the prefix": {
			installed: bare, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: annotation definition.oam.dev/crate-full-name "kit-v1-" has no name after "kit-v1-"`,
		},
		"a definition stored under another name": {
			installed: misnamed, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: metadata.name "kit-v1-note" must be "kit-v1-other", derived from spec.crate, spec.apiVersion and annotation definition.oam.dev/crate-full-name`,
		},
		"a definition with another name label": {
			installed: mislabelled, ref: "kit/v1/note",
			want: `type "kit/v1/note": definition "kit-v1-note" has an inconsistent crate identity: label definition.oam.dev/name is "other", must be "note"`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := getStepDefinition(context.Background(), stepDefinitionClient(tc.installed), tc.ref, "team-a", "vela-system")
			assert.EqualError(t, err, tc.want)
		})
	}
}
