// Pause the workflow for ten minutes before moving on, for a soak period between rollout stages.
import "vela/builtin"

soak: builtin.#Suspend & {
	$params: {
		duration: "10m"
		message:  "Soaking the canary for ten minutes"
	}
}
