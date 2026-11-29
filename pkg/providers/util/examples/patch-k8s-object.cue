// Patch an object in memory, without touching the cluster, using the same strategies as a trait patch; here a sidecar is added to a Deployment's containers.
import "vela/util"

patched: util.#PatchK8sObject & {
	$params: {
		value: {
			apiVersion: "apps/v1"
			kind:       "Deployment"
			metadata: name: "web"
			spec: template: spec: containers: [{
				name:  "web"
				image: "nginx:1.27"
			}]
		}
		patch: spec: template: spec: {
			// +patchKey=name
			containers: [{
				name:  "log-agent"
				image: "fluent/fluent-bit:3.1"
			}]
		}
	}
}
