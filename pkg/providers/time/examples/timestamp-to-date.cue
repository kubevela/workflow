// Format a Unix timestamp as an RFC 3339 date in UTC, the layout used when none is given.
import "vela/time"

format: time.#TimestampToDate & {
	$params: timestamp: 1796115600
}

date: *"" | string
if format.$returns != _|_ {
	date: format.$returns.date
}
