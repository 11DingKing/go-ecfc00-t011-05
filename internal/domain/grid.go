package domain

import "time"

type Grid struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

func (g *Grid) Clone() *Grid {
	if g == nil {
		return nil
	}
	c := *g
	return &c
}
