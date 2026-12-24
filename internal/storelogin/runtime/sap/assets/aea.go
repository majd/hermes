package assets

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/hpke"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"

	"github.com/majd/hermes/internal/pins"
)

const (
	aeaMagic                    = "AEA1"
	aeaSymmetricProfile         = 1
	aeaMainKeyInfo              = "AEA_AMK"
	aeaRootKeyInfo              = "AEA_RHEK"
	aeaClusterKeyInfo           = "AEA_CK"
	aeaClusterHeaderKeyInfo     = "AEA_CHEK"
	aeaSegmentKeyInfo           = "AEA_SK"
	aeaLZFSECompression         = 'e'
	aeaSHA256Checksum           = 2
	aeaDecodedSegmentCacheCount = 64
	maxAEAAuthDataSize          = 1 << 20
	maxFCSKeySize               = 64 << 10
)

type aeaHeader struct {
	Magic                    [4]byte
	ProfileAndScryptStrength uint32
	AuthDataLength           uint32
}

type aeaMAC [sha256.Size]byte

type encryptedAEARootHeader struct {
	MAC        aeaMAC
	Data       [48]byte
	ClusterMAC aeaMAC
}

type aeaRootHeader struct {
	FileSize           uint64
	EncryptedSize      uint64
	SegmentSize        uint32
	SegmentsPerCluster uint32
	Compression        uint8
	Checksum           uint8
	_                  [22]byte
}

type aeaHeaderKey struct {
	MAC aeaMAC
	Key [32]byte
	IV  [aes.BlockSize]byte
}

type aeaSegmentHeader struct {
	DecompressedSize uint32
	CompressedSize   uint32
	Checksum         [sha256.Size]byte
}

type aeaSegment struct {
	inputOffset      int64
	outputOffset     int64
	compressedSize   uint32
	decompressedSize uint32
	checksum         [sha256.Size]byte
	mac              aeaMAC
	cluster          uint32
	index            uint32
}

type aeaReader struct {
	source      io.ReaderAt
	size        int64
	segmentSize uint32
	mainKey     []byte
	segments    []aeaSegment
	cache       map[int][]byte
	cacheOrder  []int
	cacheMu     sync.Mutex
}

type fcsResponse struct {
	EncRequest string `json:"enc-request"`
	WrappedKey string `json:"wrapped-key"`
}

func newAEAReader(ctx context.Context, client *http.Client, source io.ReaderAt, sourceSize int64) (*aeaReader, error) {
	header, authData, err := readAEAAuthentication(source)
	if err != nil {
		return nil, err
	}
	metadata, err := parseAEAMetadata(authData)
	if err != nil {
		return nil, err
	}
	symmetricKey, err := resolveAEASymmetricKey(ctx, client, metadata)
	if err != nil {
		return nil, err
	}
	mainKey, rootOffset, err := readAEAMainKey(source, header, authData, symmetricKey)
	if err != nil {
		return nil, fmt.Errorf("derive AEA main key: %w", err)
	}
	root, encryptedRoot, err := readAEARoot(source, rootOffset, mainKey, authData, sourceSize)
	if err != nil {
		return nil, err
	}
	reader := &aeaReader{
		source:      source,
		size:        int64(root.FileSize),
		segmentSize: root.SegmentSize,
		mainKey:     mainKey,
		segments:    make([]aeaSegment, (root.FileSize+uint64(root.SegmentSize)-1)/uint64(root.SegmentSize)),
		cache:       make(map[int][]byte, aeaDecodedSegmentCacheCount),
	}
	clusterOffset := rootOffset + int64(binary.Size(encryptedRoot))
	if err := reader.indexClusters(clusterOffset, encryptedRoot.ClusterMAC, root, sourceSize); err != nil {
		return nil, err
	}
	return reader, nil
}

func readAEAAuthentication(source io.ReaderAt) (aeaHeader, []byte, error) {
	var header aeaHeader
	if err := readBinaryAt(source, 0, &header); err != nil {
		return header, nil, fmt.Errorf("read AEA header: %w", err)
	}
	if string(header.Magic[:]) != aeaMagic || header.ProfileAndScryptStrength&0xffffff != aeaSymmetricProfile {
		return header, nil, errors.New("invalid or unsupported AEA header")
	}
	if header.AuthDataLength > maxAEAAuthDataSize {
		return header, nil, fmt.Errorf("AEA authentication data is too large: %d", header.AuthDataLength)
	}
	authData := make([]byte, header.AuthDataLength)
	if _, err := source.ReadAt(authData, int64(binary.Size(header))); err != nil {
		return header, nil, fmt.Errorf("read AEA authentication data: %w", err)
	}
	return header, authData, nil
}

func readAEAMainKey(source io.ReaderAt, header aeaHeader, authData, symmetricKey []byte) ([]byte, int64, error) {
	saltOffset := int64(binary.Size(header)) + int64(len(authData))
	salt := make([]byte, sha256.Size)
	if _, err := source.ReadAt(salt, saltOffset); err != nil {
		return nil, 0, fmt.Errorf("read AEA main salt: %w", err)
	}
	mainKey, err := deriveAEAKey(symmetricKey, salt, binary.LittleEndian.AppendUint32([]byte(aeaMainKeyInfo), header.ProfileAndScryptStrength), len(symmetricKey))
	if err != nil {
		return nil, 0, fmt.Errorf("derive AEA main key: %w", err)
	}
	return mainKey, saltOffset + int64(len(salt)), nil
}

func readAEARoot(source io.ReaderAt, offset int64, mainKey, authData []byte, sourceSize int64) (aeaRootHeader, encryptedAEARootHeader, error) {
	var encrypted encryptedAEARootHeader
	if err := readBinaryAt(source, offset, &encrypted); err != nil {
		return aeaRootHeader{}, encrypted, fmt.Errorf("read encrypted AEA root header: %w", err)
	}
	key, err := deriveAEAHeaderKey(mainKey, []byte(aeaRootKeyInfo))
	if err != nil {
		return aeaRootHeader{}, encrypted, fmt.Errorf("derive AEA root key: %w", err)
	}
	salt := append(append(make([]byte, 0, len(encrypted.ClusterMAC)+len(authData)), encrypted.ClusterMAC[:]...), authData...)
	computed := calculateAEAMAC(key.MAC[:], encrypted.Data[:], salt)
	if !hmac.Equal(encrypted.MAC[:], computed[:]) {
		return aeaRootHeader{}, encrypted, errors.New("AEA root header failed authentication")
	}
	data, err := decryptAEACTR(encrypted.Data[:], key.Key[:], key.IV[:])
	if err != nil {
		return aeaRootHeader{}, encrypted, fmt.Errorf("decrypt AEA root header: %w", err)
	}
	var root aeaRootHeader
	if err := binary.Read(bytes.NewReader(data), binary.LittleEndian, &root); err != nil {
		return root, encrypted, fmt.Errorf("decode AEA root header: %w", err)
	}
	if err := validateAEARoot(root, sourceSize); err != nil {
		return root, encrypted, err
	}
	return root, encrypted, nil
}

func validateAEARoot(root aeaRootHeader, sourceSize int64) error {
	if root.FileSize == 0 || root.FileSize > ^uint64(0)>>1 {
		return fmt.Errorf("invalid AEA output size %d", root.FileSize)
	}
	if root.EncryptedSize != uint64(sourceSize) {
		return fmt.Errorf("AEA encrypted size is %d, expected %d", root.EncryptedSize, sourceSize)
	}
	if root.SegmentSize == 0 || root.SegmentsPerCluster == 0 {
		return errors.New("AEA has an invalid segment layout")
	}
	if root.Compression != aeaLZFSECompression || root.Checksum != aeaSHA256Checksum {
		return fmt.Errorf("unsupported AEA encoding: compression %q, checksum %d", root.Compression, root.Checksum)
	}
	return nil
}

func parseAEAMetadata(data []byte) (map[string][]byte, error) {
	metadata := make(map[string][]byte)
	reader := bytes.NewReader(data)
	for reader.Len() != 0 {
		var length uint32
		if err := binary.Read(reader, binary.LittleEndian, &length); err != nil {
			return nil, fmt.Errorf("read AEA metadata length: %w", err)
		}
		if length < 5 || uint64(length-4) > uint64(reader.Len()) {
			return nil, fmt.Errorf("invalid AEA metadata record length %d", length)
		}
		record := make([]byte, length-4)
		if _, err := io.ReadFull(reader, record); err != nil {
			return nil, fmt.Errorf("read AEA metadata record: %w", err)
		}
		key, value, ok := bytes.Cut(record, []byte{0})
		if !ok || len(key) == 0 {
			return nil, errors.New("invalid AEA metadata record")
		}
		metadata[string(key)] = value
	}
	return metadata, nil
}

// resolveAEASymmetricKey downloads the Apple-published FCS P-256 private key
// identified by the AEA metadata. That key is the HPKE recipient key for this
// image's wrapped symmetric key; the unwrapped key is then used to derive the
// AES and HMAC keys that decrypt and authenticate the AEA headers and segments.
// It is restore-image key material, not a user credential.
func resolveAEASymmetricKey(ctx context.Context, client *http.Client, metadata map[string][]byte) ([]byte, error) {
	keyURLData, ok := metadata["com.apple.wkms.fcs-key-url"]
	if !ok {
		return nil, errors.New("AEA metadata does not contain an FCS key URL")
	}
	keyURL, err := url.Parse(string(keyURLData))
	if err != nil || keyURL.Scheme != "https" || keyURL.Hostname() != pins.WKMSPublicDomain {
		return nil, fmt.Errorf("invalid Apple FCS key URL %q", keyURLData)
	}
	privateKey, err := downloadFCSPrivateKey(ctx, client, keyURL.String())
	if err != nil {
		return nil, err
	}
	responseData, ok := metadata["com.apple.wkms.fcs-response"]
	if !ok {
		return nil, errors.New("AEA metadata does not contain an FCS response")
	}
	return unwrapFCSKey(privateKey, responseData)
}

func downloadFCSPrivateKey(ctx context.Context, client *http.Client, endpoint string) (*ecdsa.PrivateKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create Apple FCS key request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download Apple FCS key: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download Apple FCS key: server returned %s", response.Status)
	}
	pemData, err := io.ReadAll(io.LimitReader(response.Body, maxFCSKeySize+1))
	if err != nil || len(pemData) > maxFCSKeySize {
		return nil, errors.New("invalid Apple FCS key response")
	}
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("apple FCS key response is not PEM encoded")
	}
	value, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse Apple FCS private key: %w", err)
	}
	privateKey, ok := value.(*ecdsa.PrivateKey)
	if !ok || privateKey.Curve != elliptic.P256() {
		return nil, errors.New("apple FCS key is not a P-256 private key")
	}
	return privateKey, nil
}

func unwrapFCSKey(privateKey *ecdsa.PrivateKey, responseData []byte) ([]byte, error) {
	var wrapped fcsResponse
	if err := json.Unmarshal(responseData, &wrapped); err != nil {
		return nil, fmt.Errorf("parse AEA FCS response: %w", err)
	}
	encapsulation, err := base64.StdEncoding.DecodeString(wrapped.EncRequest)
	if err != nil {
		return nil, fmt.Errorf("decode AEA FCS encapsulation: %w", err)
	}
	wrappedKey, err := base64.StdEncoding.DecodeString(wrapped.WrappedKey)
	if err != nil {
		return nil, fmt.Errorf("decode AEA wrapped key: %w", err)
	}
	kem := hpke.DHKEM(ecdh.P256())
	ecdhPrivateKey, err := privateKey.ECDH()
	if err != nil {
		return nil, fmt.Errorf("convert AEA FCS private key: %w", err)
	}
	hpkePrivateKey, err := kem.NewPrivateKey(ecdhPrivateKey.Bytes())
	if err != nil {
		return nil, fmt.Errorf("load AEA FCS private key: %w", err)
	}
	recipient, err := hpke.NewRecipient(encapsulation, hpkePrivateKey, hpke.HKDFSHA256(), hpke.AES256GCM(), nil)
	if err != nil {
		return nil, fmt.Errorf("initialize AEA FCS recipient: %w", err)
	}
	symmetricKey, err := recipient.Open(nil, wrappedKey)
	if err != nil {
		return nil, fmt.Errorf("unwrap AEA symmetric key: %w", err)
	}
	return symmetricKey, nil
}
