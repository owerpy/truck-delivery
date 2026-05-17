package otp

import (
	"crypto/rand"
	"math/big"
)

const digits = "0123456789"
const codeLength = 6

type Generator struct{}

func NewGenerator() *Generator {
	return &Generator{}
}

// Generate возвращает криптографически случайный 6-значный код
func (g *Generator) Generate() string {
	code := make([]byte, codeLength)
	for i := range code {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		code[i] = digits[n.Int64()]
	}
	return string(code)
}
