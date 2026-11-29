// Show a message in the step's status without changing whether it succeeds.
import "vela/builtin"

note: builtin.#Message & {
	$params: message: "Migration started; this can take a few minutes"
}
