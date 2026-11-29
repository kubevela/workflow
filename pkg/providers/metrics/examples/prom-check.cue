// Hold a rollout until the error rate from Prometheus stays low for five minutes, and fail it if it stays high for two.
import (
	"vela/builtin"
	"vela/metrics"
)

check: metrics.#PromCheck & {
	$params: {
		query:          "sum(rate(http_requests_total{app=\"web\",code=~\"5..\"}[1m])) / sum(rate(http_requests_total{app=\"web\"}[1m]))"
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
