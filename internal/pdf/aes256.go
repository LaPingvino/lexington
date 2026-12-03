package pdf

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
)

// AES-256 encryption (/V 5, /R 5 or 6: PDF 1.7 extension level 3 and
// PDF 2.0, ISO 32000-2 §7.6.4.3): the file key is unwrapped from /UE with
// a key hashed from the user password and the salts in /U. Each object is
// then decrypted with the file key itself (AESV3).

// initAES256 sets r.key to the file key for the user password, or says
// why it cannot.
func (r *Reader) initAES256(encrypt dict, password string) error {
	R, _ := encrypt["R"].(int64)
	if R != 5 && R != 6 {
		return fmt.Errorf("unsupported PDF: AES-256 encryption revision R=%d", R)
	}
	U, _ := encrypt["U"].(string)
	UE, _ := encrypt["UE"].(string)
	if len(U) < 48 || len(UE) < 32 {
		return fmt.Errorf("malformed PDF: missing U= or UE= encryption parameters")
	}
	pw := []byte(password)
	if len(pw) > 127 {
		pw = pw[:127]
	}
	u := []byte(U[:48])
	hash := func(salt []byte) []byte {
		if R == 5 {
			h := sha256.Sum256(append(append([]byte{}, pw...), salt...))
			return h[:]
		}
		return hash2B(pw, salt, nil)
	}
	if !bytes.Equal(hash(u[32:40]), u[:32]) {
		return ErrInvalidPassword
	}
	block, err := aes.NewCipher(hash(u[40:48]))
	if err != nil {
		return err
	}
	key := []byte(UE[:32])
	cipher.NewCBCDecrypter(block, make([]byte, aes.BlockSize)).CryptBlocks(key, key)
	r.key = key
	r.useAES = true
	return nil
}

// hash2B is ISO 32000-2's algorithm 2.B: SHA-256 of the password and the
// salt, made harder by rounds of AES-128 and SHA-256/384/512.
func hash2B(pw, salt, udata []byte) []byte {
	h := sha256.Sum256(append(append(append([]byte{}, pw...), salt...), udata...))
	k := h[:]
	for i := 0; ; i++ {
		var k1 []byte
		for j := 0; j < 64; j++ {
			k1 = append(append(append(k1, pw...), k...), udata...)
		}
		block, _ := aes.NewCipher(k[:16])
		e := make([]byte, len(k1))
		cipher.NewCBCEncrypter(block, k[16:32]).CryptBlocks(e, k1)
		sum := 0
		for _, b := range e[:16] {
			sum += int(b)
		}
		switch sum % 3 {
		case 0:
			s := sha256.Sum256(e)
			k = s[:]
		case 1:
			s := sha512.Sum384(e)
			k = s[:]
		default:
			s := sha512.Sum512(e)
			k = s[:]
		}
		if i >= 63 && int(e[len(e)-1]) <= i+1-32 {
			break
		}
	}
	return k[:32]
}
