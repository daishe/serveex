// Copyright 2026 Marek Dalewski
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package server

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"time"

	configv1 "github.com/daishe/serveex/api/serveex/config/v1"
	"github.com/daishe/serveex/internal/logging"
)

func newTLSConfig(conf *configv1.Config) (*tls.Config, error) {
	switch {
	case conf.GetAllowInsecure():
		return nil, nil
	case conf.GetCheckForwardedProtoHeader():
		return nil, nil
	case conf.GetTls().GetSelfSigned() != nil:
		cert, certPEM, keyPEM, err := selfSignedTLSCert(conf.GetTls().GetSelfSigned())
		if err != nil {
			return nil, err
		}
		logging.Info(context.Background(), "generated server self-signed TLS certificate", tlsCertAttrs(conf.GetTls(), certPEM, keyPEM)...)
		return &tls.Config{Certificates: []tls.Certificate{cert}}, nil
	case conf.GetTls().GetExternal() != nil:
		cert, certPEM, keyPEM, err := readTLSCert(conf.GetTls().GetExternal())
		if err != nil {
			return nil, err
		}
		logging.Info(context.Background(), "loaded server TLS certificate", tlsCertAttrs(conf.GetTls(), certPEM, keyPEM)...)
		return &tls.Config{Certificates: []tls.Certificate{cert}}, nil
	}
	return nil, errors.New("no TLS nor insecure serving configured")
}

func tlsCertAttrs(conf *configv1.Tls, certPEM, keyPEM []byte) []slog.Attr {
	attrs := []slog.Attr(nil)
	if conf.GetLogCert() {
		attrs = append(attrs, slog.String("certificate", string(certPEM)))
	}
	if conf.GetLogKey() {
		attrs = append(attrs, slog.String("privateKey", string(keyPEM)))
	}
	return attrs
}

func readTLSCert(conf *configv1.TlsFiles) (tls.Certificate, []byte, []byte, error) {
	var certPEM []byte
	switch {
	case conf.GetCert() != "":
		certPEM = ensurePEMCert([]byte(conf.GetCert()))
	case conf.GetCertFile() != "":
		b, err := os.ReadFile(conf.GetCertFile())
		if err != nil {
			return tls.Certificate{}, nil, nil, fmt.Errorf("reading TLS certificate file: %w", err)
		}
		certPEM = b
	default:
		return tls.Certificate{}, nil, nil, errors.New("TLS certificate or path to a file containing it needs to be specified")
	}

	var keyPEM []byte
	switch {
	case conf.GetKey() != "":
		keyPEM = ensurePEMKey([]byte(conf.GetKey()))
	case conf.GetKeyFile() != "":
		b, err := os.ReadFile(conf.GetKeyFile())
		if err != nil {
			return tls.Certificate{}, nil, nil, fmt.Errorf("reading private TLS key file: %w", err)
		}
		keyPEM = b
	default:
		return tls.Certificate{}, nil, nil, errors.New("private TLS key or path to a file containing it needs to be specified")
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, nil, nil, fmt.Errorf("invalid TLC certificate data: %w", err)
	}
	return cert, certPEM, keyPEM, nil
}

func ensurePEMCert(b []byte) []byte {
	if der, err := base64.StdEncoding.AppendDecode(nil, b); err == nil {
		// Assume base64 encoded DER data.
		return certDERToPEM(der)
	}
	// Assume data is already PEM encoded.
	return b
}

func ensurePEMKey(b []byte) []byte {
	if der, err := base64.StdEncoding.AppendDecode(nil, b); err == nil {
		// Assume base64 encoded DER data. Try to parse private key to determine its kind.
		if _, err := x509.ParsePKCS1PrivateKey(der); err == nil {
			return pkcs1PrivateKeyDERToPEM(der)
		} else if _, err := x509.ParseECPrivateKey(der); err == nil {
			return ecPrivateKeyDERToPEM(der)
		} else if _, err := x509.ParsePKCS8PrivateKey(der); err == nil {
			return pkcs8PrivateKeyDERToPEM(der)
		}
	}
	// Assume data is already PEM encoded.
	return b
}

func selfSignedTLSCert(conf *configv1.TlsSelfSigned) (tls.Certificate, []byte, []byte, error) {
	pubKey, privKey, keyPEM, err := genPrivateKey(conf)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	template := x509.Certificate{}
	template.SerialNumber, err = rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}

	lifetime := conf.GetLifetime().AsDuration()
	if lifetime == 0 {
		lifetime = 6 * 24 * time.Hour // 6 days
	}
	template.NotBefore = time.Now()
	template.NotAfter = template.NotBefore.Add(lifetime)

	subject := conf.GetSubject()
	if subject == "" {
		subject = "Unknown"
	}
	template.Subject = pkix.Name{
		CommonName: subject,
	}
	template.Issuer = pkix.Name{
		CommonName: subject,
	}

	template.KeyUsage = x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth,
	}

	template.DNSNames = append(template.DNSNames, conf.GetDnsName()...)
	for _, s := range conf.GetIpAddress() {
		ip := net.ParseIP(s)
		if ip == nil {
			return tls.Certificate{}, nil, nil, fmt.Errorf("invalid IP provided %q", s)
		}
		template.IPAddresses = append(template.IPAddresses, ip)
	}

	certLeaf, certPEM, certDER, err := selfSignedX509Cert(&template, pubKey, privKey)
	if err != nil {
		return tls.Certificate{}, nil, nil, err
	}
	cert := tls.Certificate{
		Certificate: [][]byte{certDER},
		Leaf:        certLeaf,
		PrivateKey:  privKey,
	}
	return cert, certPEM, keyPEM, nil
}

func selfSignedX509Cert(template *x509.Certificate, pub crypto.PublicKey, priv crypto.PrivateKey) (*x509.Certificate, []byte, []byte, error) {
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, pub, priv)
	if err != nil {
		return nil, nil, nil, err
	}
	leaf, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, nil, nil, err
	}
	return leaf, certDERToPEM(certDER), certDER, nil
}

func genPrivateKey(conf *configv1.TlsSelfSigned) (crypto.PublicKey, crypto.PrivateKey, []byte, error) {
	switch conf.WhichKeyType() {
	case configv1.TlsSelfSigned_Rsa_case:
		size := int(conf.GetRsa().GetKeySize())
		if size <= 0 {
			size = 4096
		}
		return genPrivateKeyRSA(size)

	case configv1.TlsSelfSigned_Ecdsa_case:
		var curve elliptic.Curve
		switch conf.GetEcdsa().GetCurve() {
		case configv1.TlsEcdsaKeyCurve_TLS_ECDSA_KEY_CURVE_P256:
			curve = elliptic.P256()
		case configv1.TlsEcdsaKeyCurve_TLS_ECDSA_KEY_CURVE_P384, configv1.TlsEcdsaKeyCurve_TLS_ECDSA_KEY_CURVE_UNSPECIFIED:
			curve = elliptic.P384()
		case configv1.TlsEcdsaKeyCurve_TLS_ECDSA_KEY_CURVE_P521:
			curve = elliptic.P521()
		default:
			return nil, nil, nil, errors.New("unknown ECDSA curve")
		}
		return genPrivateKeyECDSA(curve)

	case configv1.TlsSelfSigned_Ed25519_case:
		return genPrivateKeyED25519()

	case configv1.TlsSelfSigned_KeyType_not_set_case:
		// Use default.
	}

	return genPrivateKeyRSA(4096)
}

func genPrivateKeyRSA(size int) (crypto.PublicKey, crypto.PrivateKey, []byte, error) {
	key, err := rsa.GenerateKey(rand.Reader, size)
	if err != nil {
		return nil, nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	pem := pkcs8PrivateKeyDERToPEM(der)
	return &key.PublicKey, key, pem, nil
}

func genPrivateKeyECDSA(curve elliptic.Curve) (crypto.PublicKey, crypto.PrivateKey, []byte, error) {
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, nil, err
	}
	pem := pkcs8PrivateKeyDERToPEM(der)
	return &key.PublicKey, key, pem, nil
}

func genPrivateKeyED25519() (crypto.PublicKey, crypto.PrivateKey, []byte, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, nil, nil, err
	}
	pem := pkcs8PrivateKeyDERToPEM(der)
	return pub, priv, pem, nil
}

func certDERToPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: der,
	})
}

func pkcs1PrivateKeyDERToPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: der,
	})
}

func ecPrivateKeyDERToPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{
		Type:  "EC PRIVATE KEY",
		Bytes: der,
	})
}

func pkcs8PrivateKeyDERToPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: der,
	})
}
