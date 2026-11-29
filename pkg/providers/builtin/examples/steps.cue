// Group actions under one field so they run in order: here a namespace is applied before the ConfigMap that lives in it.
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
	config: kube.#Apply & {
		$params: value: {
			apiVersion: "v1"
			kind:       "ConfigMap"
			metadata: {name: "settings", namespace: "demo"}
			data: logLevel: "info"
		}
	}
}
