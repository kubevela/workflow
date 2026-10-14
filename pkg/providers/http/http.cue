// http.cue

#HTTPDo: {
	#do:       "do"
	#provider: "http"

	$params: {
		// +usage=The method of HTTP request
		method: *"GET" | "POST" | "PUT" | "DELETE"
		// +usage=The url to request
		url: string
		// +usage=The request config
		request?: {
			// +usage=The timeout of this request, greater than 0 and at most the controller's maximum (60s by default); 3s when unset, or the maximum when that is lower
			timeout?: string
			// +usage=The request body
			body?: string
			// +usage=The header of the request
			header?: [string]: string
			// +usage=The trailer of the request
			trailer?: [string]: string
			// +usage=The rate limiter of the request
			ratelimiter?: {
				limit:  int
				period: string
			}
			...
		}
		// +usgae=The tls config of the request
		tls_config?: {
			secret:    string
			namespace?: string
		}
	}

	$returns?: {
		// +usage=The body of the response
		body: string
		// +usage=The header of the response
		header?: [string]: [...string]
		// +usage=The trailer of the response
		trailer?: [string]: [...string]
		// +usage=The status code of the response
		statusCode: int
		...
	}
	...
}

#HTTPGet: #HTTPDo & {$params: method: "GET"}

#HTTPPost: #HTTPDo & {$params: method: "POST"}

#HTTPPut: #HTTPDo & {$params: method: "PUT"}

#HTTPDelete: #HTTPDo & {$params: method: "DELETE"}
