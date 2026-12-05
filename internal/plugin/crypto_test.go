package plugin

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"testing"
)

// aesCBC encrypts as weapi's first pass does: AES-CBC with PKCS#7 padding.
func TestAESCBCCiphertext(t *testing.T) {
	key := decodeHex(t, "2b7e151628aed2a6abf7158809cf4f3c")
	iv := decodeHex(t, "000102030405060708090a0b0c0d0e0f")
	text := decodeHex(t, "6bc1bee22e409f96e93d7e117393172a")
	want := "dkmrrIEZskbO6Y6bEukZfYlk4LFJwQt7aC5uOarrcxw="

	got, err := aesCBC(key, text, iv)
	if err != nil {
		t.Fatal(err)
	}
	if base64.StdEncoding.EncodeToString(got) != want {
		t.Fatalf("ciphertext is %x, want %s", got, want)
	}
}

// aesCBC turns down a key or an IV of the wrong size.
func TestAESCBCCheckSizes(t *testing.T) {
	if _, err := aesCBC([]byte("short"), []byte("text"), make([]byte, 16)); err == nil {
		t.Fatal("a 5-byte key was taken")
	}
	if _, err := aesCBC(make([]byte, 16), []byte("text"), []byte("short")); err == nil {
		t.Fatal("a 5-byte IV was taken")
	}
}

// rsaEncryptPKCS1 takes either PEM form of an RSA public key.
func TestRSAEncryptPKCS1(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("0123456789abcdef")
	pkix, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pkcs1 := x509.MarshalPKCS1PublicKey(&key.PublicKey)

	for name, der := range map[string][]byte{"PUBLIC KEY": pkix, "RSA PUBLIC KEY": pkcs1} {
		publicKeyPEM := pem.EncodeToMemory(&pem.Block{Type: name, Bytes: der})
		encrypted, err := rsaEncryptPKCS1(publicKeyPEM, plain)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		decrypted, err := rsa.DecryptPKCS1v15(rand.Reader, key, encrypted)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(decrypted, plain) {
			t.Fatalf("%s: decrypted %q, want %q", name, decrypted, plain)
		}
	}
}

// rsaEncryptPKCS1 turns down what isn't an RSA public key.
func TestRSAEncryptPKCS1Rejects(t *testing.T) {
	if _, err := rsaEncryptPKCS1([]byte("not a key"), []byte("text")); err == nil {
		t.Fatal("text was taken for a key")
	}
}

func decodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
