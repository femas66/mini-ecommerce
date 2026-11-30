package metrics_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/femas66/mini-ecommerce/pkg/metrics"
	"github.com/gofiber/fiber/v2"
)

func TestPrometheusMiddlewareAndHandler(t *testing.T) {
	app := fiber.New()
	app.Use(metrics.Middleware("test-service"))
	app.Get("/metrics", metrics.Handler())
	app.Get("/api/v1/items/:id", func(c *fiber.Ctx) error {
		return c.SendString("ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/items/12345", nil)
	resp, err := app.Test(req, -1)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on item route, got %d (err=%v)", resp.StatusCode, err)
	}

	metricsReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metricsResp, err := app.Test(metricsReq, -1)
	if err != nil || metricsResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /metrics, got %d (err=%v)", metricsResp.StatusCode, err)
	}

	body, _ := io.ReadAll(metricsResp.Body)
	text := string(body)

	if !strings.Contains(text, `http_requests_total{method="GET",path="/api/v1/items/:id",service="test-service",status="200"}`) {
		t.Fatalf("expected bounded route path metric in /metrics output, got:\n%s", text)
	}
	if !strings.Contains(text, "http_request_duration_seconds_bucket") {
		t.Fatalf("expected latency histogram in /metrics output")
	}
}
