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

package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	"github.com/crossplane/crossplane-runtime/v2/pkg/test"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/pkg/util/singleton"

	"github.com/kubevela/pkg/cue/cuex"
	cuexruntime "github.com/kubevela/pkg/cue/cuex/runtime"

	providertypes "github.com/kubevela/workflow/pkg/providers/types"
)

// The legacy helpers run through the compiler the same way a hand-written step
// definition does: the call's own response block is still incomplete when the
// provider runs, so it must not be part of the inputs.
func TestLegacyHTTPHelpersSendTheRequest(t *testing.T) {
	// the provider reads its runtime parameters off the context, which falls back to
	// the singleton client when the context carries none. Reading it first would run
	// its loader, so the test clears it afterwards instead of restoring a value.
	singleton.KubeClient.Set(&test.MockClient{})
	t.Cleanup(func() { singleton.KubeClient.Set(nil) })

	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&requests, 1)
		_, _ = w.Write([]byte("hello"))
	}))
	defer server.Close()

	internal, err := cuexruntime.NewInternalPackage("op", GetTemplate(), GetProviders())
	require.NoError(t, err)
	compiler := cuex.NewCompilerWithInternalPackages(internal)

	cases := map[string]string{
		"op.#HTTPDo":  `req: op.#HTTPDo & {method: "GET", url: "` + server.URL + `"}`,
		"op.#HTTPGet": `req: op.#HTTPGet & {url: "` + server.URL + `"}`,
	}
	for name, task := range cases {
		t.Run(name, func(t *testing.T) {
			r := require.New(t)
			before := atomic.LoadInt32(&requests)
			value, err := compiler.CompileString(context.Background(), "import \"vela/op\"\n"+task)
			r.NoError(err)
			r.Equal(before+1, atomic.LoadInt32(&requests), "the request must reach the server")

			body, err := value.LookupPath(cue.ParsePath("req.response.body")).String()
			r.NoError(err)
			r.Equal("hello", body)
			status, err := value.LookupPath(cue.ParsePath("req.response.statusCode")).Int64()
			r.NoError(err)
			r.Equal(int64(http.StatusOK), status)
		})
	}
}

// The error paths of the provider: an input field that cannot be read, and a
// request that never reaches a server. Codecov reported both as uncovered on #384.
func TestLegacyHTTPHelpersReportErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("an input field that is declared but not filled", func(t *testing.T) {
		r := require.New(t)
		// url is declared with no value, which is what the call's own response block
		// looked like before this change: marshalling it to JSON fails.
		value := cuecontext.New().CompileString(`url: string`)
		r.NoError(value.Err())

		_, err := doCall(ctx, &providertypes.LegacyParams[cue.Value]{Params: value})
		r.Error(err)
		r.Contains(err.Error(), "decode url")
	})

	t.Run("a request that cannot connect", func(t *testing.T) {
		r := require.New(t)
		singleton.KubeClient.Set(&test.MockClient{})
		t.Cleanup(func() { singleton.KubeClient.Set(nil) })

		internal, err := cuexruntime.NewInternalPackage("op", GetTemplate(), GetProviders())
		r.NoError(err)
		compiler := cuex.NewCompilerWithInternalPackages(internal)

		_, err = compiler.CompileString(ctx, `import "vela/op"
req: op.#HTTPDo & {method: "GET", url: "http://127.0.0.1:1/"}`)
		r.Error(err)
	})
}
