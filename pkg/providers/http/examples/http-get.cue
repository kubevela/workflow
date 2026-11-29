// Fetch a JSON document over HTTPS and decode the body for use in later fields.
import (
	"encoding/json"
	"vela/http"
)

get: http.#HTTPGet & {
	$params: url: "https://example.com/api/v1/releases/latest"
}

latest: *"" | string
if get.$returns != _|_ {
	latest: json.Unmarshal(get.$returns.body).version
}
