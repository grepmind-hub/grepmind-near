package transport

import (
	"testing"
)

func TestMaskRegistration(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"OD 04 AB 2841", "OD 04 •••• 2841"},
		{"OD05CD7632", "OD05 •••• 7632"},
		{"1234", "1234"},
	}
	for _, tc := range cases {
		if got := MaskRegistration(tc.in); got != tc.want {
			t.Errorf("MaskRegistration(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGenerateAndVerifyPickupOTP(t *testing.T) {
	otp, err := GeneratePickupOTP()
	if err != nil {
		t.Fatalf("GeneratePickupOTP error: %v", err)
	}
	if len(otp) != 4 {
		t.Fatalf("expected 4-digit OTP, got %q", otp)
	}
	h1 := HashOTP("booking-1", otp)
	h2 := HashOTP("booking-1", otp)
	if h1 != h2 {
		t.Fatalf("expected deterministic OTP hash")
	}
	if HashOTP("booking-2", otp) == h1 {
		t.Fatalf("expected booking-scoped OTP hash")
	}
}
