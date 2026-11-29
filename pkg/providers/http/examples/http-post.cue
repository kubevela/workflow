// Post a JSON payload to a webhook, taking the Authorization header from a Kubernetes Secret rather than writing it in
// the step. The Secret's key holds the header's whole value, "Bearer <token>".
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
				key:    "authorization"
			}]
		}
	}
}

delivered: *false | bool
if post.$returns != _|_ {
	delivered: post.$returns.statusCode >= 200 && post.$returns.statusCode < 300
}
