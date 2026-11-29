// Send a request with the method chosen at runtime, a timeout and a header, then read the status code.
import "vela/http"

call: http.#HTTPDo & {
	$params: {
		method: "POST"
		url:    "https://example.com/api/v1/deployments"
		request: {
			timeout: "10s"
			body:    "{\"service\": \"web\", \"version\": \"v1.4.2\"}"
			header: "Content-Type": "application/json"
		}
	}
}

ok: *false | bool
if call.$returns != _|_ {
	ok: call.$returns.statusCode == 201
}
