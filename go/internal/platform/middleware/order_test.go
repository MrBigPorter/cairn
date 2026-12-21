package middleware

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

// Req: IM 运行时、迁移与生产安全基线
// Type: positive
func TestMiddleware_RunsInRegisteredOrder(t *testing.T) {
	var order []string
	record := func(name string) gin.HandlerFunc {
		return func(c *gin.Context) {
			order = append(order, name+":before")
			c.Next()
			order = append(order, name+":after")
		}
	}
	engine := newTestEngine(record("first"), record("second"))
	engine.GET("/ok", func(c *gin.Context) {
		order = append(order, "handler")
		c.Status(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", nil))

	want := []string{"first:before", "second:before", "handler", "second:after", "first:after"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
}
