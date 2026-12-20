package main

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
)

// accessKeyPath = logDir + "/web.key" — лежит рядом с картой сессий.
const accessKeyPath = logDir + "/web.key"
const accessCookie = "bridge_key"

func accessKey() string {
	raw, err := os.ReadFile(accessKeyPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func keyMatches(presented string) bool {
	expected := accessKey()
	if expected == "" || presented == "" {
		return false
	}
	if len(presented) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(expected)) == 1
}

func requireAccessKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && isPublicPWAPath(request.URL.Path) {
			next.ServeHTTP(response, request)
			return
		}
		if queryKey := request.URL.Query().Get("key"); keyMatches(queryKey) {
			http.SetCookie(response, &http.Cookie{
				Name:     accessCookie,
				Value:    queryKey,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				Secure:   request.TLS != nil,
				MaxAge:   30 * 24 * 3600,
			})
			next.ServeHTTP(response, request)
			return
		}
		if cookie, err := request.Cookie(accessCookie); err == nil && keyMatches(cookie.Value) {
			next.ServeHTTP(response, request)
			return
		}
		http.Error(response, "forbidden", http.StatusForbidden)
	})
}
