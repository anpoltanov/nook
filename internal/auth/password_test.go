package auth

import (
	"strings"
	"testing"
)

func TestHashVerify(t *testing.T) {
	encoded, err := Hash("correct horse", FastParams())
	if err != nil {
		t.Fatal(err)
	}
	if !Verify("correct horse", encoded) {
		t.Fatal("expected match")
	}
	if Verify("wrong horse", encoded) {
		t.Fatal("expected mismatch")
	}
	if Verify("correct horse", encoded+"x") {
		t.Fatal("expected tampered hash to fail")
	}
}

func TestRecommendedParamsRoundTrip(t *testing.T) {
	encoded, err := Hash("a-long-secret", Recommended())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, "m=19456,t=2,p=1") {
		t.Fatalf("hash %s", encoded)
	}
	if !Verify("a-long-secret", encoded) || Verify("other", encoded) {
		t.Fatal("recommended verify")
	}
}

func TestVerifyRejectsExpensiveHash(t *testing.T) {
	encoded, err := Hash("a-long-secret", FastParams())
	if err != nil {
		t.Fatal(err)
	}
	bloated := strings.Replace(encoded, "m=8,", "m=999999,", 1)
	if Verify("a-long-secret", bloated) {
		t.Fatal("oversized memory parameter was accepted")
	}
}
