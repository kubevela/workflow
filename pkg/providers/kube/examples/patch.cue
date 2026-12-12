// Patch a Deployment already in the cluster to change its replica count, leaving the rest of it as it is.
import "vela/kube"

scale: kube.#Patch & {
	$params: {
		value: {
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: {name: "web", namespace: "default"}
		}
		patch: spec: replicas: 3
	}
}

replicas: *0 | int
if scale.$returns.result != _|_ {
	replicas: scale.$returns.result.spec.replicas
}
