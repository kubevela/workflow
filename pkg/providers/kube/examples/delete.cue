// Delete every ConfigMap with a given label in a namespace, for example to clean up after a preview environment.
import "vela/kube"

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
