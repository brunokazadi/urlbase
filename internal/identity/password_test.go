package identity

import (
	"strings"
	"testing"
	"time"
)

// T008: HashPassword/VerifyPassword round-trip, wrong-password returns false,
// and the hash has the bcrypt cost-12 shape ($2a$12$...).
func TestHashVerifyRoundTrip(t *testing.T) {
	plain := "correct-horse-7"
	hash, err := HashPassword(plain)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("hash %q is not a bcrypt string", hash)
	}
	// bcrypt encodes the cost as $2a$12$ (or $2b$12$); assert cost 12.
	if !strings.Contains(hash, "$12$") {
		t.Fatalf("hash %q is not cost 12 (ADR-010)", hash)
	}
	if len(hash) < 59 {
		t.Fatalf("hash %q is too short for a bcrypt hash", hash)
	}

	if !VerifyPassword(plain, hash) {
		t.Fatal("VerifyPassword rejected the correct password (FR-006)")
	}
	if VerifyPassword("wrong-password", hash) {
		t.Fatal("VerifyPassword accepted a wrong password (FR-009)")
	}
	// A second hash of the same password differs (salt is random).
	other, _ := HashPassword(plain)
	if other == hash {
		t.Fatal("bcrypt salt not random — two hashes of the same password are identical")
	}
}

// T008: the hash is distinct from the plain-text — the plain-text never
// appears in the stored verifier (FR-005, SC-004).
func TestHashedPasswordIsNotPlaintext(t *testing.T) {
	plain := "super-secret-battery-9"
	hash, _ := HashPassword(plain)
	if strings.Contains(hash, plain) {
		t.Fatal("the plain-text password appears verbatim in the hash (FR-005 violation)")
	}
}

// T008: DummyCompare runs in time comparable to a real verify — the
// enumeration-resistance invariant (FR-012, ADR-010). It never authenticates.
func TestDummyCompareTiming(t *testing.T) {
	hash, _ := HashPassword("real-password-1")
	plain := "some-input"

	// Warm: first bcrypt call can pay init cost.
	_ = VerifyPassword(plain, hash)

	const iterations = 5
	// Time a real wrong-password verify.
	realStart := time.Now()
	for i := 0; i < iterations; i++ {
		VerifyPassword(plain, hash)
	}
	realElapsed := time.Since(realStart).Milliseconds()

	// Time the dummy compare on the unregistered-email path.
	dummyStart := time.Now()
	for i := 0; i < iterations; i++ {
		DummyCompare(plain)
	}
	dummyElapsed := time.Since(dummyStart).Milliseconds()

	// The two paths must be within a 3x band of each other — the dummy
	// compare must not be trivially fast (that would leak the
	// unregistered-email case). bcrypt's cost dominates; a generous band
	// avoids CI flake while still catching a missing-compare regression.
	if dummyElapsed*3 < realElapsed && realElapsed > 0 {
		t.Fatalf("dummy compare (%dms) is far faster than a real verify (%dms) — enumeration leak (FR-012)",
			dummyElapsed, realElapsed)
	}
	if VerifyPassword(plain, string(dummyHash)) {
		t.Fatal("DummyCompare's throwaway hash authenticated the input — it must never verify")
	}
}

// T009: PasswordStrength rejects too-short, too-long, and single-class
// passwords with distinct codes; accepts valid ones (FR-003).
func TestPasswordStrength(t *testing.T) {
	cases := []struct {
		name     string
		pw       string
		wantCode string
		wantOK   bool
	}{
		{"too short", "Aa1!", PasswordTooShort, false},
		{"empty", "", PasswordTooShort, false},
		{"single class lowercase", "alllowercase", PasswordNoClasses, false},
		{"single class uppercase", "ALLUPPERCASE", PasswordNoClasses, false},
		{"single class digits", "12345678", PasswordNoClasses, false},
		{"two classes lower+upper", "abCDEFGH", "", true},
		{"two classes lower+digits", "abcd1234", "", true},
		{"two classes digits+symbols", "1234!@#$", "", true},
		{"four classes", "Ab1!xxxx", "", true},
		{"valid long", strings.Repeat("a", 100) + "B1!", "", true},
		{"too long", strings.Repeat("a", MaxPasswordLength+1), PasswordTooLong, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := PasswordStrength(tc.pw)
			if tc.wantOK {
				if err != nil {
					t.Fatalf("PasswordStrength(%q) = %v, want nil", tc.pw, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("PasswordStrength(%q) = nil, want code %s", tc.pw, tc.wantCode)
			}
			code, ok := IsPasswordError(err)
			if !ok {
				t.Fatalf("PasswordStrength(%q) returned non-PasswordError: %v", tc.pw, err)
			}
			if code != tc.wantCode {
				t.Fatalf("PasswordStrength(%q) code = %q, want %q", tc.pw, code, tc.wantCode)
			}
		})
	}
}

// T009: a password at exactly the max length is accepted; one over is
// rejected before hashing (avoids DoS via huge inputs).
func TestPasswordStrengthAtBoundaries(t *testing.T) {
	at := strings.Repeat("aA1!", MaxPasswordLength/4)
	if err := PasswordStrength(at); err != nil {
		t.Fatalf("max-length password rejected: %v", err)
	}
}
