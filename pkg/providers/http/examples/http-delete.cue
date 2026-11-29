// Delete a resource from an external API, rate limited so a retrying workflow does not hammer it.
import "vela/http"

del: http.#HTTPDelete & {
	$params: {
		url: "https://example.com/api/v1/previews/pr-42"
		request: ratelimiter: {
			limit:  1
			period: "1m"
		}
	}
}

deleted: *false | bool
if del.$returns != _|_ {
	deleted: del.$returns.statusCode == 204 || del.$returns.statusCode == 404
}
