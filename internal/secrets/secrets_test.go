package secrets

import "testing"

func TestRoundTrip(t *testing.T) {
	for _, s := range []string{"", "123456789:TEST-not-a-real-token-xxxxxxxxxxxxx", "Br4nch-Read-0nly-2026"} {
		sealed := Seal(s)
		if available && s != "" && !Sealed(sealed) {
			t.Errorf("%q was not sealed", s)
		}
		if got, err := Open(sealed); err != nil || got != s {
			t.Errorf("Open(Seal(%q)) = %q, %v", s, got, err)
		}
	}
}

func TestPlainValuesStillOpen(t *testing.T) {
	if got, err := Open("plain-from-1.4"); err != nil || got != "plain-from-1.4" {
		t.Errorf("got %q %v", got, err)
	}
}

func TestBrokenSealIsReported(t *testing.T) {
	if _, err := Open("dpapi:!!!"); err != ErrOtherAccount {
		t.Errorf("got %v", err)
	}
}
