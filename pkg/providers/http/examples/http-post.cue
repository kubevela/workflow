// Post a JSON payload to a webhook, taking the bearer token from a Kubernetes Secret rather than writing it in the step.
import "vela/http"

post: http.#HTTPPost & {
	$params: {
		url: "https://example.com/hooks/deploy"
		request: {
			body: "{\"text\": \"web v1.4.2 deployed\"}"
			header: "Content-Type": "application/json"
			headersFromSecret: [{
				header: "Authorization"
				secret: "webhook-token"
				key:    "token"
			}]
		}
	}
}
