package main

import "testing"

func TestHashPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword(h, "correct horse battery staple")
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Fatalf("expected password to verify")
	}
}

func TestHashPasswordRejectWrong(t *testing.T) {
	h, err := HashPassword("secret")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword(h, "wrong")
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if ok {
		t.Fatalf("expected wrong password to be rejected")
	}
}

func TestVerifyPasswordMalformed(t *testing.T) {
	for _, bad := range []string{"", "notahash", "argon2id$v=19$m=1$salt$hash", "argon2id$v=19$m=65536,t=3,p=2$!!$!!"} {
		if ok, err := VerifyPassword(bad, "x"); err == nil && ok {
			t.Fatalf("malformed hash %q should not verify", bad)
		}
	}
}

func TestRound2(t *testing.T) {
	cases := map[float64]float64{1.234: 1.23, 1.235: 1.24, 0: 0, 99.999: 100}
	for in, want := range cases {
		if got := round2(in); got != want {
			t.Fatalf("round2(%v)=%v want %v", in, got, want)
		}
	}
}

func TestBytesIndexAnyBrace(t *testing.T) {
	if got := bytesIndexAnyBrace([]byte("log noise {\"x\":1}")); got != 10 {
		t.Fatalf("index=%d want 10", got)
	}
	if got := bytesIndexAnyBrace([]byte("no brace")); got != -1 {
		t.Fatalf("index=%d want -1", got)
	}
}
