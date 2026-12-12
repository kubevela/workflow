// Apply several independent objects at once, here a ConfigMap and a Secret on a member cluster.
import "vela/kube"

applyAll: kube.#ApplyInParallel & {
	$params: {
		cluster: "cluster-a"
		value: [{
			apiVersion: "v1"
			kind:       "ConfigMap"
			metadata: {name: "web-config", namespace: "default"}
			data: logLevel: "info"
		}, {
			apiVersion: "v1"
			kind:       "Secret"
			metadata: {name: "web-secret", namespace: "default"}
			stringData: apiKey: "changeme"
		}]
	}
}

applied: [...string]
if applyAll.$returns.value != _|_ {
	applied: [for o in applyAll.$returns.value {o.metadata.name}]
}
