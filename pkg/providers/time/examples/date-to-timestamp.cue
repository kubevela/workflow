// Turn a date in a custom layout into a Unix timestamp, so it can be compared with other times.
import "vela/time"

parse: time.#DateToTimestamp & {
	$params: {
		date:   "2026-12-01 09:00:00"
		layout: "2006-01-02 15:04:05"
	}
}

timestamp: *0 | int
if parse.$returns != _|_ {
	timestamp: parse.$returns.timestamp
}
