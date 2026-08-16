package domain

import "time"

type Officer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"created_at"`
}

func (o *Officer) Clone() *Officer {
	if o == nil {
		return nil
	}
	c := *o
	return &c
}
