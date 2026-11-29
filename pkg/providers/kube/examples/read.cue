// Read a Secret from the cluster and use one of its keys, guarding for the case where it does not exist.
import "vela/kube"

read: kube.#Read & {
	$params: value: {
		apiVersion: "v1"
		kind:       "Secret"
		metadata: {name: "db-credentials", namespace: "default"}
	}
}

password: *"" | string
if read.$returns != _|_ if read.$returns.err == _|_ {
	password: read.$returns.value.data.password
}
