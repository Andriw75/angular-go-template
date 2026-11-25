package handlers

import (
	"net/http"
)

type CaptchaHandler struct {
	deps *Dependencies
}

func NewCaptchaHandler(deps *Dependencies) *CaptchaHandler {
	return &CaptchaHandler{deps: deps}
}

// Status indica si el CAPTCHA esta activo. El frontend lo usa para mostrar u
// ocultar el widget sin depender de APP_ENV.
func (h *CaptchaHandler) Status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	writeJSON(w, http.StatusOK, map[string]any{"enabled": h.deps.Config.CaptchaEnabled})
}

// Challenge entrega un desafio firmado con proof-of-work y una imagen visual.
// El cliente resuelve el PoW y el usuario transcribe el codigo de la imagen.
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
		writeRetryAfter(w, retry, "demasiadas solicitudes; intenta mas tarde")
		return
	}

	challenge, err := h.deps.CaptchaManager.Challenge(ip, r.UserAgent())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "captcha no disponible")
		return
	}

	writeJSON(w, http.StatusOK, challenge)
}
