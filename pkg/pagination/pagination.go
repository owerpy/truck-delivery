package pagination

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

type Params struct {
	Page  int `form:"page"`
	Limit int `form:"limit"`
}

func (p *Params) Normalize() {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Limit < 1 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}
}

func (p *Params) Offset() int {
	return (p.Page - 1) * p.Limit
}

type Response struct {
	Page    int   `json:"page"`
	Limit   int   `json:"limit"`
	Total   int64 `json:"total"`
	HasNext bool  `json:"has_next"`
}

func NewResponse(page, limit int, total int64) Response {
	return Response{
		Page:    page,
		Limit:   limit,
		Total:   total,
		HasNext: int64(page*limit) < total,
	}
}
