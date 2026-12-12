// Send a plain email through an SMTP server, for example to tell the team a release has gone out. The SMTP password is
// read from a Kubernetes Secret in the step's namespace rather than written in the step, and the step fails if it
// can't be read.
import (
	"encoding/base64"
	"vela/builtin"
	"vela/email"
	"vela/kube"
)

smtp: kube.#Read & {
	$params: value: {
		apiVersion: "v1"
		kind:       "Secret"
		metadata: {name: "smtp-credentials", namespace: context.namespace}
	}
}

if smtp.$returns.err != _|_ {
	noSecret: builtin.#Fail & {
		$params: message: "reading the SMTP Secret: \(smtp.$returns.err)"
	}
}

if smtp.$returns.err == _|_ if smtp.$returns.value != _|_ if smtp.$returns.value.data.password == _|_ {
	noPassword: builtin.#Fail & {
		$params: message: "the SMTP Secret has no password key"
	}
}

if smtp.$returns.value.data.password != _|_ {
	notify: email.#SendEmail & {
		$params: {
			from: {
				address:  "releases@example.com"
				alias:    "Release Bot"
				password: "\(base64.Decode(null, smtp.$returns.value.data.password))"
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
}
