package vnc

import (
	"encoding/hex"
	"testing"
)

func TestAuthResponse(t *testing.T) {
	// Expected values computed independently with:
	//   openssl enc -des-ecb -K <bit-reversed padded password> -nopad
	tests := []struct {
		name     string
		password string
		want     string
	}{
		{"short password is zero padded", "hunter2", "ae2ffb6b2fdd58fb77567977d8d5ece4"},
		{"long password is cut to 8 bytes", "password123", "b866924125c8eebb9debc1db61c538e2"},
	}
	challenge, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hex.EncodeToString(authResponse(tt.password, challenge))
			if got != tt.want {
				t.Errorf("authResponse(%q) = %s, want %s", tt.password, got, tt.want)
			}
		})
	}
}
