// Group related actions under one field. Actions run as their inputs allow, not in the order they're written, so the
// ConfigMap takes its namespace from the applied Namespace and is applied after it.
import (
	"vela/builtin"
	"vela/kube"
)

setup: builtin.#Steps & {
	namespace: kube.#Apply & {
		$params: value: {
			apiVersion: "v1"
			kind:       "Namespace"
			metadata: name: "demo"
		}
	}
	if namespace.$returns.value != _|_ {
		config: kube.#Apply & {
			$params: value: {
				apiVersion: "v1"
				kind:       "ConfigMap"
				metadata: {name: "settings", namespace: namespace.$returns.value.metadata.name}
				data: logLevel: "info"
			}
		}
	}
}
