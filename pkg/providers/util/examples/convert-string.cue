// Convert bytes to a string, for example a value decoded from base64.
import (
	"encoding/base64"
	"vela/util"
)

convert: util.#ConvertString & {
	$params: bt: base64.Decode(null, "aGVsbG8=")
}

text: *"" | string
if convert.$returns != _|_ {
	text: convert.$returns.str
}
