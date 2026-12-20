package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
)

const pwaManifest = `{
  "id": "/",
  "name": "Claude Bridge",
  "short_name": "Bridge",
  "start_url": "/",
  "scope": "/",
  "display": "standalone",
  "background_color": "#f7f4ee",
  "theme_color": "#c65f32",
  "lang": "ru",
  "icons": [
    {"src": "/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
    {"src": "/icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any"}
  ]
}
`

const pwaCAFileName = "pwa-ca.crt"

func isPublicPWAPath(path string) bool {
	switch path {
	case "/manifest.webmanifest", "/icon-192.png", "/icon-512.png", "/pwa-ca.crt":
		return true
	default:
		return false
	}
}

func handlePWAManifest(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	response.Write([]byte(pwaManifest))
}

func handlePWAIcon192(response http.ResponseWriter, request *http.Request) {
	writePWAIcon(response, request, pwaIcon192)
}

func handlePWAIcon512(response http.ResponseWriter, request *http.Request) {
	writePWAIcon(response, request, pwaIcon512)
}

func writePWAIcon(response http.ResponseWriter, request *http.Request, pngBytes []byte) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", "image/png")
	response.Header().Set("Cache-Control", "public, max-age=86400")
	response.Write(pngBytes)
}

func handlePWACA(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "GET", http.StatusMethodNotAllowed)
		return
	}
	certificatePEM, readErr := os.ReadFile(filepath.Join(bridgeTLSDirectory, pwaCAFileName))
	if readErr != nil {
		http.NotFound(response, request)
		return
	}
	response.Header().Set("Content-Type", "application/x-x509-ca-cert")
	response.Header().Set("Content-Disposition", "attachment; filename=\""+pwaCAFileName+"\"")
	response.Write(certificatePEM)
}

var pwaIcon192 = renderPWAIcon(192)
var pwaIcon512 = renderPWAIcon(512)

func renderPWAIcon(size int) []byte {
	canvas := image.NewRGBA(image.Rect(0, 0, size, size))
	background := color.RGBA{R: 0xc6, G: 0x5f, B: 0x32, A: 255}
	mark := color.RGBA{R: 0xf7, G: 0xf4, B: 0xee, A: 255}
	fillRect(canvas, 0, 0, size, size, background)
	margin := size / 5
	pillarWidth := size / 7
	deckTop := size * 2 / 5
	deckHeight := size / 8
	fillRect(canvas, margin, margin, pillarWidth, size-2*margin, mark)
	fillRect(canvas, size-margin-pillarWidth, margin, pillarWidth, size-2*margin, mark)
	fillRect(canvas, margin, deckTop, size-2*margin, deckHeight, mark)
	var encoded bytes.Buffer
	if encodeErr := png.Encode(&encoded, canvas); encodeErr != nil {
		panic(encodeErr)
	}
	return encoded.Bytes()
}

func fillRect(canvas *image.RGBA, originX int, originY int, width int, height int, fill color.RGBA) {
	for pixelY := originY; pixelY < originY+height; pixelY++ {
		for pixelX := originX; pixelX < originX+width; pixelX++ {
			canvas.SetRGBA(pixelX, pixelY, fill)
		}
	}
}
