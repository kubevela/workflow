// Hold a rollout until the error rate from Prometheus stays low for five minutes, and fail it if it stays high for two.
import (
	"vela/builtin"
	"vela/metrics"
)

check: metrics.#PromCheck & {
	$params: {
		// With no traffic in the window the ratio has no value, so it counts as 0 rather than failing the check.
		query:          "(sum(rate(http_requests_total{app=\"web\",code=~\"5..\"}[1m])) or vector(0)) / (sum(rate(http_requests_total{app=\"web\"}[1m])) > 0) or vector(0)"
		metricEndpoint: "http://prometheus-server.o11y-system.svc:9090"
		condition:      "< 0.01"
		duration:       "5m"
		failDuration:   "2m"
	}
}

if check.$returns != _|_ {
	if check.$returns.failed {
		fail: builtin.#Fail & {
			$params: message: check.$returns.message
		}
	}
	wait: builtin.#ConditionalWait & {
		$params: continue: check.$returns.result
	}
}
