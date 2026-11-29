// Read a Deployment and hold the step until all its replicas are ready, with a status message while it waits.
import (
	"vela/builtin"
	"vela/kube"
)

deployment: kube.#Read & {
	$params: value: {
		apiVersion: "apps/v1"
		kind:       "Deployment"
		metadata: {name: "web", namespace: "default"}
	}
}

ready: *false | bool
if deployment.$returns != _|_ if deployment.$returns.value.status != _|_ if deployment.$returns.value.status.readyReplicas != _|_ {
	ready: deployment.$returns.value.status.readyReplicas == deployment.$returns.value.spec.replicas
}

wait: builtin.#ConditionalWait & {
	$params: {
		continue: ready
		message:  "Waiting for deployment web to become ready"
	}
}
