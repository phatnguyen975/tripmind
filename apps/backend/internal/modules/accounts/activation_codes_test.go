package accounts

import (
	"bytes"
	"testing"
)

func TestActivationCodePreservesLeadingZeroes(t *testing.T) {
	code, err := newActivationCode(bytes.NewReader(make([]byte, 32)))
	if err != nil || code != "000000" {
		t.Fatal("expected six digits including leading zeroes")
	}
	if _, err := newActivationCode(bytes.NewReader(nil)); err == nil {
		t.Fatal("entropy failure ignored")
	}
	code, err = NewActivationCodes(bytes.Repeat([]byte{1}, 32)).Generate()
	if err != nil || len(code) != 6 {
		t.Fatal("expected generated six-digit code")
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			t.Fatal("code is not decimal")
		}
	}
}

func TestActivationCodeDigestBindsAllContext(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	codes := NewActivationCodes(key)
	want, err := codes.Digest("challenge", "account", "member@example.test", "012345")
	if err != nil || !codes.Verify(want, "challenge", "account", "member@example.test", "012345") {
		t.Fatal("correct code must verify")
	}
	for _, fields := range [][4]string{
		{"other", "account", "member@example.test", "012345"},
		{"challenge", "other", "member@example.test", "012345"},
		{"challenge", "account", "other@example.test", "012345"},
		{"challenge", "account", "member@example.test", "012346"},
		{"challenge", "account", "Member@example.test", "012345"},
		{"challenge", "account", "member@example.test", "12345"},
		{"", "account", "member@example.test", "012345"},
	} {
		if codes.Verify(want, fields[0], fields[1], fields[2], fields[3]) {
			t.Fatal("mismatched code context accepted")
		}
	}
	if NewActivationCodes(bytes.Repeat([]byte{2}, 32)).Verify(want, "challenge", "account", "member@example.test", "012345") {
		t.Fatal("wrong digest key accepted")
	}
	if _, err := NewActivationCodes(nil).Digest("challenge", "account", "member@example.test", "012345"); err == nil {
		t.Fatal("missing key accepted")
	}
	key[0] = 8
	if !codes.Verify(want, "challenge", "account", "member@example.test", "012345") {
		t.Fatal("caller mutated digest key")
	}
}
