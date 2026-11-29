// Fail the step with a clear message when a required input is missing, rather than carrying on with a bad value.
import "vela/builtin"

parameter: image: *"" | string

if parameter.image == "" {
	fail: builtin.#Fail & {
		$params: message: "parameter.image must be set"
	}
}
