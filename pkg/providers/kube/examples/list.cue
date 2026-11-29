// List the Pods with a given label in one namespace and collect their names.
import "vela/kube"

pods: kube.#List & {
	$params: {
		resource: {
			apiVersion: "v1"
			kind:       "Pod"
		}
		filter: {
			namespace: "default"
			matchingLabels: app: "web"
		}
	}
}

names: [...string]
if pods.$returns != _|_ if pods.$returns.values != _|_ {
	names: [for p in pods.$returns.values.items {p.metadata.name}]
}
