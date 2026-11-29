// Write data to the controller log for this step, and point `vela workflow logs` at the Pods to show for it.
import "vela/util"

log: util.#Log & {
	$params: {
		data: {
			release: "v1.4.2"
			stage:   "canary"
		}
		source: resources: [{
			namespace: "default"
			labelSelector: app: "web"
		}]
	}
}
