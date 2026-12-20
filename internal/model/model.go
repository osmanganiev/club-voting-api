// Package model описывает сущности предметной области (таблицы БД).
package model

import "time"

type Voting struct {
	ID          int64
	Title       string
	Description string
	EndsAt      time.Time
	CreatedAt   time.Time
}

type Option struct {
	ID       int64
	VotingID int64
	Title    string
}

type Vote struct {
	ID        int64
	VotingID  int64
	OptionID  int64
	VoterID   string
	CreatedAt time.Time
}

type OptionResult struct {
	OptionID int64
	Title    string
	Votes    int64
}
