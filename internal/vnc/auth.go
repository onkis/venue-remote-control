package vnc

import "crypto/des"

// authResponse answers a VNC authentication challenge: DES-encrypt it with
// the password (cut or zero-padded to 8 bytes) as the key, where each key
// byte has its bits reversed.
func authResponse(password string, challenge []byte) []byte {
	key := make([]byte, 8)
	copy(key, password)
	for i, b := range key {
		var rev byte
		for j := 0; j < 8; j++ {
			rev = rev<<1 | (b>>j)&1
		}
		key[i] = rev
	}
	block, err := des.NewCipher(key)
	if err != nil {
		panic(err) // unreachable: the key is always 8 bytes
	}
	resp := make([]byte, 16)
	block.Encrypt(resp[:8], challenge[:8])
	block.Encrypt(resp[8:], challenge[8:])
	return resp
}
