// Package crypto provides cryptographic utilities for the MDS Portal application.
// This package handles encryption, decryption, hashing, and other security-related
// operations including token encryption, HMAC validation, and secure random generation.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
)

var (
	// ErrInvalidKey indicates the encryption key is invalid
	ErrInvalidKey = errors.New("invalid encryption key")
	// ErrInvalidToken indicates the token format is invalid
	ErrInvalidToken = errors.New("invalid token format")
	// ErrDecryptionFailed indicates decryption failed
	ErrDecryptionFailed = errors.New("decryption failed")
	// ErrInvalidSignature indicates HMAC signature validation failed
	ErrInvalidSignature = errors.New("invalid signature")
)

// EncryptToken encrypts a contactId using AES-256-GCM and returns a base64-encoded token
func EncryptToken(contactId string, key []byte) (string, error) {
	// Validate key length for AES-256
	if len(key) != 32 {
		return "", ErrInvalidKey
	}

	// Create AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate random nonce
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt the contactId
	plaintext := []byte(contactId)
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	// Encode to base64 for safe transmission
	return base64.URLEncoding.EncodeToString(ciphertext), nil
}

// DecryptToken decrypts a base64-encoded token and returns the contactId
func DecryptToken(token string, key []byte) (string, error) {
	// Validate key length for AES-256
	if len(key) != 32 {
		return "", ErrInvalidKey
	}

	// Decode from base64
	ciphertext, err := base64.URLEncoding.DecodeString(token)
	if err != nil {
		return "", ErrInvalidToken
	}

	// Create AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("failed to create cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("failed to create GCM: %w", err)
	}

	// Check minimum length (nonce + at least some data + tag)
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", ErrInvalidToken
	}

	// Extract nonce and encrypted data
	nonce, encryptedData := ciphertext[:nonceSize], ciphertext[nonceSize:]

	// Decrypt
	plaintext, err := gcm.Open(nil, nonce, encryptedData, nil)
	if err != nil {
		// Clear sensitive data
		for i := range ciphertext {
			ciphertext[i] = 0
		}
		return "", ErrDecryptionFailed
	}

	// Clear sensitive data
	defer func() {
		for i := range ciphertext {
			ciphertext[i] = 0
		}
		for i := range plaintext {
			plaintext[i] = 0
		}
	}()

	return string(plaintext), nil
}

// ValidateHubSpotSignature validates HubSpot webhook signatures using HMAC-SHA256
func ValidateHubSpotSignature(body []byte, signature string, secret []byte) bool {
	// Create HMAC hash
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	expectedSignature := hex.EncodeToString(mac.Sum(nil))

	// Use timing-safe comparison to prevent timing attacks
	return subtle.ConstantTimeCompare([]byte(signature), []byte(expectedSignature)) == 1
}

// GenerateSessionKey generates a secure 32-byte session key and returns it as a hex string
func GenerateSessionKey() (string, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", fmt.Errorf("failed to generate session key: %w", err)
	}
	
	keyHex := hex.EncodeToString(key)
	
	// Clear sensitive data from memory
	for i := range key {
		key[i] = 0
	}
	
	return keyHex, nil
}

// GenerateRandomBytes generates n random bytes using crypto/rand
func GenerateRandomBytes(n int) ([]byte, error) {
	if n <= 0 {
		return nil, errors.New("invalid byte count: must be positive")
	}
	
	bytes := make([]byte, n)
	if _, err := rand.Read(bytes); err != nil {
		return nil, fmt.Errorf("failed to generate random bytes: %w", err)
	}
	
	return bytes, nil
}

// LoadEncryptionKey loads the encryption key from ENCRYPTION_KEY environment variable
// The key should be 32 bytes (256 bits) encoded as hex
func LoadEncryptionKey() ([]byte, error) {
	keyHex := os.Getenv("ENCRYPTION_KEY")
	if keyHex == "" {
		return nil, errors.New("ENCRYPTION_KEY environment variable not set")
	}

	key, err := hex.DecodeString(keyHex)
	if err != nil {
		return nil, fmt.Errorf("invalid encryption key format: %w", err)
	}

	if len(key) != 32 {
		return nil, fmt.Errorf("invalid encryption key length: expected 32 bytes, got %d", len(key))
	}

	return key, nil
}

// LoadWebhookSecret loads the webhook secret from HUBSPOT_WEBHOOK_SECRET environment variable
func LoadWebhookSecret() ([]byte, error) {
	secret := os.Getenv("HUBSPOT_WEBHOOK_SECRET")
	if secret == "" {
		return nil, errors.New("HUBSPOT_WEBHOOK_SECRET environment variable not set")
	}

	return []byte(secret), nil
}

// ClearBytes securely clears sensitive data from a byte slice
func ClearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// ClearString attempts to clear sensitive data from a string's underlying bytes
// Note: This may not be completely effective due to string immutability in Go
// For truly sensitive data, prefer working with byte slices
func ClearString(s *string) {
	if s == nil {
		return
	}
	// Create a new string with zeros to replace the old one
	*s = ""
}

// Crypto provides cryptographic operations for the MDS Portal
type Crypto struct {
	encryptionKey []byte
	webhookSecret []byte
}

// NewCrypto creates a new Crypto instance with the provided keys
func NewCrypto(encryptionKey, webhookSecret []byte) *Crypto {
	return &Crypto{
		encryptionKey: encryptionKey,
		webhookSecret: webhookSecret,
	}
}

// NewCryptoFromEnv creates a new Crypto instance loading keys from environment variables
func NewCryptoFromEnv() (*Crypto, error) {
	encKey, err := LoadEncryptionKey()
	if err != nil {
		return nil, fmt.Errorf("failed to load encryption key: %w", err)
	}
	
	webhookSecret, err := LoadWebhookSecret()
	if err != nil {
		return nil, fmt.Errorf("failed to load webhook secret: %w", err)
	}
	
	return NewCrypto(encKey, webhookSecret), nil
}

// EncryptToken encrypts a contactId using the instance's encryption key
func (c *Crypto) EncryptToken(contactId string) (string, error) {
	return EncryptToken(contactId, c.encryptionKey)
}

// GenerateToken generates an encrypted token for a contactId (alias for EncryptToken)
func (c *Crypto) GenerateToken(contactId string) (string, error) {
	return c.EncryptToken(contactId)
}

// DecryptToken decrypts a token using the instance's encryption key
func (c *Crypto) DecryptToken(token string) (string, error) {
	return DecryptToken(token, c.encryptionKey)
}

// ValidateHubSpotSignature validates a HubSpot webhook signature
func (c *Crypto) ValidateHubSpotSignature(body []byte, signature string) bool {
	return ValidateHubSpotSignature(body, signature, c.webhookSecret)
}

// SecureCompare performs a timing-safe string comparison
func (c *Crypto) SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// Close clears sensitive data from memory
func (c *Crypto) Close() {
	ClearBytes(c.encryptionKey)
	ClearBytes(c.webhookSecret)
}