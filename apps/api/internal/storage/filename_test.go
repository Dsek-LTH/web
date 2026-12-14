package storage

import "testing"

func TestPreparedFilename(t *testing.T) {
	for _, tc := range []struct{ name, file, ext, want string }{
		{"Föredragningslista över åäö", "x.pdf", "", "Föredragningslista över åäö.pdf"},
		{"Café", "x.pdf", "", "Café.pdf"},
		{"Protokoll v1.2", "x.pdf", "", "Protokoll v1.2.pdf"},
		{`foo/bar\baz`, "x.pdf", "", "foobarbaz.pdf"},
		{"foo\u0000bar", "x.pdf", "", "foobar.pdf"},
		{"foo\u202ebar", "x.pdf", "", "foobar.pdf"},
		{"foo\u2066bar", "x.pdf", "", "foobar.pdf"},
		{"..", "x.pdf", "", "_.pdf"},
		{"  Motion  ", "x.pdf", "", "Motion.pdf"},
		{"bild", "x.jpg", "webp", "bild.webp"},
	} {
		got := PreparedFilename(tc.name, tc.file)
		if tc.ext != "" {
			got = PreparedFilenameWithExt(tc.name, tc.ext)
		}
		if got != tc.want {
			t.Errorf("PreparedFilename(%q, %q) = %q, want %q", tc.name, tc.file, got, tc.want)
		}
	}
}

func TestWithoutExtension(t *testing.T) {
	for _, tc := range []struct{ filename, want string }{
		{"IMG_0001.jpg", "IMG_0001"},
		{"Utedischot-04590.jpg", "Utedischot-04590"},
		{"archive.tar.gz", "archive.tar"},
		{"README", "README"},
		{".hidden", ".hidden"},
	} {
		if got := WithoutExtension(tc.filename); got != tc.want {
			t.Errorf("WithoutExtension(%q) = %q, want %q", tc.filename, got, tc.want)
		}
	}
}

func TestObjectURLEscapesSegments(t *testing.T) {
	s := &Store{config: Config{BaseURL: "https://minio.example"}}
	got := s.objectURL("documents", "public/2026/S1/Protokoll v1.2 #1.pdf")
	want := "https://minio.example/documents/public/2026/S1/Protokoll%20v1.2%20%231.pdf"
	if got != want {
		t.Errorf("objectURL = %q, want %q", got, want)
	}
}
