package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFilesRejectsTraversal(t *testing.T) {
	cfg := &Config{PublicDir: t.TempDir()}
	svc := &DocumentoService{cfg: cfg}

	if _, err := svc.writeFiles("../../evil", 1, []byte("pdf"), []byte("xlsx")); err == nil {
		t.Fatal("se esperaba un error al intentar escribir fuera de documentos")
	}

	escaped := filepath.Join(cfg.PublicDir, "evil-v1.pdf")
	if _, err := os.Stat(escaped); !os.IsNotExist(err) {
		t.Fatalf("el archivo no debia existir fuera de documentos: %s", escaped)
	}
}

func TestWriteFilesCreatesInsideDocumentos(t *testing.T) {
	cfg := &Config{PublicDir: t.TempDir()}
	svc := &DocumentoService{cfg: cfg}

	files, err := svc.writeFiles("BUS-2026-000001", 1, []byte("pdf"), []byte("xlsx"))
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("se esperaban 2 archivos, se obtuvieron %d", len(files))
	}
	for _, f := range files {
		path := filepath.Join(cfg.DocumentosDir(), f.FileName)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("el archivo %s debia existir: %v", path, err)
		}
	}
}

func TestValidDocumentName(t *testing.T) {
	valid := []string{"BUS-2026-000001-v1.pdf", "x.xlsx"}
	for _, name := range valid {
		if !validDocumentName(name) {
			t.Fatalf("%q debia ser valido", name)
		}
	}

	invalid := []string{"", ".", "..", "../x.pdf", `..\x.pdf`, "a/b.pdf", "a\x00b.pdf"}
	for _, name := range invalid {
		if validDocumentName(name) {
			t.Fatalf("%q debia ser invalido", name)
		}
	}
}
