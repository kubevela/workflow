// Replace a resource with PUT, presenting a client certificate from a TLS Secret.
import "vela/http"

put: http.#HTTPPut & {
	$params: {
		url: "https://example.com/api/v1/flags/new-checkout"
		request: {
			body: "{\"enabled\": true}"
			header: "Content-Type": "application/json"
		}
		// Read from the step's own namespace.
		tls_config: secret: "api-client-tls"
	}
}

replaced: *false | bool
if put.$returns != _|_ {
	replaced: put.$returns.statusCode == 200 || put.$returns.statusCode == 204
}
