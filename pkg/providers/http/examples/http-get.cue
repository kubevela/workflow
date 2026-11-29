// Fetch a JSON document over HTTPS and decode the body for use in later fields.
import (
	"encoding/json"
	"vela/http"
)

get: http.#HTTPGet & {
	$params: url: "https://example.com/api/v1/releases/latest"
}

latest: *"" | string
// An error response may not be JSON, so only a 200 is decoded.
if get.$returns != _|_ if get.$returns.statusCode == 200 {
	latest: json.Unmarshal(get.$returns.body).version
}
