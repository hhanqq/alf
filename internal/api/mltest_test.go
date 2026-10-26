package api

import (
	"net/http"
	"net/http/httptest"
)

// newMLTestServer — тестовый сервер. GET /v1/versions отвечает 404, как ML без этого маршрута: кэш разборов
// тогда не фильтруется по версии промпта, а подделки ML не видят лишнего запроса.
func newMLTestServer(h http.Handler) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/versions" {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
}
