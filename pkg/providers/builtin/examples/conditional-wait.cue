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

// readyReplicas is left out while none are ready, and a Deployment scaled to zero never sets it.
ready: *false | bool
if deployment.$returns != _|_ if deployment.$returns.value.status != _|_ {
	let status = deployment.$returns.value.status
	ready: [if status.readyReplicas != _|_ {status.readyReplicas}, 0][0] == deployment.$returns.value.spec.replicas
}

wait: builtin.#ConditionalWait & {
	$params: {
		continue: ready
		message:  "Waiting for deployment web to become ready"
	}
}
