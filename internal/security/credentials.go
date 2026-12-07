package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)

func Token() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func Digest(s string) []byte { v := sha256.Sum256([]byte(s)); return v[:] }
func Lookup(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

var hashSlots = make(chan struct{}, 4)

func Password(s string) (string, error) {
	if len(s) < 15 || len(s) > 256 {
		return "", errors.New("password length")
	}
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	salt := make([]byte, 16)
	rand.Read(salt)
	hash := argon2.IDKey([]byte(s), salt, 2, 64*1024, 2, 32)
	return "a2id-v1." + base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(hash), nil
}
func Matches(hash, s string) bool {
	p := strings.Split(hash, ".")
	if len(p) != 3 || p[0] != "a2id-v1" || len(s) > 256 {
		return false
	}
	salt, e := base64.RawStdEncoding.DecodeString(p[1])
	want, err := base64.RawStdEncoding.DecodeString(p[2])
	if e != nil || err != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	got := argon2.IDKey([]byte(s), salt, 2, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}
func aead(key []byte) (cipher.AEAD, error) {
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(b)
}
func Seal(key []byte, purpose, value string) ([]byte, error) {
	a, e := aead(key)
	if e != nil {
		return nil, e
	}
	return a.Seal(nil, nil, []byte(value), []byte(purpose)), nil
}
func Open(key []byte, purpose string, value []byte) (string, error) {
	a, e := aead(key)
	if e != nil {
		return "", e
	}
	b, e := a.Open(nil, nil, value, []byte(purpose))
	return string(b), e
}
func Step(seed, code string, now time.Time, last int64) (int64, bool) {
	for _, d := range []int64{0, -1, 1} {
		step := now.Unix()/30 + d
		if step <= last {
			continue
		}
		valid, _ := totp.ValidateCustom(code, seed, time.Unix(step*30, 0), totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if valid {
			return step, true
		}
	}
	return 0, false
}
