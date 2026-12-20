package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const pwaCAKeyFileName = "pwa-ca.key"
const pwaServerCertFileName = "pwa-server.crt"
const pwaServerKeyFileName = "pwa-server.key"

// bridgeTLSDirectory — каталог CA и серверного сертификата. В бою это logDir;
// тесты подменяют временным каталогом.
var bridgeTLSDirectory = logDir

func serveBridge(address string) error {
	listener, listenErr := listenBridge(address)
	if listenErr != nil {
		return listenErr
	}
	server := &http.Server{Handler: buildMux(), ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(listener)
}

func listenBridge(address string) (net.Listener, error) {
	rawListener, listenErr := net.Listen("tcp", address)
	if listenErr != nil {
		return nil, listenErr
	}
	tlsConfig, tlsErr := bridgeTLSConfig(bridgeTLSDirectory)
	if tlsErr != nil {
		fmt.Fprintln(os.Stderr, "bridge web: https disabled: "+tlsErr.Error())
		return rawListener, nil
	}
	fmt.Println("bridge web: https on the same port; install CA from /pwa-ca.crt")
	return protocolListener{Listener: rawListener, tlsConfig: tlsConfig}, nil
}

// protocolListener отличает TLS от HTTP по первому байту, чтобы старые
// http-ссылки и новая установка PWA жили на одном порту без нового правила
// брандмауэра.
type protocolListener struct {
	net.Listener
	tlsConfig *tls.Config
}

func (listener protocolListener) Accept() (net.Conn, error) {
	for {
		connection, acceptErr := listener.Listener.Accept()
		if acceptErr != nil {
			return nil, acceptErr
		}
		detected, detectErr := detectProtocol(connection, listener.tlsConfig)
		if detectErr != nil {
			connection.Close()
			continue
		}
		return detected, nil
	}
}

type peekedConn struct {
	net.Conn
	reader io.Reader
}

func (connection peekedConn) Read(buffer []byte) (int, error) {
	return connection.reader.Read(buffer)
}

func detectProtocol(connection net.Conn, tlsConfig *tls.Config) (net.Conn, error) {
	if deadlineErr := connection.SetReadDeadline(time.Now().Add(5 * time.Second)); deadlineErr != nil {
		return nil, deadlineErr
	}
	peeked := bufio.NewReader(connection)
	firstByte, peekErr := peeked.Peek(1)
	if clearErr := connection.SetReadDeadline(time.Time{}); clearErr != nil {
		return nil, clearErr
	}
	if peekErr != nil {
		return nil, peekErr
	}
	wrapped := peekedConn{Conn: connection, reader: peeked}
	if firstByte[0] == 0x16 && tlsConfig != nil {
		return tls.Server(wrapped, tlsConfig), nil
	}
	return wrapped, nil
}

func bridgeTLSConfig(directory string) (*tls.Config, error) {
	certificate, loadErr := ensureBridgeCertificate(directory, localCertificateNames())
	if loadErr != nil {
		return nil, loadErr
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func localCertificateNames() []string {
	names := []string{"localhost", "127.0.0.1"}
	hostname, hostnameErr := os.Hostname()
	if hostnameErr == nil && hostname != "" {
		names = append(names, hostname)
	}
	addresses, addressErr := net.InterfaceAddrs()
	if addressErr != nil {
		return names
	}
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok || network.IP == nil {
			continue
		}
		names = append(names, network.IP.String())
	}
	return names
}

func ensureBridgeCertificate(directory string, names []string) (tls.Certificate, error) {
	if mkdirErr := os.MkdirAll(directory, 0o750); mkdirErr != nil {
		return tls.Certificate{}, mkdirErr
	}
	caCertificate, caKey, caErr := loadOrCreateCA(directory)
	if caErr != nil {
		return tls.Certificate{}, caErr
	}
	names = namesAllowedByCA(caCertificate, names)
	serverCertPath := filepath.Join(directory, pwaServerCertFileName)
	serverKeyPath := filepath.Join(directory, pwaServerKeyFileName)
	if existing, readErr := tls.LoadX509KeyPair(serverCertPath, serverKeyPath); readErr == nil && certificateCovers(existing, names) {
		return existing, nil
	}
	serverKey, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if keyErr != nil {
		return tls.Certificate{}, keyErr
	}
	serverTemplate := serverCertificateTemplate(names)
	signed, signErr := x509.CreateCertificate(rand.Reader, serverTemplate, caCertificate, &serverKey.PublicKey, caKey)
	if signErr != nil {
		return tls.Certificate{}, signErr
	}
	if writeErr := replacePEM(serverCertPath, "CERTIFICATE", signed, 0o644); writeErr != nil {
		return tls.Certificate{}, writeErr
	}
	serverKeyDER, marshalErr := x509.MarshalECPrivateKey(serverKey)
	if marshalErr != nil {
		return tls.Certificate{}, marshalErr
	}
	if writeErr := replacePEM(serverKeyPath, "EC PRIVATE KEY", serverKeyDER, 0o600); writeErr != nil {
		return tls.Certificate{}, writeErr
	}
	return tls.LoadX509KeyPair(serverCertPath, serverKeyPath)
}

func loadOrCreateCA(directory string) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certPath := filepath.Join(directory, pwaCAFileName)
	keyPath := filepath.Join(directory, pwaCAKeyFileName)
	certPEM, certReadErr := os.ReadFile(certPath)
	keyPEM, keyReadErr := os.ReadFile(keyPath)
	if certReadErr == nil && keyReadErr == nil {
		return parseCA(certPEM, keyPEM)
	}
	caKey, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if keyErr != nil {
		return nil, nil, keyErr
	}
	serial, serialErr := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if serialErr != nil {
		return nil, nil, serialErr
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Claude Bridge LAN"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		PermittedDNSDomains:   permittedDNSNames(),
		PermittedIPRanges:     permittedIPRanges(),
	}
	signed, signErr := x509.CreateCertificate(rand.Reader, template, template, &caKey.PublicKey, caKey)
	if signErr != nil {
		return nil, nil, signErr
	}
	if writeErr := replacePEM(certPath, "CERTIFICATE", signed, 0o644); writeErr != nil {
		return nil, nil, writeErr
	}
	keyDER, marshalErr := x509.MarshalECPrivateKey(caKey)
	if marshalErr != nil {
		return nil, nil, marshalErr
	}
	if writeErr := replacePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600); writeErr != nil {
		return nil, nil, writeErr
	}
	parsed, parseErr := x509.ParseCertificate(signed)
	if parseErr != nil {
		return nil, nil, parseErr
	}
	return parsed, caKey, nil
}

func namesAllowedByCA(caCertificate *x509.Certificate, names []string) []string {
	allowed := []string{}
	for _, name := range names {
		if parsedAddress := net.ParseIP(name); parsedAddress != nil {
			if ipAllowed(caCertificate.PermittedIPRanges, parsedAddress) {
				allowed = append(allowed, name)
			}
			continue
		}
		if dnsAllowed(caCertificate.PermittedDNSDomains, name) {
			allowed = append(allowed, name)
		}
	}
	if len(allowed) == 0 {
		return []string{"localhost"}
	}
	return allowed
}

func ipAllowed(ranges []*net.IPNet, parsedAddress net.IP) bool {
	for _, allowedRange := range ranges {
		if allowedRange.Contains(parsedAddress) {
			return true
		}
	}
	return false
}

func dnsAllowed(allowedNames []string, name string) bool {
	for _, allowedName := range allowedNames {
		if strings.EqualFold(allowedName, name) || strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(allowedName)) {
			return true
		}
	}
	return false
}

func permittedDNSNames() []string {
	names := []string{"localhost"}
	hostname, hostnameErr := os.Hostname()
	if hostnameErr == nil && hostname != "" && hostname != "localhost" {
		names = append(names, hostname)
	}
	return names
}

func permittedIPRanges() []*net.IPNet {
	ranges := []*net.IPNet{
		{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(32, 32)},
		{IP: net.ParseIP("::1"), Mask: net.CIDRMask(128, 128)},
	}
	addresses, addressErr := net.InterfaceAddrs()
	if addressErr != nil {
		return ranges
	}
	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if !ok || network.IP == nil || network.IP.IsLoopback() {
			continue
		}
		ranges = append(ranges, network)
	}
	return ranges
}

func parseCA(certPEM []byte, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certBlock, _ := pem.Decode(certPEM)
	keyBlock, _ := pem.Decode(keyPEM)
	if certBlock == nil || keyBlock == nil {
		return nil, nil, fmt.Errorf("bridge CA pem is empty")
	}
	certificate, parseErr := x509.ParseCertificate(certBlock.Bytes)
	if parseErr != nil {
		return nil, nil, parseErr
	}
	privateKey, keyErr := x509.ParseECPrivateKey(keyBlock.Bytes)
	if keyErr != nil {
		return nil, nil, keyErr
	}
	return certificate, privateKey, nil
}

func serverCertificateTemplate(names []string) *x509.Certificate {
	serial, serialErr := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if serialErr != nil {
		serial = big.NewInt(time.Now().UnixNano())
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Claude Bridge"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(2, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, name := range names {
		if parsedAddress := net.ParseIP(name); parsedAddress != nil {
			template.IPAddresses = append(template.IPAddresses, parsedAddress)
			continue
		}
		if name != "" {
			template.DNSNames = append(template.DNSNames, name)
		}
	}
	if len(template.DNSNames) == 0 && len(template.IPAddresses) == 0 {
		template.DNSNames = []string{"localhost"}
	}
	return template
}

func certificateCovers(certificate tls.Certificate, names []string) bool {
	if len(certificate.Certificate) == 0 {
		return false
	}
	parsed, parseErr := x509.ParseCertificate(certificate.Certificate[0])
	if parseErr != nil {
		return false
	}
	for _, name := range names {
		if parsedAddress := net.ParseIP(name); parsedAddress != nil {
			if !ipCovered(parsed.IPAddresses, parsedAddress) {
				return false
			}
			continue
		}
		if !dnsCovered(parsed.DNSNames, name) {
			return false
		}
	}
	return true
}

func ipCovered(covered []net.IP, wanted net.IP) bool {
	for _, candidate := range covered {
		if candidate.Equal(wanted) {
			return true
		}
	}
	return false
}

func dnsCovered(covered []string, wanted string) bool {
	for _, candidate := range covered {
		if candidate == wanted {
			return true
		}
	}
	return false
}

func replacePEM(path string, blockType string, der []byte, mode os.FileMode) error {
	encoded := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	temporary := path + ".new"
	if writeErr := os.WriteFile(temporary, encoded, mode); writeErr != nil {
		return writeErr
	}
	if renameErr := os.Rename(temporary, path); renameErr != nil {
		_ = os.Remove(path)
		if retryErr := os.Rename(temporary, path); retryErr != nil {
			_ = os.Remove(temporary)
			return retryErr
		}
	}
	return nil
}
