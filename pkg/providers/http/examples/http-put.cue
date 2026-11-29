// Replace a resource with PUT, presenting a client certificate from a TLS Secret.
import "vela/http"

put: http.#HTTPPut & {
	$params: {
		url: "https://example.com/api/v1/flags/new-checkout"
		request: {
			body: "{\"enabled\": true}"
			header: "Content-Type": "application/json"
		}
		tls_config: {
			secret:    "api-client-tls"
			namespace: "default"
		}
	}
}
