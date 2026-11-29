// Apply a ConfigMap to the cluster the Application runs on, then read back the UID the API server gave it.
import "vela/kube"

apply: kube.#Apply & {
	$params: value: {
		apiVersion: "v1"
		kind:       "ConfigMap"
		metadata: {name: "demo", namespace: "default"}
		data: greeting: "hello"
	}
}

uid: *"" | string
if apply.$returns != _|_ if apply.$returns.value != _|_ {
	uid: apply.$returns.value.metadata.uid
}
