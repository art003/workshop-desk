package model

import "time"

type Status string

const (
	StatusNew        Status = "new"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusCancelled  Status = "cancelled"
)

type Ticket struct {
	ID         int64     `json:"id"`
	Number     string    `json:"number"`
	Title      string    `json:"title"`
	Shop       string    `json:"shop"`
	Asset      string    `json:"asset"`
	Priority   string    `json:"priority"`
	Status     Status    `json:"status"`
	Assignee   string    `json:"assignee"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Event struct {
	ID        int64     `json:"id"`
	TicketID  int64     `json:"ticket_id"`
	Kind      string    `json:"kind"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type Stats struct {
	Open       int `json:"open"`
	InProgress int `json:"in_progress"`
	DoneToday  int `json:"done_today"`
	Cancelled  int `json:"cancelled"`
}

func (s Status) Label() string {
	switch s {
	case StatusNew:
		return "новая"
	case StatusInProgress:
		return "в работе"
	case StatusDone:
		return "закрыта"
	case StatusCancelled:
		return "отмена"
	default:
		return string(s)
	}
}

func ParseStatus(raw string) (Status, bool) {
	s := Status(raw)
	switch s {
	case StatusNew, StatusInProgress, StatusDone, StatusCancelled:
		return s, true
	default:
		return "", false
	}
}
