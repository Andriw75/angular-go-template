package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"back/domain"
	"back/domain/inputs"
	"back/infrastructure/auth"
	"back/services"
)

// testSecret genera el secreto en runtime para no versionar literales que
// Gitleaks (correctamente) confundiría con una credencial real.
func testSecret(t *testing.T) string {
	t.Helper()

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("generar secreto de test: %v", err)
	}
	return hex.EncodeToString(b)
}

func newTestAuthHandler(t *testing.T) (*AuthHandler, *auth.JWTManager, *auth.JWTStore) {
	t.Helper()

	store := auth.NewJWTStore()
	manager := auth.NewJWTManager(testSecret(t), 15, 5)
	manager.Store = store

	deps := &Dependencies{
		Config: &services.Config{
			CookieName:       "test_token",
			JWTStoreEnabled:  true,
			JWTExpirationMin: 15,
		},
		JWTManager: manager,
		JWTStore:   store,
	}
	return NewAuthHandler(deps), manager, store
}

func TestAuthMiddlewareAcceptsValidJTI(t *testing.T) {
	handler, manager, _ := newTestAuthHandler(t)

	token, err := manager.Generate(1, "user", "user@example.com", true, nil, false)
	if err != nil {
		t.Fatalf("generar token: %v", err)
	}

	called := false
	protected := handler.AuthMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.AddCookie(&http.Cookie{Name: "test_token", Value: token})
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200", rec.Code)
	}
	if !called {
		t.Fatal("el handler protegido debía ejecutarse")
	}
}

func TestAuthMiddlewareRejectsRevokedJTI(t *testing.T) {
	handler, manager, store := newTestAuthHandler(t)

	token, err := manager.Generate(1, "user", "user@example.com", true, nil, false)
	if err != nil {
		t.Fatalf("generar token: %v", err)
	}

	claims, err := manager.Validate(token)
	if err != nil {
		t.Fatalf("validar token: %v", err)
	}
	store.Remove(claims.ID)

	called := false
	protected := handler.AuthMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.AddCookie(&http.Cookie{Name: "test_token", Value: token})
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, se esperaba 401", rec.Code)
	}
	if called {
		t.Fatal("el handler protegido no debía ejecutarse")
	}
	if !strings.Contains(rec.Body.String(), "session_expired") {
		t.Fatalf("respuesta = %s, se esperaba session_expired", rec.Body.String())
	}
}

type fakeUserStore struct {
	user *domain.User
}

func (f *fakeUserStore) Create(context.Context, inputs.UserInput) (domain.User, error) {
	return domain.User{}, nil
}

func (f *fakeUserStore) Update(context.Context, int64, inputs.UserUpdateInput) error { return nil }

func (f *fakeUserStore) UpdatePassword(context.Context, int64, string, bool) error { return nil }

func (f *fakeUserStore) Delete(context.Context, int64) error { return nil }

func (f *fakeUserStore) FindByUsername(context.Context, string) (*domain.User, error) {
	if f.user == nil {
		return nil, domain.NotFound("usuario no encontrado")
	}
	return f.user, nil
}

func (f *fakeUserStore) FindByID(context.Context, int64) (*domain.User, error) {
	if f.user == nil {
		return nil, domain.NotFound("usuario no encontrado")
	}
	return f.user, nil
}

func (f *fakeUserStore) FindAll(context.Context) ([]domain.User, error) {
	if f.user == nil {
		return nil, nil
	}
	return []domain.User{*f.user}, nil
}

func TestTokenRejectsInactiveUser(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	handler.deps.UserStore = &fakeUserStore{user: &domain.User{
		ID:       1,
		Username: "inactive",
		Email:    "inactive@example.com",
		Activo:   false,
	}}
	handler.deps.CryptManager = auth.NewCryptManager()

	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader("username=inactive&password=whatever"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, se esperaba 401", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("un usuario inactivo no debe recibir cookie de sesion")
	}
}

func TestAuthMiddlewareRejectsInactiveClaims(t *testing.T) {
	handler, manager, _ := newTestAuthHandler(t)

	token, err := manager.Generate(1, "user", "user@example.com", false, nil, false)
	if err != nil {
		t.Fatalf("generar token: %v", err)
	}

	called := false
	protected := handler.AuthMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	req := httptest.NewRequest(http.MethodGet, "/users", nil)
	req.AddCookie(&http.Cookie{Name: "test_token", Value: token})
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, se esperaba 401", rec.Code)
	}
	if called {
		t.Fatal("el handler protegido no debia ejecutarse")
	}
	if !strings.Contains(rec.Body.String(), "session_expired") {
		t.Fatalf("respuesta = %s, se esperaba session_expired", rec.Body.String())
	}
}

func TestOptionalAuthTreatsInactiveAsAnonymous(t *testing.T) {
	handler, manager, _ := newTestAuthHandler(t)

	token, err := manager.Generate(1, "user", "user@example.com", false, nil, false)
	if err != nil {
		t.Fatalf("generar token: %v", err)
	}

	var claimsPresent bool
	optional := handler.OptionalAuthMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claimsPresent = GetClaims(r.Context()) != nil
	}))

	req := httptest.NewRequest(http.MethodGet, "/archivos/file.pdf", nil)
	req.AddCookie(&http.Cookie{Name: "test_token", Value: token})
	rec := httptest.NewRecorder()
	optional.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, se esperaba 200", rec.Code)
	}
	if claimsPresent {
		t.Fatal("un claim inactivo no debe inyectarse en el contexto")
	}
}

func TestSSEHubCloseUser(t *testing.T) {
	hub := NewSSEHub()
	client, ok := hub.Register([]sseChannel{{Module: "mensajes_pendientes", Name: "activos"}}, 7, "jti-7", time.Now().Add(time.Hour))
	if !ok {
		t.Fatal("el cliente debia registrarse")
	}

	hub.CloseUser(7)

	select {
	case _, open := <-client.ch:
		if open {
			t.Fatal("el canal debia estar cerrado")
		}
	case <-time.After(time.Second):
		t.Fatal("CloseUser no cerro el stream")
	}
}

func TestSSEHubCloseJTIDoesNotAffectOtherSessions(t *testing.T) {
	hub := NewSSEHub()
	target, _ := hub.Register([]sseChannel{{Module: "lab", Name: "x"}}, 1, "jti-a", time.Now().Add(time.Hour))
	other, _ := hub.Register([]sseChannel{{Module: "lab", Name: "x"}}, 1, "jti-b", time.Now().Add(time.Hour))

	hub.CloseJTI("jti-a")

	select {
	case _, open := <-target.ch:
		if open {
			t.Fatal("el stream de jti-a debia cerrarse")
		}
	case <-time.After(time.Second):
		t.Fatal("CloseJTI no cerro el stream")
	}

	select {
	case _, open := <-other.ch:
		if !open {
			t.Fatal("el stream de jti-b no debia cerrarse")
		}
	default:
		// El canal sigue abierto y sin eventos.
	}
}

func TestSSERevalidateRejectsInactiveUser(t *testing.T) {
	handler := &SSEHandler{deps: &Dependencies{
		Config:    &services.Config{JWTStoreEnabled: false},
		UserStore: &fakeUserStore{user: &domain.User{ID: 1, Activo: false}},
	}}
	client := &sseClient{userID: 1, expires: time.Now().Add(time.Hour)}

	if _, ok := handler.revalidate(context.Background(), client); ok {
		t.Fatal("un usuario inactivo no debe pasar la revalidacion")
	}
}

func TestSSERevalidateAcceptsActiveUser(t *testing.T) {
	handler := &SSEHandler{deps: &Dependencies{
		Config: &services.Config{JWTStoreEnabled: false},
		UserStore: &fakeUserStore{user: &domain.User{
			ID:       1,
			Activo:   true,
			Permisos: []string{"mensajes_pendientes"},
		}},
	}}
	client := &sseClient{userID: 1, expires: time.Now().Add(time.Hour)}

	channels, ok := handler.revalidate(context.Background(), client)
	if !ok || len(channels) == 0 {
		t.Fatalf("se esperaban canales validos, ok=%v channels=%v", ok, channels)
	}
}

type fakeCaptchaService struct {
	verifyErr error
}

func (f *fakeCaptchaService) AllowChallenge(string) (bool, time.Duration) {
	return true, 0
}

func (f *fakeCaptchaService) Challenge(string, string) (*auth.CaptchaChallenge, error) {
	return &auth.CaptchaChallenge{Enabled: true, Token: "token", Challenge: "challenge"}, nil
}

func (f *fakeCaptchaService) Verify(string, string, string, string) error {
	return f.verifyErr
}

func testPasswordHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := auth.NewCryptManager().Hash(password)
	if err != nil {
		t.Fatalf("hash de test: %v", err)
	}
	return hash
}

func enableCaptcha(t *testing.T, handler *AuthHandler) *fakeCaptchaService {
	t.Helper()
	fake := &fakeCaptchaService{}
	handler.deps.Config.CaptchaEnabled = true
	handler.deps.CaptchaManager = fake
	handler.deps.UserStore = &fakeUserStore{user: &domain.User{
		ID:       1,
		Username: "active",
		Email:    "active@example.com",
		Password: testPasswordHash(t, "whatever"),
		Activo:   true,
	}}
	handler.deps.CryptManager = auth.NewCryptManager()
	return fake
}
func TestTokenRequiresCaptchaWhenEnabled(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	enableCaptcha(t, handler)

	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader("username=active&password=whatever"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, se esperaba 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "captcha_required") {
		t.Fatalf("respuesta = %s, se esperaba captcha_required", rec.Body.String())
	}
}

func TestTokenAcceptsValidCaptcha(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	enableCaptcha(t, handler)

	body := "username=active&password=whatever&captcha_token=token&captcha_nonce=0000&captcha_answer=ABCDE"
	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "test-agent")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) == 0 {
		t.Fatal("se esperaba cookie de sesion")
	}
}

func TestTokenRejectsInvalidCaptcha(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	fake := enableCaptcha(t, handler)
	fake.verifyErr = auth.ErrCaptchaInvalid

	body := "username=active&password=whatever&captcha_token=token&captcha_nonce=0000&captcha_answer=WRONG"
	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "test-agent")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "captcha_failed") {
		t.Fatalf("respuesta = %s, se esperaba captcha_failed", rec.Body.String())
	}
}

func TestTokenRejectsBotHoneypot(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	handler.deps.Config.CaptchaEnabled = false
	handler.deps.UserStore = &fakeUserStore{user: &domain.User{ID: 1, Username: "active", Activo: true}}
	handler.deps.CryptManager = auth.NewCryptManager()

	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader("username=active&password=whatever&website=spam"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, se esperaba 401", rec.Code)
	}
}

func TestTokenWithoutCaptchaWhenDisabled(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	handler.deps.Config.CaptchaEnabled = false
	handler.deps.UserStore = &fakeUserStore{user: &domain.User{
		ID:       1,
		Username: "active",
		Email:    "active@example.com",
		Password: testPasswordHash(t, "whatever"),
		Activo:   true,
	}}
	handler.deps.CryptManager = auth.NewCryptManager()

	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader("username=active&password=whatever"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestTokenLimitsCaptchaFailuresByIP(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	fake := enableCaptcha(t, handler)
	fake.verifyErr = auth.ErrCaptchaInvalid
	handler.deps.CaptchaFailureLimiter = auth.NewRateLimiter(6, 6)

	body := "username=active&password=whatever&captcha_token=token&captcha_nonce=0000&captcha_answer=WRONG"
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.Token(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("intento %d: status = %d", i+1, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, se esperaba 429", rec.Code)
	}
}

func TestTokenLimitsLoginAttemptsByIP(t *testing.T) {
	handler, _, _ := newTestAuthHandler(t)
	enableCaptcha(t, handler)
	// 1 intento por minuto: con -race bcrypt puede tardar mas de un segundo y un
	// bucket de 1 token/segundo se recargaria antes del segundo intento.
	handler.deps.LoginIPLimiter = auth.NewRateLimiter(1, 1)

	body := "username=active&password=whatever&captcha_token=token&captcha_nonce=0000&captcha_answer=ABCDE"
	req := httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.Token(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("primer intento: status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/auth/token", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	handler.Token(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("segundo intento: status = %d, se esperaba 429", rec.Code)
	}
}
