// End the workflow early and mark it succeeded when there is nothing left to do.
import "vela/builtin"

parameter: skipNotify: *false | bool

if parameter.skipNotify {
	stop: builtin.#Break & {
		$params: message: "Notification skipped by request"
	}
}
