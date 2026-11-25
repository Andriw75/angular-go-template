package auth

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"math"
	mathrand "math/rand"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	captchaVisualWidth  = 260
	captchaVisualHeight = 90
	captchaCodeLength   = 5
	captchaAlphabet     = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

type CaptchaVisual struct {
	Image  string `json:"image"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type CaptchaChallenge struct {
	Enabled    bool          `json:"enabled"`
	Token      string        `json:"token"`
	Challenge  string        `json:"challenge"`
	Difficulty int           `json:"difficulty"`
	ExpiresIn  int           `json:"expires_in"`
	Visual     CaptchaVisual `json:"visual"`
}

// CaptchaService abstrae la emisión y verificación para poder sustituir el
// almacén en memoria por uno compartido sin tocar los handlers.
type CaptchaService interface {
	AllowChallenge(ip string) (bool, time.Duration)
	Challenge(ip, userAgent string) (*CaptchaChallenge, error)
	Verify(token, nonce, answer, userAgent string) error
}

func randomCaptchaCode(length int) (string, error) {
	random := make([]byte, length)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	code := make([]byte, length)
	for i, value := range random {
		code[i] = captchaAlphabet[int(value)%len(captchaAlphabet)]
	}
	return string(code), nil
}

func renderCaptchaPNG(code string) ([]byte, error) {
	rng := mathrand.New(mathrand.NewSource(time.Now().UnixNano()))
	img := image.NewRGBA(image.Rect(0, 0, captchaVisualWidth, captchaVisualHeight))

	top := color.RGBA{
		R: uint8(225 + rng.Intn(25)),
		G: uint8(225 + rng.Intn(25)),
		B: uint8(225 + rng.Intn(25)),
		A: 255,
	}
	bottom := color.RGBA{
		R: uint8(185 + rng.Intn(35)),
		G: uint8(185 + rng.Intn(35)),
		B: uint8(185 + rng.Intn(35)),
		A: 255,
	}
	for y := 0; y < captchaVisualHeight; y++ {
		t := float64(y) / float64(captchaVisualHeight-1)
		c := color.RGBA{
			R: uint8(float64(top.R)*(1-t) + float64(bottom.R)*t),
			G: uint8(float64(top.G)*(1-t) + float64(bottom.G)*t),
			B: uint8(float64(top.B)*(1-t) + float64(bottom.B)*t),
			A: 255,
		}
		for x := 0; x < captchaVisualWidth; x++ {
			img.SetRGBA(x, y, c)
		}
	}

	for i := 0; i < 420; i++ {
		img.SetRGBA(rng.Intn(captchaVisualWidth), rng.Intn(captchaVisualHeight), noisyColor(rng, 90, 220))
	}
	for i := 0; i < 7; i++ {
		drawLine(
			img,
			rng.Intn(captchaVisualWidth), rng.Intn(captchaVisualHeight),
			rng.Intn(captchaVisualWidth), rng.Intn(captchaVisualHeight),
			noisyColor(rng, 60, 190),
		)
	}

	parsed, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
		Size:    34,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}
	defer face.Close()

	x := fixed.I(18)
	for _, ch := range code {
		drawer := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(noisyColor(rng, 20, 110)),
			Face: face,
			Dot: fixed.Point26_6{
				X: x,
				Y: fixed.I(58 + rng.Intn(10) - 5),
			},
		}
		drawer.DrawString(string(ch))
		x += fixed.I(44 + rng.Intn(6))
	}

	distorted := image.NewRGBA(img.Bounds())
	for y := 0; y < captchaVisualHeight; y++ {
		offset := int(4 * math.Sin(float64(y)/9.0))
		for x := 0; x < captchaVisualWidth; x++ {
			srcX := (x + offset + captchaVisualWidth) % captchaVisualWidth
			distorted.SetRGBA(x, y, img.RGBAAt(srcX, y))
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, distorted); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func noisyColor(rng *mathrand.Rand, min, max int) color.RGBA {
	span := max - min + 1
	if span < 1 {
		span = 1
	}
	return color.RGBA{
		R: uint8(min + rng.Intn(span)),
		G: uint8(min + rng.Intn(span)),
		B: uint8(min + rng.Intn(span)),
		A: 255,
	}
}

func drawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx := abs(x1 - x0)
	dy := -abs(y1 - y0)
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		if image.Pt(x0, y0).In(img.Bounds()) {
			img.SetRGBA(x0, y0, c)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
