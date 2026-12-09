package search

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strings"
	"time"
)

// maxPDFSize caps how much of a single document is read into memory. The
// poppler service takes PDFs up to the same size.
const maxPDFSize = 50 << 20

// popplerClient extracts text from PDFs through the poppler service
// (cmd/poppler, POPPLER_SERVER_URL).
type popplerClient struct {
	url  string
	http *http.Client
}

func (p *popplerClient) healthy(ctx context.Context) bool {
	if p.url == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url+"/health", nil)
	if err != nil {
		return false
	}
	response, err := p.http.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode < 300
}

func (p *popplerClient) toText(ctx context.Context, pdf []byte, fileName string) (string, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	// Typed application/pdf rather than CreateFormFile's
	// application/octet-stream.
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, fileName))
	header.Set("Content-Type", "application/pdf")
	part, err := form.CreatePart(header)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(pdf); err != nil {
		return "", err
	}
	if err := form.Close(); err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, &body)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := p.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return "", fmt.Errorf("poppler: %s", response.Status)
	}
	text, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}
	return filterContent(string(text)), nil
}

// githubPathPattern matches governing-document urls that are paths into
// the Dsek-LTH GitHub organisation rather than full URLs (see
// apps/web/src/lib/utils/servePdf.ts).
var (
	githubPathPattern = regexp.MustCompile(`^(styrdokument|policys|reglemente|stadgar|riktlinjer)`)
	safeGithubPath    = regexp.MustCompile(`^[\w/.-]+$`)
)

// fetchPDF downloads a governing document. GitHub serves its files as
// application/octet-stream, everything else must say application/pdf.
func fetchPDF(ctx context.Context, client *http.Client, docURL string) ([]byte, error) {
	wantType := "application/pdf"
	if githubPathPattern.MatchString(docURL) {
		if !safeGithubPath.MatchString(docURL) {
			return nil, fmt.Errorf("invalid GitHub path %q", docURL)
		}
		docURL = "https://github.com/Dsek-LTH/" + docURL
		wantType = "application/octet-stream"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, docURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch %s: %s", docURL, response.Status)
	}
	if !strings.HasPrefix(response.Header.Get("Content-Type"), wantType) {
		return nil, fmt.Errorf("not a PDF: %s", docURL)
	}
	return io.ReadAll(io.LimitReader(response.Body, maxPDFSize))
}

var (
	// The guild's LaTeX template writes "sektionögalud" in its header in
	// a private-use-area font; the glyphs never show up in queries.
	templateGlyphs = strings.NewReplacer(
		"", "", "", "", "", "", "", "", "", "",
		"", "", "", "", "", "", "", "", "", "",
		"", "", "", "", "", "",
	)
	templateDTLH       = regexp.MustCompile(`-?\s*D\s*(T\s*L|L\s*T)`)
	templateGuildTitle = regexp.MustCompile(`D-SEKTIONEN INOM TLTH\n\s*H\s*\n`)
	trailingSpace      = regexp.MustCompile(`[^\S\r\n]+\n`)
	blankLines         = regexp.MustCompile(`\n{2,}`)
)

// filterContent strips the template header noise from extracted text.
func filterContent(content string) string {
	content = templateGlyphs.Replace(content)
	content = templateDTLH.ReplaceAllString(content, "")
	content = templateGuildTitle.ReplaceAllString(content, "")
	content = trailingSpace.ReplaceAllString(content, "\n")
	return blankLines.ReplaceAllString(content, "\n")
}
