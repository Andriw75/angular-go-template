package handlers

import (
	"net/http"
	"strconv"
)

type CaptchaHandler struct {
	deps *Dependencies
}

func NewCaptchaHandler(deps *Dependencies) *CaptchaHandler {
	return &CaptchaHandler{deps: deps}
}

// Challenge entrega un desafio proof-of-work firmado. El cliente lo resuelve
// en segundo plano; no hay imagen ni interaccion del usuario.
func (h *CaptchaHandler) Challenge(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")

	if !h.deps.Config.CaptchaEnabled {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	if h.deps.CaptchaManager == nil {
		writeJSONError(w, http.StatusInternalServerError, "captcha no disponible")
		return
	}

	ip := clientIP(r)
	if allowed, retry := h.deps.CaptchaManager.AllowChallenge(ip); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		writeJSONErrorCode(w, http.StatusTooManyRequests, "too_many_attempts", "demasiadas solicitudes; intenta mas tarde")
		return
	}

	token, challenge, difficulty, expiresIn, err := h.deps.CaptchaManager.Challenge(ip, r.UserAgent())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "captcha no disponible")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":    true,
		"token":      token,
		"challenge":  challenge,
		"difficulty": difficulty,
		"expires_in": expiresIn,
	})
}
