package handlers

import (
	"bytes"
	"mime/multipart"
	"testing"
)

func testFileHeader(t *testing.T, name string, content []byte) *multipart.FileHeader {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("files", name)
	if err != nil {
		t.Fatalf("crear parte: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("escribir parte: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("cerrar writer: %v", err)
	}

	reader := multipart.NewReader(&buf, writer.Boundary())
	form, err := reader.ReadForm(1 << 20)
	if err != nil {
		t.Fatalf("leer form: %v", err)
	}
	t.Cleanup(func() { _ = form.RemoveAll() })

	files := form.File["files"]
	if len(files) != 1 {
		t.Fatalf("se esperaba 1 archivo, se obtuvieron %d", len(files))
	}
	return files[0]
}

func TestValidateUploadContentAcceptsUTF8Text(t *testing.T) {
	fh := testFileHeader(t, "nota.txt", []byte("hola mundo\n"))
	if err := validateUploadContent(fh, ".txt"); err != nil {
		t.Fatalf("texto UTF-8 rechazado: %v", err)
	}
}

func TestValidateUploadContentRejectsMismatchedContent(t *testing.T) {
	fh := testFileHeader(t, "falsa.png", []byte("esto no es una imagen"))
	if err := validateUploadContent(fh, ".png"); err == nil {
		t.Fatal("se esperaba error por contenido que no coincide con la extension")
	}
}

func TestValidateUploadContentRejectsHTMLAsText(t *testing.T) {
	fh := testFileHeader(t, "x.txt", []byte("<html><body>no</body></html>"))
	if err := validateUploadContent(fh, ".txt"); err == nil {
		t.Fatal("se esperaba error para HTML disfrazado de txt")
	}
}
