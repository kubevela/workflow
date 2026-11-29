// Save a value in the workflow context in one step, and read it back by the same path in a later one. The two calls
// are shown together here; within one step, actions run as their inputs allow, so put each in its own step.
import "vela/builtin"

// In the first step:
save: builtin.#DoVar & {
	$params: {
		method: "Put"
		path:   "release.version"
		value:  "v1.4.2"
	}
}

// In a later step:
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
