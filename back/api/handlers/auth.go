package handlers

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"back/domain/inputs"
	"back/domain/outputs"
	"back/infrastructure/auth"
	"back/services"
)

type AuthHandler struct {
	deps *Dependencies
}

func NewAuthHandler(deps *Dependencies) *AuthHandler {
	return &AuthHandler{deps: deps}
}

// setSessionHeaders expone al frontend cuánto le queda al token actual.
// El backend solo aporta el dato; el frontend decide si muestra el contador.
func (h *AuthHandler) setSessionHeaders(w http.ResponseWriter, claims *auth.Claims) {
	if claims == nil || claims.ExpiresAt == nil {
		return
	}

	remaining := int(time.Until(claims.ExpiresAt.Time).Seconds())
	if remaining < 0 {
		remaining = 0
	}

	w.Header().Set("X-Session-Expires-In", strconv.Itoa(remaining))
}

func (h *AuthHandler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.deps.Config.CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.deps.Config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		Expires:  time.Now().Add(time.Duration(h.deps.Config.JWTExpirationMin) * time.Minute),
	})
}

func (h *AuthHandler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.deps.Config.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.deps.Config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// setCSRFCookie emite la cookie legible por JS que el cliente reenvía en la
// cabecera X-CSRF-Token (patrón double-submit).
func (h *AuthHandler) setCSRFCookie(w http.ResponseWriter) {
	if h.deps.Config.CSRFCookieName == "" {
		return
	}
	token, err := auth.NewRandomToken()
	if err != nil {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.deps.Config.CSRFCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		Secure:   h.deps.Config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// ensureCSRFCookie emite la cookie CSRF si el cliente aún no la tiene, para no
// romper sesiones que existían antes de este cambio.
func (h *AuthHandler) ensureCSRFCookie(w http.ResponseWriter, r *http.Request) {
	if h.deps.Config.CSRFCookieName == "" {
		return
	}
	if _, err := r.Cookie(h.deps.Config.CSRFCookieName); err != nil {
		h.setCSRFCookie(w)
	}
}

func (h *AuthHandler) clearCSRFCookie(w http.ResponseWriter) {
	if h.deps.Config.CSRFCookieName == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     h.deps.Config.CSRFCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		Secure:   h.deps.Config.CookieSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

var errInactiveUser = errors.New("usuario inactivo")

// expireSession limpia la cookie y responde 401 cuando el jti ya no es válido.
func (h *AuthHandler) expireSession(w http.ResponseWriter) {
	h.clearSessionCookie(w)
	writeJSONErrorCode(w, http.StatusUnauthorized, "session_expired", "la sesión expiró; inicia sesión de nuevo")
}

// renewToken genera un token nuevo y rota su jti. Con JWTLoadUserOnRenew,
// recarga permisos y estado desde la base y rechaza cuentas inactivas.
func (h *AuthHandler) renewToken(ctx context.Context, claims *auth.Claims) (string, error) {
	var (
		token string
		err   error
	)
	if h.deps.Config.JWTLoadUserOnRenew {
		user, uerr := h.deps.UserStore.FindByID(ctx, claims.UserID)
		if uerr != nil {
			return "", uerr
		}
		if !user.Activo {
			return "", errInactiveUser
		}
		token, err = h.deps.JWTManager.Generate(user.ID, user.Username, user.Email, user.Activo, user.Permisos, user.MustChangePassword)
	} else {
		token, err = h.deps.JWTManager.Generate(claims.UserID, claims.Username, claims.Email, claims.Activo, claims.Permisos, claims.MustChangePassword)
	}
	if err != nil {
		return "", err
	}

	if h.deps.Config.JWTStoreEnabled {
		if renewed, verr := h.deps.JWTManager.Validate(token); verr == nil && renewed.ID != "" {
			exp := time.Time{}
			if renewed.ExpiresAt != nil {
				exp = renewed.ExpiresAt.Time
			}
			h.deps.JWTStore.Rotate(claims.ID, renewed.ID, renewed.UserID, exp)
		}
	}
	return token, nil
}

// clientIP prioriza las cabeceras que pone nginx. Si el binario se expone
// directamente, un atacante podría falsificarlas para evadir el límite por IP,
// pero el límite por usuario sigue activo.
func clientIP(r *http.Request) string {
	if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
		return ip
	}
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		if i := strings.IndexByte(forwarded, ','); i >= 0 {
			forwarded = forwarded[:i]
		}
		return strings.TrimSpace(forwarded)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// allowCaptchaFailure limita por IP los fallos de honeypot/CAPTCHA sin contar
// contra el límite de contraseña de un usuario concreto.
func (h *AuthHandler) allowCaptchaFailure(w http.ResponseWriter, ip string) bool {
	if h.deps.CaptchaFailureLimiter == nil {
		return true
	}
	allowed, retry := h.deps.CaptchaFailureLimiter.Allow("captcha-fail|" + ip)
	if !allowed {
		writeRetryAfter(w, retry, "demasiados fallos de verificación; intenta más tarde")
		return false
	}
	return true
}

func (h *AuthHandler) Token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	// PostFormValue evita leer credenciales de la query string, que terminaria
	// registrada por proxies y logs de acceso.
	username := strings.TrimSpace(r.PostFormValue("username"))
	password := r.PostFormValue("password")

	if username == "" || password == "" {
		writeJSONError(w, http.StatusBadRequest, "username and password are required")
		return
	}

	ip := clientIP(r)
	key := auth.LoginKey(ip, username)

	// Límite global por IP: frena credential stuffing repartido entre usuarios.
	if h.deps.LoginIPLimiter != nil {
		if allowed, retry := h.deps.LoginIPLimiter.Allow("login|" + ip); !allowed {
			writeRetryAfter(w, retry, "demasiados intentos desde esta IP; intenta más tarde")
			return
		}
	}
	if h.deps.LoginLimiter != nil {
		if allowed, retry := h.deps.LoginLimiter.Allowed(key); !allowed {
			writeRetryAfter(w, retry, "demasiados intentos; intenta más tarde")
			return
		}
	}

	// Honeypot: un humano no ve este campo; si llega con valor, es un bot.
	if strings.TrimSpace(r.PostFormValue("website")) != "" {
		if !h.allowCaptchaFailure(w, ip) {
			return
		}
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if h.deps.Config.CaptchaEnabled {
		if h.deps.CaptchaManager == nil {
			writeJSONError(w, http.StatusInternalServerError, "internal error")
			return
		}
		captchaToken := r.PostFormValue("captcha_token")
		captchaNonce := r.PostFormValue("captcha_nonce")
		captchaAnswer := r.PostFormValue("captcha_answer")
		if captchaToken == "" || captchaNonce == "" || captchaAnswer == "" {
			if !h.allowCaptchaFailure(w, ip) {
				return
			}
			writeJSONErrorCode(w, http.StatusBadRequest, "captcha_required", "verificación anti-bot requerida")
			return
		}
		if err := h.deps.CaptchaManager.Verify(captchaToken, captchaNonce, captchaAnswer, r.UserAgent()); err != nil {
			if !h.allowCaptchaFailure(w, ip) {
				return
			}
			writeJSONErrorCode(w, http.StatusBadRequest, "captcha_failed", "no se pudo verificar la solicitud; intenta de nuevo")
			return
		}
	}

	user, err := h.deps.UserStore.FindByUsername(r.Context(), username)
	if err != nil || user == nil || !user.Activo || !h.deps.CryptManager.Verify(user.Password, password) {
		if h.deps.LoginLimiter != nil {
			h.deps.LoginLimiter.Fail(key)
		}
		writeJSONError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if h.deps.LoginLimiter != nil {
		h.deps.LoginLimiter.Reset(key)
	}

	token, err := h.deps.JWTManager.Generate(user.ID, user.Username, user.Email, user.Activo, user.Permisos, user.MustChangePassword)
	if err != nil {
		slog.Error("failed to generate token", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.setSessionCookie(w, token)
	h.setCSRFCookie(w)

	claims, _ := h.deps.JWTManager.Validate(token)
	h.setSessionHeaders(w, claims)

	writeJSON(w, http.StatusOK, outputs.ToUserResponse(user))
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	claims := GetClaims(r.Context())
	if h.deps.Config.JWTStoreEnabled && claims != nil && claims.ID != "" {
		h.deps.JWTStore.Remove(claims.ID)
	}
	if h.deps.SSEHub != nil && claims != nil {
		if claims.ID != "" {
			h.deps.SSEHub.CloseJTI(claims.ID)
		} else {
			h.deps.SSEHub.CloseUser(claims.UserID)
		}
	}

	h.clearSessionCookie(w)
	h.clearCSRFCookie(w)

	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	claims := GetClaims(r.Context())
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	h.setSessionHeaders(w, claims)

	writeJSON(w, http.StatusOK, outputs.UserResponse{
		ID:                 claims.UserID,
		Username:           claims.Username,
		Email:              claims.Email,
		Activo:             claims.Activo,
		Permisos:           claims.Permisos,
		MustChangePassword: claims.MustChangePassword,
	})
}

// ChangePassword permite al usuario autenticado cambiar su propia contraseña.
// Al terminar revoca todos sus tokens y limpia la cookie: debe volver a entrar.
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	claims := GetClaims(r.Context())
	if claims == nil {
		writeJSONError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var input inputs.ChangePasswordInput
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := decodeJSON(r, &input); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if input.CurrentPassword == "" || input.NewPassword == "" {
		writeJSONError(w, http.StatusBadRequest, "current_password y new_password son obligatorios")
		return
	}

	user, err := h.deps.UserStore.FindByID(r.Context(), claims.UserID)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "user not found")
		return
	}
	if !h.deps.CryptManager.Verify(user.Password, input.CurrentPassword) {
		writeJSONError(w, http.StatusBadRequest, "la contraseña actual es incorrecta")
		return
	}
	if input.CurrentPassword == input.NewPassword {
		writeJSONError(w, http.StatusBadRequest, "la contraseña nueva debe ser diferente a la actual")
		return
	}
	if err := services.ValidatePasswordForUser(user.Username, input.NewPassword); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := h.deps.CryptManager.Hash(input.NewPassword)
	if err != nil {
		slog.Error("failed to hash password", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := h.deps.UserStore.UpdatePassword(r.Context(), user.ID, hash, false); err != nil {
		slog.Error("failed to update password", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if h.deps.Config.JWTStoreEnabled {
		h.deps.JWTStore.RemoveUserTokens(user.ID)
	}
	if h.deps.SSEHub != nil {
		h.deps.SSEHub.CloseUser(user.ID)
	}
	h.clearSessionCookie(w)

	writeJSON(w, http.StatusOK, map[string]string{"message": "contraseña actualizada; inicia sesión de nuevo"})
}

func (h *AuthHandler) AuthMiddleware(requiredPermission ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(h.deps.Config.CookieName)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "not authenticated")
				return
			}

			claims, err := h.deps.JWTManager.Validate(cookie.Value)
			if err != nil {
				h.clearSessionCookie(w)
				writeJSONError(w, http.StatusUnauthorized, "invalid token")
				return
			}

			// El claim puede estar desactualizado si el usuario fue desactivado.
			if !claims.Activo {
				h.expireSession(w)
				return
			}

			// Con el store activo, un jti ausente significa sesión revocada o
			// perdida al reiniciar el proceso: se exige iniciar sesión de nuevo.
			if h.deps.Config.JWTStoreEnabled {
				if claims.ID == "" || !h.deps.JWTStore.Exists(claims.ID) {
					h.expireSession(w)
					return
				}
			}

			if h.deps.JWTManager.ShouldRenew(claims) {
				newToken, err := h.renewToken(r.Context(), claims)
				if err != nil {
					h.expireSession(w)
					return
				}
				h.setSessionCookie(w, newToken)
				if renewedClaims, verr := h.deps.JWTManager.Validate(newToken); verr == nil {
					claims = renewedClaims
				}
			}

			h.setSessionHeaders(w, claims)
			h.ensureCSRFCookie(w, r)

			// Bloquea todo salvo las rutas de auth hasta que el usuario cambie
			// la contraseña inicial.
			if claims.MustChangePassword && !strings.HasPrefix(r.URL.Path, "/auth/") {
				writeJSONErrorCode(w, http.StatusForbidden, "password_change_required", "debes cambiar la contraseña antes de continuar")
				return
			}

			if len(requiredPermission) > 0 {
				if !tienePermiso(claims.Permisos, requiredPermission[0]) {
					writeJSONError(w, http.StatusForbidden, "forbidden")
					return
				}
			}

			ctx := WithClaims(r.Context(), claims)
			if meta := RequestMetaFrom(ctx); meta != nil {
				meta.UserID = claims.UserID
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (h *AuthHandler) OptionalAuthMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie(h.deps.Config.CookieName)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			claims, err := h.deps.JWTManager.Validate(cookie.Value)
			if err != nil || !claims.Activo {
				next.ServeHTTP(w, r)
				return
			}

			// Si el token fue revocado, se trata como anónimo.
			if h.deps.Config.JWTStoreEnabled {
				if claims.ID == "" || !h.deps.JWTStore.Exists(claims.ID) {
					next.ServeHTTP(w, r)
					return
				}
			}

			h.setSessionHeaders(w, claims)
			h.ensureCSRFCookie(w, r)

			ctx := WithClaims(r.Context(), claims)
			if meta := RequestMetaFrom(ctx); meta != nil {
				meta.UserID = claims.UserID
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func tienePermiso(permisos []string, required string) bool {
	for _, p := range permisos {
		if p == required {
			return true
		}
	}
	return false
}
