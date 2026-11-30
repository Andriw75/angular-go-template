package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"back/infrastructure/database"
	"back/services"
)

func TestRequestLoggerStoresRequest(t *testing.T) {
	db, err := database.Open(&services.Config{
		DBType: "sqlite",
		DBPath: filepath.Join(t.TempDir(), "test.db"),
	})
	if err != nil {
		t.Fatalf("abrir sqlite: %v", err)
	}
	defer db.Close()
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrar: %v", err)
	}

	writer := services.NewRequestLogWriter(database.NewRequestLogStore(db), 16)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = writer.Close(ctx)
	})

	handler := requestLogger(writer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/buses?q=secreto", nil)
	req.Header.Set("X-Real-IP", "203.0.113.10")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := writer.Close(ctx); err != nil {
		t.Fatalf("cerrar writer: %v", err)
	}

	var (
		method, route, path, ip string
		status                  int
	)
	err = db.QueryRow(`SELECT method, route, path, status, ip FROM request_logs LIMIT 1`).
		Scan(&method, &route, &path, &status, &ip)
	if err != nil {
		t.Fatalf("leer request_log: %v", err)
	}
	if method != http.MethodGet || route != "/buses" || path != "/buses" {
		t.Fatalf("fila inesperada: method=%s route=%s path=%s", method, route, path)
	}
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, quiero 204", status)
	}
	if ip != "203.0.113.10" {
		t.Fatalf("ip = %q, quiero 203.0.113.10", ip)
	}
}
