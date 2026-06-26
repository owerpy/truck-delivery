package otp

type Generator struct{}

func NewGenerator() *Generator { return &Generator{} }

// Generate возвращает фиксированный код для тестирования
func (g *Generator) Generate() string {
	return "111111"
}
