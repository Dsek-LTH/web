package tracing

import (
	"context"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// redactedURLKeys are the attributes HTTP client spans put the request URL
// in: url.full in current semantic conventions, http.url in older ones.
var redactedURLKeys = map[attribute.Key]bool{"url.full": true, "http.url": true}

// webhookSegment marks where a webhook URL's secret starts: Discord's are
// /api/webhooks/{id}/{token}, and anyone holding the URL can post as the
// webhook.
const webhookSegment = "/webhooks/"

// redactingExporter replaces the secret part of webhook URLs before spans
// leave the process, since traces are readable by anyone who can log in to
// Grafana and are kept for a week. It works on finished spans because
// otelhttp only sets the URL after starting the span, and an exported span
// can't be changed in place, so a span holding a webhook URL is copied.
type redactingExporter struct {
	sdktrace.SpanExporter
}

func (e redactingExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	out := spans
	copied := false
	for i, span := range spans {
		redacted, ok := redactSpan(span)
		if !ok {
			continue
		}
		if !copied {
			// The slice is the batcher's, so change a copy.
			out = append([]sdktrace.ReadOnlySpan(nil), spans...)
			copied = true
		}
		out[i] = redacted
	}
	return e.SpanExporter.ExportSpans(ctx, out)
}

// redactSpan returns a copy of span with its webhook URLs redacted, and
// whether it held any.
func redactSpan(span sdktrace.ReadOnlySpan) (sdktrace.ReadOnlySpan, bool) {
	var attrs []attribute.KeyValue
	for i, attr := range span.Attributes() {
		if !redactedURLKeys[attr.Key] {
			continue
		}
		redacted, ok := redactURL(attr.Value.AsString())
		if !ok {
			continue
		}
		if attrs == nil {
			attrs = append([]attribute.KeyValue(nil), span.Attributes()...)
		}
		attrs[i] = attribute.String(string(attr.Key), redacted)
	}
	if attrs == nil {
		return span, false
	}
	stub := tracetest.SpanStubFromReadOnlySpan(span)
	stub.Attributes = attrs
	return stub.Snapshot(), true
}

// redactURL cuts a webhook URL off after "/webhooks/", and reports whether
// it did.
func redactURL(rawURL string) (string, bool) {
	index := strings.Index(rawURL, webhookSegment)
	if index < 0 {
		return rawURL, false
	}
	return rawURL[:index+len(webhookSegment)] + "REDACTED", true
}
