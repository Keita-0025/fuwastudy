package platform

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
)

type CryptoRandom struct{}

func (CryptoRandom) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func (CryptoRandom) Bytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

func (r CryptoRandom) Hex(n int) string {
	b, err := r.Bytes(n)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func (r CryptoRandom) NewID(prefix string) string {
	return prefix + "_" + r.Hex(8)
}

func (r CryptoRandom) Digits(n int) string {
	const digits = "0123456789"
	out := make([]byte, n)
	for i := range out {
		out[i] = digits[r.Intn(len(digits))]
	}
	return string(out)
}
