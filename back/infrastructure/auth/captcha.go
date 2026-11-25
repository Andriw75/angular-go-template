package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	captchaVersion            = "v1"
	captchaPurposeLogin       = "login"
	captchaTokenMaxBytes      = 4 << 10
	captchaUsedMaxEntries     = 4096
	captchaDifficultyWindow   = 5 * time.Minute
	captchaDifficultyLimit    = 24
	captchaVisualMaxAnswerLen = 8
)

var (
	ErrCaptchaInvalid = errors.New("captcha invalido")
	ErrCaptchaExpired = errors.New("captcha expirado")
	ErrCaptchaUsed    = errors.New("captcha ya utilizado")

	captchaNonceRe = regexp.MustCompile(`^[0-9a-fA-F]{1,32}$`)
)

type captchaPayload struct {
	ID         string `json:"id"`
	Challenge  string `json:"challenge"`
	Difficulty int    `json:"difficulty"`
	Exp        int64  `json:"exp"`
	Purpose    string `json:"purpose"`
	UAHash     string `json:"ua"`
}

type captchaStat struct {
	count int
	first time.Time
}

type captchaVisual struct {
	answer  string
	expires time.Time
}

// CaptchaManager emite y verifica desafios proof-of-work firmados. El registro
// de tokens usados vive en memoria y se limpia por expiracion; con varias
// instancias habria que moverlo a un store compartido para evitar replay entre
// procesos.
type CaptchaManager struct {
	secret        []byte
	ttl           time.Duration
	difficulty    int
	maxDifficulty int
	issueLimiter  *RateLimiter

	mu        sync.Mutex
	used      map[string]time.Time
	visuals   map[string]captchaVisual
	stats     map[string]*captchaStat
	lastPrune time.Time
}

func NewCaptchaManager(secret string, ttl time.Duration, difficulty, maxDifficulty, challengePerMinute, challengeBurst int) *CaptchaManager {
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	if difficulty < 8 {
		difficulty = 16
	}
	if maxDifficulty < difficulty {
		maxDifficulty = difficulty
	}
	if maxDifficulty > captchaDifficultyLimit {
		maxDifficulty = captchaDifficultyLimit
	}

	return &CaptchaManager{
		secret:        []byte(secret),
		ttl:           ttl,
		difficulty:    difficulty,
		maxDifficulty: maxDifficulty,
		issueLimiter:  NewRateLimiter(challengePerMinute, challengeBurst),
		used:          make(map[string]time.Time),
		visuals:       make(map[string]captchaVisual),
		stats:         make(map[string]*captchaStat),
	}
}

// AllowChallenge aplica un limite por IP a la emision de desafios.
func (m *CaptchaManager) AllowChallenge(ip string) (bool, time.Duration) {
	return m.issueLimiter.Allow("captcha-challenge|" + ip)
}

// Challenge crea un desafio firmado con dos capas: proof-of-work y una imagen
// con un codigo distorsionado. La respuesta visual no viaja al cliente.
func (m *CaptchaManager) Challenge(ip, userAgent string) (*CaptchaChallenge, error) {
	if len(m.secret) == 0 {
		return nil, fmt.Errorf("captcha secret no configurado")
	}

	id, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	challenge, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	code, err := randomCaptchaCode(captchaCodeLength)
	if err != nil {
		return nil, err
	}
	pngBytes, err := renderCaptchaPNG(code)
	if err != nil {
		return nil, err
	}

	difficulty := m.nextDifficulty(ip)
	expires := time.Now().Add(m.ttl)
	payload := captchaPayload{
		ID:         id,
		Challenge:  challenge,
		Difficulty: difficulty,
		Exp:        expires.UnixMilli(),
		Purpose:    captchaPurposeLogin,
		UAHash:     userAgentHash(userAgent),
	}
	token, err := m.sign(payload)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.pruneLocked(time.Now())
	m.visuals[id] = captchaVisual{answer: strings.ToUpper(code), expires: expires}
	m.mu.Unlock()

	return &CaptchaChallenge{
		Enabled:    true,
		Token:      token,
		Challenge:  challenge,
		Difficulty: difficulty,
		ExpiresIn:  int(m.ttl.Seconds()),
		Visual: CaptchaVisual{
			Image:  "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
			Width:  captchaVisualWidth,
			Height: captchaVisualHeight,
		},
	}, nil
}

// Verify comprueba firma, expiracion, User-Agent, proof-of-work, codigo visual
// y que el token no se haya usado antes. Un codigo incorrecto consume el
// desafio para evitar fuerza bruta sobre la imagen.
func (m *CaptchaManager) Verify(token, nonce, answer, userAgent string) error {
	payload, err := m.parse(token)
	if err != nil {
		return err
	}
	if payload.Purpose != captchaPurposeLogin {
		return ErrCaptchaInvalid
	}
	now := time.Now()
	if now.UnixMilli() > payload.Exp {
		return ErrCaptchaExpired
	}
	if payload.Difficulty < m.difficulty || payload.Difficulty > m.maxDifficulty {
		return ErrCaptchaInvalid
	}
	if payload.UAHash != userAgentHash(userAgent) {
		return ErrCaptchaInvalid
	}
	if !captchaNonceRe.MatchString(nonce) {
		return ErrCaptchaInvalid
	}
	answer = strings.ToUpper(strings.TrimSpace(answer))
	if len(answer) < 1 || len(answer) > captchaVisualMaxAnswerLen {
		return ErrCaptchaInvalid
	}

	sum := sha256.Sum256([]byte(payload.Challenge + ":" + nonce))
	if !hasLeadingZeroBits(sum[:], payload.Difficulty) {
		return ErrCaptchaInvalid
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneLocked(now)
	if expires, ok := m.used[payload.ID]; ok && now.Before(expires) {
		return ErrCaptchaUsed
	}
	visual, ok := m.visuals[payload.ID]
	if !ok || now.After(visual.expires) {
		return ErrCaptchaInvalid
	}
	delete(m.visuals, payload.ID)
	if len(m.used) >= captchaUsedMaxEntries {
		return ErrCaptchaInvalid
	}
	m.used[payload.ID] = time.UnixMilli(payload.Exp)
	if subtle.ConstantTimeCompare([]byte(answer), []byte(visual.answer)) != 1 {
		return ErrCaptchaInvalid
	}
	return nil
}

func (m *CaptchaManager) sign(payload captchaPayload) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(encoded))
	signature := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return captchaVersion + "." + encoded + "." + signature, nil
}

func (m *CaptchaManager) parse(token string) (*captchaPayload, error) {
	if token == "" || len(token) > captchaTokenMaxBytes {
		return nil, ErrCaptchaInvalid
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != captchaVersion {
		return nil, ErrCaptchaInvalid
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrCaptchaInvalid
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrCaptchaInvalid
	}

	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, ErrCaptchaInvalid
	}

	var payload captchaPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, ErrCaptchaInvalid
	}
	if payload.ID == "" || payload.Challenge == "" || payload.Exp == 0 {
		return nil, ErrCaptchaInvalid
	}
	return &payload, nil
}

func (m *CaptchaManager) nextDifficulty(ip string) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	m.pruneLocked(now)

	key := strings.ToLower(strings.TrimSpace(ip))
	stat := m.stats[key]
	if stat == nil || now.Sub(stat.first) > captchaDifficultyWindow {
		stat = &captchaStat{first: now}
		m.stats[key] = stat
	}
	stat.count++

	extra := 0
	if stat.count > 5 {
		extra = 2
	}
	if stat.count > 15 {
		extra = 4
	}

	difficulty := m.difficulty + extra
	if difficulty > m.maxDifficulty {
		difficulty = m.maxDifficulty
	}
	return difficulty
}

func (m *CaptchaManager) pruneLocked(now time.Time) {
	if len(m.used) < 256 && len(m.visuals) < 256 && len(m.stats) < 256 && now.Sub(m.lastPrune) < time.Minute {
		return
	}
	m.lastPrune = now

	for id, expires := range m.used {
		if now.After(expires) {
			delete(m.used, id)
		}
	}
	for id, visual := range m.visuals {
		if now.After(visual.expires) {
			delete(m.visuals, id)
		}
	}
	for ip, stat := range m.stats {
		if now.Sub(stat.first) > captchaDifficultyWindow {
			delete(m.stats, ip)
		}
	}
}

func userAgentHash(userAgent string) string {
	sum := sha256.Sum256([]byte(userAgent))
	return hex.EncodeToString(sum[:])
}

func randomHex(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hasLeadingZeroBits(hash []byte, bits int) bool {
	if bits < 0 || bits > len(hash)*8 {
		return false
	}
	fullBytes := bits / 8
	for i := 0; i < fullBytes; i++ {
		if hash[i] != 0 {
			return false
		}
	}
	remaining := bits % 8
	if remaining == 0 {
		return true
	}
	return hash[fullBytes]>>(8-remaining) == 0
}
