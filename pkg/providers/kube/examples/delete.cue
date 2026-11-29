// Delete every ConfigMap with a given label in a namespace, for example to clean up after a preview environment.
import (
	"vela/builtin"
	"vela/kube"
)

cleanup: kube.#Delete & {
	$params: {
		value: {
			apiVersion: "v1"
			kind:       "ConfigMap"
			metadata: namespace: "preview"
		}
		filter: {
			namespace: "preview"
			matchingLabels: "preview.example.com/pr": "42"
		}
	}
}

// A failed delete is reported in $returns.err rather than failing the step.
if cleanup.$returns.err != _|_ {
	failed: builtin.#Fail & {
		$params: message: cleanup.$returns.err
	}
}
