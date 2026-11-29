// Save a value in the workflow context so a later step can read it back by the same path.
import "vela/builtin"

save: builtin.#DoVar & {
	$params: {
		method: "Put"
		path:   "release.version"
		value:  "v1.4.2"
	}
}

load: builtin.#DoVar & {
	$params: {
		method: "Get"
		path:   "release.version"
	}
}

version: *"" | string
if load.$returns != _|_ {
	version: load.$returns.value
}
