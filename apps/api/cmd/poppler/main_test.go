package main

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestConvert(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed (poppler-utils)")
	}
	testLimits := limits{maxSize: 4 << 10, timeout: 10 * time.Second, maxConcurrent: 2}
	handler := newHandler(testLimits)

	// Long enough that the output reaches pdftotext's stdout in several
	// reads, so a character split between two of them would show.
	long := strings.Repeat("Sektionsmöte på Ängen i år ", 100)

	tests := []struct {
		name     string
		form     map[string][]byte
		status   int
		wantText string
	}{
		{
			name:     "Swedish text",
			form:     map[string][]byte{"file": buildPDF(t, "Styrelsemöte: Åsa, Ärla och Östen")},
			status:   http.StatusOK,
			wantText: "Styrelsemöte: Åsa, Ärla och Östen",
		},
		{
			name:     "several pages",
			form:     map[string][]byte{"file": buildPDF(t, "Första sidan", "Andra sidan")},
			status:   http.StatusOK,
			wantText: "Första sidan\n\n\fAndra sidan",
		},
		{
			name:     "no text, like a scanned PDF",
			form:     map[string][]byte{"file": buildPDF(t, "")},
			status:   http.StatusOK,
			wantText: "",
		},
		{
			name: "other parts are ignored",
			form: map[string][]byte{
				"name": []byte("protokoll.pdf"),
				"file": buildPDF(t, "Protokoll"),
			},
			status:   http.StatusOK,
			wantText: "Protokoll",
		},
		{
			name:   "not a PDF",
			form:   map[string][]byte{"file": []byte("<html>not a pdf</html>")},
			status: http.StatusUnsupportedMediaType,
		},
		{
			name:   "a broken PDF",
			form:   map[string][]byte{"file": []byte("%PDF-1.4\nthis is not a PDF body")},
			status: http.StatusUnprocessableEntity,
		},
		{
			name:   "too large",
			form:   map[string][]byte{"file": buildPDF(t, long+long)},
			status: http.StatusRequestEntityTooLarge,
		},
		{
			name:   "no file",
			form:   map[string][]byte{"name": []byte("protokoll.pdf")},
			status: http.StatusBadRequest,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, formRequest(t, tc.form))
			if response.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", response.Code, tc.status, response.Body)
			}
			if tc.status != http.StatusOK {
				return
			}
			if got := response.Body.String(); got != tc.wantText {
				t.Errorf("text %q, want %q", got, tc.wantText)
			}
		})
	}

	t.Run("long text", func(t *testing.T) {
		bigLimits := testLimits
		bigLimits.maxSize = 1 << 20
		pages := make([]string, 40)
		for i := range pages {
			pages[i] = long
		}
		response := httptest.NewRecorder()
		newHandler(bigLimits).ServeHTTP(response,
			formRequest(t, map[string][]byte{"file": buildPDF(t, pages...)}))
		if response.Code != http.StatusOK {
			t.Fatalf("status %d: %s", response.Code, response.Body)
		}
		got := strings.Join(strings.Fields(response.Body.String()), " ")
		if want := strings.Join(strings.Fields(strings.Join(pages, " ")), " "); got != want {
			t.Errorf("text differs: got %d bytes, want %d", len(got), len(want))
		}
	})
}

func TestHealth(t *testing.T) {
	response := httptest.NewRecorder()
	newHandler(
		defaultLimits,
	).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK {
		t.Errorf("status %d, want 200", response.Code)
	}
}

// formRequest is a POST / with each form entry as a file part, the way
// the API's search sync sends PDFs.
func formRequest(t *testing.T, form map[string][]byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, content := range form {
		part, err := writer.CreateFormFile(name, name+".pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	return request
}

// buildPDF returns a PDF with one page per text, written in Helvetica
// with WinAnsiEncoding; an empty text makes a page without any. Texts
// wrap at 90 characters, and a page holds about 60 lines.
func buildPDF(t *testing.T, pages ...string) []byte {
	t.Helper()
	var objects []string
	add := func(object string) int {
		objects = append(objects, object)
		return len(objects)
	}
	catalog := add("") // filled in once the pages exist
	pagesID := add("")
	font := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	var kids []string
	for _, text := range pages {
		var content strings.Builder
		if text != "" {
			encoded := latin1(t, text)
			content.WriteString("BT /F1 10 Tf 12 TL 40 800 Td\n")
			for _, line := range wrap(encoded, 90) {
				fmt.Fprintf(&content, "(%s) Tj T*\n", line)
			}
			content.WriteString("ET")
		}
		stream := add(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream",
			content.Len(), content.String()))
		page := add(fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 595 842] "+
				"/Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>",
			pagesID, font, stream))
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
	}
	objects[catalog-1] = fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID)
	objects[pagesID-1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(kids))

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, catalog, xref)
	return pdf.Bytes()
}

// latin1 encodes text for WinAnsiEncoding, which agrees with Latin-1 for
// the letters the tests use (å, ä, ö).
func latin1(t *testing.T, text string) string {
	t.Helper()
	encoded := make([]byte, 0, len(text))
	for _, letter := range text {
		if letter > 0xff {
			t.Fatalf("%q is not in Latin-1", letter)
		}
		encoded = append(encoded, byte(letter))
	}
	return string(encoded)
}

// wrap splits text into lines of at most width bytes, at spaces.
func wrap(text string, width int) []string {
	var lines []string
	var line strings.Builder
	for _, word := range strings.Fields(text) {
		if line.Len() > 0 && line.Len()+1+len(word) > width {
			lines = append(lines, line.String())
			line.Reset()
		}
		if line.Len() > 0 {
			line.WriteByte(' ')
		}
		line.WriteString(word)
	}
	if line.Len() > 0 {
		lines = append(lines, line.String())
	}
	return lines
}
