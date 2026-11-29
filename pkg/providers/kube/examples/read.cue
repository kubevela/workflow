// Read a Secret from the cluster and use one of its keys, guarding for the Secret or the key not being there. Secret
// data is base64 encoded, so the value is decoded.
import (
	"encoding/base64"
	"vela/kube"
)

read: kube.#Read & {
	$params: value: {
		apiVersion: "v1"
		kind:       "Secret"
		metadata: {name: "db-credentials", namespace: context.namespace}
	}
}

password: *"" | string
if read.$returns != _|_ if read.$returns.err == _|_ if read.$returns.value.data.password != _|_ {
	password: "\(base64.Decode(null, read.$returns.value.data.password))"
}
