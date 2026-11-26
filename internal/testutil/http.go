package testutil

import (
	"net/http"
	"net/http/httptest"
)

type RoundTripper struct{ Handler http.Handler }

func (r RoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.RequestURI = request.URL.RequestURI()
	response := httptest.NewRecorder()
	r.Handler.ServeHTTP(response, request)
	return response.Result(), nil
}
func HTTPClient(h http.Handler) *http.Client {
	return &http.Client{Transport: RoundTripper{Handler: h}}
}
