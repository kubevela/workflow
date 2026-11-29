// Send a plain email through an SMTP server, for example to tell the team a release has gone out.
import "vela/email"

notify: email.#SendEmail & {
	$params: {
		from: {
			address:  "releases@example.com"
			alias:    "Release Bot"
			password: "app-password"
			host:     "smtp.example.com"
			port:     587
		}
		to: ["team@example.com"]
		content: {
			subject: "web v1.4.2 deployed"
			body:    "web v1.4.2 is now running in production."
		}
	}
}
