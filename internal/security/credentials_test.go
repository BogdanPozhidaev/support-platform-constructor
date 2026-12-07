package security

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestCredentialBoundaries(t *testing.T) {
	s := Token()
	v, e := Password(s)
	if e != nil || !Matches(v, s) || Matches(v, Token()) {
		t.Fatal("password verification")
	}
	k := make([]byte, 32)
	rand.Read(k)
	b, e := Seal(k, "one", s)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Open(k, "two", b); e == nil {
		t.Fatal("purpose boundary")
	}
	seed, e := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "test"})
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	code, _ := totp.GenerateCode(seed.Secret(), now)
	step, ok := Step(seed.Secret(), code, now, -1)
	if !ok {
		t.Fatal("MFA")
	}
	if _, ok = Step(seed.Secret(), code, now, step); ok {
		t.Fatal("MFA replay")
	}
}
