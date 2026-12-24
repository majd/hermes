// Package scinfo verifies signed FairPlay metadata envelopes.
package scinfo

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"math/big"
	"strings"

	"github.com/majd/hermes/internal/pins"
)

func AuthorityPublicKey() *rsa.PublicKey {
	modulus, ok := new(big.Int).SetString(pins.FairPlayCAModulusHex, 16)
	if !ok || modulus.BitLen() != 1024 {
		panic("invalid embedded FairPlay CA public key")
	}
	return &rsa.PublicKey{N: modulus, E: 65537}
}

func verifyFairPlayLeafCertificate(certificate *x509.Certificate, authority *rsa.PublicKey) error {
	if certificate.SignatureAlgorithm != x509.SHA1WithRSA || len(certificate.Signature) != 128 {
		return fmt.Errorf("FairPlay certificate has unsupported authority signature")
	}
	if !validFairPlayIssuer(certificate) {
		return fmt.Errorf("FairPlay certificate has an unexpected authority")
	}
	if !validFairPlaySubject(certificate) {
		return fmt.Errorf("FairPlay certificate has an unexpected subject")
	}
	digest := sha1.Sum(certificate.RawTBSCertificate)
	if err := rsa.VerifyPKCS1v15(authority, crypto.SHA1, digest[:], certificate.Signature); err != nil {
		return fmt.Errorf("verify FairPlay certificate authority signature: %w", err)
	}
	return nil
}

func validFairPlayIssuer(certificate *x509.Certificate) bool {
	issuer := certificate.Issuer
	return issuer.CommonName == "Apple FairPlay Certification Authority" &&
		len(issuer.Organization) == 1 && issuer.Organization[0] == "Apple Inc." &&
		len(issuer.OrganizationalUnit) == 1 && issuer.OrganizationalUnit[0] == "Apple Certification Authority"
}

func validFairPlaySubject(certificate *x509.Certificate) bool {
	subject := certificate.Subject
	commonName := strings.HasPrefix(subject.CommonName, "SINF.") || strings.HasPrefix(subject.CommonName, "AP.")
	return len(subject.Organization) == 1 && subject.Organization[0] == "Apple Inc." &&
		len(subject.OrganizationalUnit) == 1 && subject.OrganizationalUnit[0] == "Apple FairPlay" && commonName && !certificate.IsCA
}

// VerifyEnvelope authenticates a certificate and the signed envelope prefix.
// A nil authority selects the pinned FairPlay certification authority.
func VerifyEnvelope(variant byte, signedPrefix, certificateBytes, signature []byte, authority *rsa.PublicKey) error {
	if authority == nil {
		authority = AuthorityPublicKey()
	}
	if !validAuthority(authority) {
		return fmt.Errorf("invalid FairPlay authority key")
	}
	certificate, err := x509.ParseCertificate(certificateBytes)
	if err != nil {
		return fmt.Errorf("parse FairPlay certificate: %w", err)
	}
	if err := verifyFairPlayLeafCertificate(certificate, authority); err != nil {
		return err
	}
	publicKey, ok := certificate.PublicKey.(*rsa.PublicKey)
	if !ok || !validEnvelopeKey(publicKey, signature) {
		return fmt.Errorf("FairPlay certificate has unsupported RSA key geometry")
	}
	var hash crypto.Hash
	var digest []byte
	switch variant {
	case 1, 3:
		value := sha1.Sum(signedPrefix)
		hash, digest = crypto.SHA1, value[:]
	case 4, 5:
		value := sha256.Sum256(signedPrefix)
		hash, digest = crypto.SHA256, value[:]
	default:
		return fmt.Errorf("FairPlay envelope variant %d is unsupported", variant)
	}
	if err := rsa.VerifyPKCS1v15(publicKey, hash, digest, signature); err != nil {
		return fmt.Errorf("verify FairPlay signed prefix: %w", err)
	}
	return nil
}

func validAuthority(authority *rsa.PublicKey) bool {
	return authority.N != nil && authority.N.Sign() > 0 && authority.E > 1
}

func validEnvelopeKey(key *rsa.PublicKey, signature []byte) bool {
	return key.N != nil && key.N.BitLen() == 1024 && key.E == 65537 && len(signature) == 128
}
