package tracing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRedactURL(t *testing.T) {
	for _, tc := range []struct {
		url, want string
		redacted  bool
	}{
		{
			"https://discord.com/api/webhooks/123456/s3cr3t-t0ken",
			"https://discord.com/api/webhooks/REDACTED",
			true,
		},
		{
			"https://discordapp.com/api/webhooks/123/abc?wait=true",
			"https://discordapp.com/api/webhooks/REDACTED",
			true,
		},
		{"https://exp.host/--/api/v2/push/send", "https://exp.host/--/api/v2/push/send", false},
		{"http://meilisearch:7700/multi-search", "http://meilisearch:7700/multi-search", false},
	} {
		got, redacted := redactURL(tc.url)
		if got != tc.want || redacted != tc.redacted {
			t.Errorf(
				"redactURL(%q) = %q, %v; want %q, %v",
				tc.url,
				got,
				redacted,
				tc.want,
				tc.redacted,
			)
		}
	}
}

// The token must not reach an exported span, through the same otelhttp
// transport the API's outgoing requests use.
func TestWebhookTokenIsNotExported(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(redactingExporter{SpanExporter: exporter}),
	)
	client := &http.Client{Transport: otelhttp.NewTransport(
		http.DefaultTransport, otelhttp.WithTracerProvider(provider))}

	response, err := client.Post(
		server.URL+"/api/webhooks/123/s3cr3t-t0ken",
		"application/json",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("%d spans, want 1", len(spans))
	}
	sawURL := false
	for _, attr := range spans[0].Attributes {
		if strings.Contains(attr.Value.String(), "s3cr3t-t0ken") {
			t.Errorf("%s = %q holds the token", attr.Key, attr.Value.String())
		}
		if attr.Key == "url.full" || attr.Key == "http.url" {
			sawURL = true
		}
	}
	if !sawURL {
		t.Error("the span has no URL attribute, so the test doesn't check the redaction")
	}
}
