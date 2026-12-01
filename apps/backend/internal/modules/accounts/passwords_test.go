package accounts

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestNewPasswordPolicy(t *testing.T) {
	for _, password := range []string{"Example1!", "Abcd123!", "MậtKhẩu1!", strings.Repeat("x", 124) + "Aa1!"} {
		if !ValidNewPassword(password) {
			t.Fatal("compliant password rejected")
		}
	}
	for _, password := range []string{"", "Abcd1!x", "abcd123!", "ABCD123!", "Abcdefg!", "Abcd1234", "Abcd123 ", "Abcd123\t", "Abcd123\x00", strings.Repeat("x", 125) + "Aa1!", "Abcd123!\xff"} {
		if ValidNewPassword(password) {
			t.Fatal("noncompliant password accepted")
		}
	}
}

func TestPasswordHashCreatesSaltedCompatibleVerifier(t *testing.T) {
	passwords := NewPasswords()
	first, err := passwords.Hash(t.Context(), "Example1!")
	if err != nil {
		t.Fatal("hash creation failed")
	}
	second, err := passwords.Hash(t.Context(), "Example1!")
	if err != nil {
		t.Fatal("second hash creation failed")
	}
	if first == second || !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(first, "Example1!") {
		t.Fatal("expected independently salted Argon2id verifiers")
	}
	if !passwords.Verify(t.Context(), first, "Example1!") || passwords.Verify(t.Context(), first, "Different1!") {
		t.Fatal("created verifier is incompatible with password sign-in")
	}
	if hash, err := passwords.Hash(t.Context(), "weak"); hash != "" || !errors.Is(err, ErrInvalidNewPassword) {
		t.Fatal("weak password was hashed")
	}
}

func TestPasswordHashSharesCapacityAndHonorsCancellation(t *testing.T) {
	passwords := NewPasswords()
	passwords.slots <- struct{}{}
	passwords.slots <- struct{}{}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if hash, err := passwords.Hash(ctx, "Example1!"); hash != "" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("hash did not wait for shared capacity with cancellation")
	}
	<-passwords.slots
	<-passwords.slots
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if hash, err := passwords.Hash(ctx, "Example1!"); hash != "" || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled password hashing accepted")
	}
	if len(passwords.slots) != 0 {
		t.Fatal("hashing leaked concurrency capacity")
	}
	if _, err := passwords.Hash(t.Context(), "Example1!"); err != nil || len(passwords.slots) != 0 {
		t.Fatal("hashing failed to release capacity")
	}
}

func TestPasswordsVerifyEstablishedCredential(t *testing.T) {
	salt := []byte("synthetic-salt12")
	key := argon2.IDKey([]byte("old"), salt, 2, 19456, 1, 32)
	encoding := base64.RawStdEncoding
	hash := "$argon2id$v=19$m=19456,t=2,p=1$" + encoding.EncodeToString(salt) + "$" + encoding.EncodeToString(key)
	passwords := NewPasswords()
	if !passwords.Verify(t.Context(), hash, "old") {
		t.Fatal("existing password should verify regardless of new-password rules")
	}
	if passwords.Verify(t.Context(), hash, "different") || passwords.Verify(t.Context(), "malformed", "old") {
		t.Fatal("incorrect password or malformed hash verified")
	}
}

func TestPasswordHashAndVerifyConcurrentCallers(t *testing.T) {
	passwords := NewPasswords()
	var callers sync.WaitGroup
	errors := make(chan bool, 6)
	for range 6 {
		callers.Go(func() {
			hash, err := passwords.Hash(t.Context(), "Example1!")
			errors <- err != nil || !passwords.Verify(t.Context(), hash, "Example1!")
		})
	}
	callers.Wait()
	close(errors)
	for failed := range errors {
		if failed {
			t.Fatal("concurrent password creation or verification failed")
		}
	}
	if len(passwords.slots) != 0 {
		t.Fatal("concurrent callers leaked capacity")
	}
}
