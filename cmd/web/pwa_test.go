package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPWAManifestIconsAndPublicAccess(testingT *testing.T) {
	var manifest map[string]any
	if unmarshalErr := json.Unmarshal([]byte(pwaManifest), &manifest); unmarshalErr != nil {
		testingT.Fatal(unmarshalErr)
	}
	if manifest["display"] != "standalone" || manifest["start_url"] != "/" || manifest["name"] != "Claude Bridge" {
		testingT.Fatalf("manifest is not an installable app: %#v", manifest)
	}
	assertIconSize(testingT, pwaIcon192, 192)
	assertIconSize(testingT, pwaIcon512, 512)
	if !strings.Contains(pageHTML, `rel="manifest" href="/manifest.webmanifest"`) {
		testingT.Fatal("page does not link the manifest")
	}

	certificateDirectory := testingT.TempDir()
	previousDirectory := bridgeTLSDirectory
	bridgeTLSDirectory = certificateDirectory
	testingT.Cleanup(func() { bridgeTLSDirectory = previousDirectory })
	if _, certificateErr := ensureBridgeCertificate(certificateDirectory, []string{"127.0.0.1", "localhost"}); certificateErr != nil {
		testingT.Fatal(certificateErr)
	}

	server := httptest.NewServer(buildMux())
	defer server.Close()
	for _, publicPath := range []string{"/manifest.webmanifest", "/icon-192.png", "/icon-512.png", "/pwa-ca.crt"} {
		response, requestErr := http.Get(server.URL + publicPath)
		if requestErr != nil {
			testingT.Fatal(requestErr)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK || len(body) == 0 {
			testingT.Fatalf("%s without key: status %d, %d bytes", publicPath, response.StatusCode, len(body))
		}
	}
	forbidden, requestErr := http.Get(server.URL + "/api/sessions")
	if requestErr != nil {
		testingT.Fatal(requestErr)
	}
	forbidden.Body.Close()
	if forbidden.StatusCode != http.StatusForbidden {
		testingT.Fatalf("api without key must stay forbidden, got %d", forbidden.StatusCode)
	}
	caPEM, readErr := os.ReadFile(certificateDirectory + "/" + pwaCAFileName)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	caCertificate, _, parseErr := parseCA(caPEM, mustRead(testingT, certificateDirectory+"/"+pwaCAKeyFileName))
	if parseErr != nil {
		testingT.Fatal(parseErr)
	}
	if len(caCertificate.PermittedDNSDomains) == 0 || len(caCertificate.PermittedIPRanges) == 0 {
		testingT.Fatal("LAN CA must not be trusted for arbitrary names")
	}
}

func TestDetectedListenerServesHTTPAndTrustedHTTPS(testingT *testing.T) {
	certificateDirectory := testingT.TempDir()
	certificate, certificateErr := ensureBridgeCertificate(certificateDirectory, []string{"127.0.0.1"})
	if certificateErr != nil {
		testingT.Fatal(certificateErr)
	}
	caPEM, readErr := os.ReadFile(certificateDirectory + "/" + pwaCAFileName)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		testingT.Fatal("CA was not added")
	}
	rawListener, rawErr := net.Listen("tcp", "127.0.0.1:0")
	if rawErr != nil {
		testingT.Fatal(rawErr)
	}
	listener := protocolListener{
		Listener:  rawListener,
		tlsConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12},
	}
	defer listener.Close()
	server := &http.Server{Handler: http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Write([]byte("bridge-ok"))
	})}
	go server.Serve(listener)

	httpResponse, httpErr := http.Get("http://" + listener.Addr().String() + "/")
	if httpErr != nil {
		testingT.Fatal(httpErr)
	}
	httpBody, _ := io.ReadAll(httpResponse.Body)
	httpResponse.Body.Close()
	if string(httpBody) != "bridge-ok" {
		testingT.Fatalf("http on the shared port failed: %q", httpBody)
	}
	httpsClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	httpsResponse, httpsErr := httpsClient.Get("https://" + listener.Addr().String() + "/")
	if httpsErr != nil {
		testingT.Fatal(httpsErr)
	}
	httpsBody, _ := io.ReadAll(httpsResponse.Body)
	httpsResponse.Body.Close()
	if string(httpsBody) != "bridge-ok" {
		testingT.Fatalf("https on the shared port failed: %q", httpsBody)
	}
}

func mustRead(testingT *testing.T, path string) []byte {
	testingT.Helper()
	content, readErr := os.ReadFile(path)
	if readErr != nil {
		testingT.Fatal(readErr)
	}
	return content
}

func assertIconSize(testingT *testing.T, pngBytes []byte, size int) {
	testingT.Helper()
	config, decodeErr := png.DecodeConfig(strings.NewReader(string(pngBytes)))
	if decodeErr != nil {
		testingT.Fatal(decodeErr)
	}
	if config.Width != size || config.Height != size {
		testingT.Fatalf("icon size %dx%d, want %d", config.Width, config.Height, size)
	}
}
