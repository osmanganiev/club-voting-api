// Package dto содержит модели запросов и ответов API, отделённые от сущностей БД.
package dto

import "time"

type VotingRequest struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	EndsAt      time.Time `json:"endsAt"`
}

type VotingResponse struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	EndsAt      time.Time `json:"endsAt"`
	CreatedAt   time.Time `json:"createdAt"`
	IsOpen      bool      `json:"isOpen"`
}

type OptionRequest struct {
	Title string `json:"title"`
}

type OptionResponse struct {
	ID       int64  `json:"id"`
	VotingID int64  `json:"votingId"`
	Title    string `json:"title"`
}

type VoteRequest struct {
	OptionID int64  `json:"optionId"`
	VoterID  string `json:"voterId"`
}

type VoteResponse struct {
	ID        int64     `json:"id"`
	VotingID  int64     `json:"votingId"`
	OptionID  int64     `json:"optionId"`
	VoterID   string    `json:"voterId"`
	CreatedAt time.Time `json:"createdAt"`
}

type OptionResult struct {
	OptionID int64   `json:"optionId"`
	Title    string  `json:"title"`
	Votes    int64   `json:"votes"`
	Percent  float64 `json:"percent"`
}

type ResultsResponse struct {
	VotingID   int64          `json:"votingId"`
	Title      string         `json:"title"`
	IsOpen     bool           `json:"isOpen"`
	TotalVotes int64          `json:"totalVotes"`
	Options    []OptionResult `json:"options"`
}

// ErrorResponse — единый формат ошибок API.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
