// Command poppler extracts the text of PDFs for the search index's
// governing and meeting documents, with poppler's pdftotext. It runs as a
// container of its own (the poppler image, the Dockerfile's poppler
// target) rather than inside the API: pdftotext is a C PDF parser, so it
// runs without the API's secrets, and a PDF that makes it use a lot of
// memory can only take this container down, not the API.
//
// POST / takes a multipart form with the PDF in its "file" part and
// answers with the text as text/plain, empty for a PDF without any (a
// scanned one). GET /health answers 200 while the server runs.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

// limits bound what one conversion may use. maxConcurrent conversions run
// at once and the rest wait their turn, each holding at most maxSize bytes
// of PDF in memory while it runs.
type limits struct {
	maxSize       int64
	timeout       time.Duration
	maxConcurrent int
}

var defaultLimits = limits{
	// The API reads documents up to the same size (search.maxPDFSize).
	maxSize:       50 << 20,
	timeout:       time.Minute,
	maxConcurrent: 4,
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if _, err := exec.LookPath("pdftotext"); err != nil {
		slog.Error("poppler: pdftotext is not installed", "err", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr:              ":" + cmp.Or(os.Getenv("PORT"), "8800"),
		Handler:           newHandler(defaultLimits),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stopping, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-stopping.Done()
		ctx, cancel := context.WithTimeout(context.Background(), defaultLimits.timeout)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			slog.Error("poppler: shut down", "err", err)
		}
	}()

	slog.Info("poppler: listening", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("poppler: serve", "err", err)
		os.Exit(1)
	}
}

func newHandler(limits limits) http.Handler {
	converter := &converter{limits: limits, slots: make(chan struct{}, limits.maxConcurrent)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{$}", converter.serveHTTP)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, "ok\n")
	})
	return mux
}

type converter struct {
	limits limits
	// slots holds a token per running conversion.
	slots chan struct{}
}

// errNotPDF is a "file" part that doesn't start like a PDF does.
var errNotPDF = errors.New("not a PDF")

func (c *converter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	// Wait for a slot before reading the body, so waiting requests don't
	// hold their PDFs in memory.
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	case <-r.Context().Done():
		return
	}

	start := time.Now()
	name, pdf, err := c.readPDF(w, r)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		httpError(w, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("the PDF is larger than %d bytes", c.limits.maxSize))
		return
	case errors.Is(err, errNotPDF):
		httpError(w, http.StatusUnsupportedMediaType, "the file is not a PDF")
		return
	case err != nil:
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}

	text, err := c.toText(r.Context(), pdf)
	if err != nil {
		slog.Warn("poppler: convert", "name", name, "bytes", len(pdf), "err", err)
		status := http.StatusUnprocessableEntity
		if !isConversionError(err) {
			status = http.StatusInternalServerError
		}
		httpError(w, status, err.Error())
		return
	}
	slog.Info("poppler: converted", "name", name, "bytes", len(pdf),
		"chars", len(text), "duration_ms", time.Since(start).Milliseconds())
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(text)
}

// readPDF returns the "file" part of a multipart request and its file
// name.
func (c *converter) readPDF(w http.ResponseWriter, r *http.Request) (string, []byte, error) {
	// The form's boundaries and headers take a little more than the PDF.
	r.Body = http.MaxBytesReader(w, r.Body, c.limits.maxSize+64<<10)
	reader, err := r.MultipartReader()
	if err != nil {
		return "", nil, fmt.Errorf("expected a multipart form: %w", err)
	}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return "", nil, errors.New(`the form has no "file" part`)
		}
		if err != nil {
			return "", nil, fmt.Errorf("read the form: %w", err)
		}
		if part.FormName() != "file" {
			continue
		}
		pdf, err := readPart(part, c.limits.maxSize)
		if err != nil {
			return "", nil, err
		}
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			return "", nil, errNotPDF
		}
		return part.FileName(), pdf, nil
	}
}

func readPart(part *multipart.Part, maxSize int64) ([]byte, error) {
	pdf, err := io.ReadAll(io.LimitReader(part, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read the file: %w", err)
	}
	if int64(len(pdf)) > maxSize {
		return nil, &http.MaxBytesError{Limit: maxSize}
	}
	return pdf, nil
}

// conversionError is pdftotext failing on the PDF itself (it can't parse
// it, or takes too long), rather than failing to run.
type conversionError struct{ err error }

func (e *conversionError) Error() string { return e.err.Error() }
func (e *conversionError) Unwrap() error { return e.err }

func isConversionError(err error) bool {
	var conversion *conversionError
	return errors.As(err, &conversion)
}

// toText runs pdftotext on the PDF, reading it from stdin and the text
// from stdout, and trims the whitespace around the text.
func (c *converter) toText(requestCtx context.Context, pdf []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(requestCtx, c.limits.timeout)
	defer cancel()
	command := exec.CommandContext(ctx, "pdftotext", "-enc", "UTF-8", "-", "-")
	command.Stdin = bytes.NewReader(pdf)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	// Once pdftotext is killed, stop waiting for its output after this.
	command.WaitDelay = 5 * time.Second

	err := command.Run()
	if requestCtx.Err() != nil {
		return nil, fmt.Errorf("pdftotext: %w", requestCtx.Err())
	}
	if ctx.Err() != nil {
		return nil, &conversionError{fmt.Errorf("pdftotext: gave up after %s", c.limits.timeout)}
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		message := bytes.TrimSpace(stderr.Bytes())
		if len(message) == 0 {
			message = []byte(exit.String())
		}
		return nil, &conversionError{fmt.Errorf("pdftotext: %s", message)}
	}
	if err != nil {
		return nil, fmt.Errorf("pdftotext: %w", err)
	}
	return bytes.TrimSpace(stdout.Bytes()), nil
}

func httpError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message+"\n")
}
