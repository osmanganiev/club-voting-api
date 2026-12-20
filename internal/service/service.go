// Package service содержит бизнес-логику электронного голосования.
package service

import (
	"context"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"clubvoting/internal/apperr"
	"clubvoting/internal/dto"
	"clubvoting/internal/model"
	"clubvoting/internal/repository"
)

type Service struct {
	votings repository.VotingRepository
	options repository.OptionRepository
	votes   repository.VoteRepository
	now     func() time.Time
}

// New принимает зависимости извне (внедрение зависимостей через интерфейсы).
func New(v repository.VotingRepository, o repository.OptionRepository,
	vt repository.VoteRepository, now func() time.Time) *Service {
	return &Service{votings: v, options: o, votes: vt, now: now}
}

// ---------- votings ----------

func (s *Service) CreateVoting(ctx context.Context, req dto.VotingRequest) (dto.VotingResponse, error) {
	title, desc, err := s.validateVoting(req)
	if err != nil {
		return dto.VotingResponse{}, err
	}
	v := &model.Voting{Title: title, Description: desc, EndsAt: req.EndsAt.UTC()}
	if err := s.votings.Create(ctx, v); err != nil {
		return dto.VotingResponse{}, err
	}
	return s.votingDTO(v), nil
}

func (s *Service) ListVotings(ctx context.Context) ([]dto.VotingResponse, error) {
	list, err := s.votings.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]dto.VotingResponse, 0, len(list))
	for i := range list {
		out = append(out, s.votingDTO(&list[i]))
	}
	return out, nil
}

func (s *Service) GetVoting(ctx context.Context, id int64) (dto.VotingResponse, error) {
	v, err := s.votings.GetByID(ctx, id)
	if err != nil {
		return dto.VotingResponse{}, err
	}
	return s.votingDTO(v), nil
}

func (s *Service) UpdateVoting(ctx context.Context, id int64, req dto.VotingRequest) (dto.VotingResponse, error) {
	v, err := s.votings.GetByID(ctx, id)
	if err != nil {
		return dto.VotingResponse{}, err
	}
	if !s.isOpen(v) {
		return dto.VotingResponse{}, apperr.Conflict("closed voting cannot be changed")
	}
	title, desc, err := s.validateVoting(req)
	if err != nil {
		return dto.VotingResponse{}, err
	}
	v.Title, v.Description, v.EndsAt = title, desc, req.EndsAt.UTC()
	if err := s.votings.Update(ctx, v); err != nil {
		return dto.VotingResponse{}, err
	}
	return s.votingDTO(v), nil
}

func (s *Service) DeleteVoting(ctx context.Context, id int64) error {
	return s.votings.Delete(ctx, id)
}

// ---------- options ----------

func (s *Service) CreateOption(ctx context.Context, votingID int64, req dto.OptionRequest) (dto.OptionResponse, error) {
	if err := s.requireOpenVoting(ctx, votingID); err != nil {
		return dto.OptionResponse{}, err
	}
	title, err := validateTitle(req.Title)
	if err != nil {
		return dto.OptionResponse{}, err
	}
	o := &model.Option{VotingID: votingID, Title: title}
	if err := s.options.Create(ctx, o); err != nil {
		return dto.OptionResponse{}, err
	}
	return optionDTO(o), nil
}

func (s *Service) ListOptions(ctx context.Context, votingID int64) ([]dto.OptionResponse, error) {
	if _, err := s.votings.GetByID(ctx, votingID); err != nil {
		return nil, err
	}
	list, err := s.options.ListByVoting(ctx, votingID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.OptionResponse, 0, len(list))
	for i := range list {
		out = append(out, optionDTO(&list[i]))
	}
	return out, nil
}

func (s *Service) UpdateOption(ctx context.Context, votingID, id int64, req dto.OptionRequest) (dto.OptionResponse, error) {
	if err := s.requireOpenVoting(ctx, votingID); err != nil {
		return dto.OptionResponse{}, err
	}
	title, err := validateTitle(req.Title)
	if err != nil {
		return dto.OptionResponse{}, err
	}
	o, err := s.options.GetByID(ctx, votingID, id)
	if err != nil {
		return dto.OptionResponse{}, err
	}
	o.Title = title
	if err := s.options.Update(ctx, o); err != nil {
		return dto.OptionResponse{}, err
	}
	return optionDTO(o), nil
}

func (s *Service) DeleteOption(ctx context.Context, votingID, id int64) error {
	if err := s.requireOpenVoting(ctx, votingID); err != nil {
		return err
	}
	return s.options.Delete(ctx, votingID, id)
}

// ---------- votes ----------

func (s *Service) Vote(ctx context.Context, votingID int64, req dto.VoteRequest) (dto.VoteResponse, error) {
	if err := s.requireOpenVoting(ctx, votingID); err != nil {
		return dto.VoteResponse{}, err
	}
	voterID := strings.TrimSpace(req.VoterID)
	if voterID == "" || utf8.RuneCountInString(voterID) > 64 {
		return dto.VoteResponse{}, apperr.Validation("voterId must be 1 to 64 characters")
	}
	if req.OptionID <= 0 {
		return dto.VoteResponse{}, apperr.Validation("optionId must be a positive integer")
	}
	if _, err := s.options.GetByID(ctx, votingID, req.OptionID); err != nil {
		return dto.VoteResponse{}, err
	}
	v := &model.Vote{VotingID: votingID, OptionID: req.OptionID, VoterID: voterID}
	if err := s.votes.Create(ctx, v); err != nil {
		return dto.VoteResponse{}, err
	}
	return dto.VoteResponse{ID: v.ID, VotingID: v.VotingID, OptionID: v.OptionID,
		VoterID: v.VoterID, CreatedAt: v.CreatedAt}, nil
}

func (s *Service) Results(ctx context.Context, votingID int64) (dto.ResultsResponse, error) {
	voting, err := s.votings.GetByID(ctx, votingID)
	if err != nil {
		return dto.ResultsResponse{}, err
	}
	rows, err := s.votes.Results(ctx, votingID)
	if err != nil {
		return dto.ResultsResponse{}, err
	}
	var total int64
	for _, r := range rows {
		total += r.Votes
	}
	res := dto.ResultsResponse{VotingID: voting.ID, Title: voting.Title,
		IsOpen: s.isOpen(voting), TotalVotes: total, Options: make([]dto.OptionResult, 0, len(rows))}
	for _, r := range rows {
		pct := 0.0
		if total > 0 {
			pct = math.Round(float64(r.Votes)*1000/float64(total)) / 10
		}
		res.Options = append(res.Options, dto.OptionResult{
			OptionID: r.OptionID, Title: r.Title, Votes: r.Votes, Percent: pct})
	}
	return res, nil
}

// ---------- helpers ----------

func (s *Service) isOpen(v *model.Voting) bool { return s.now().Before(v.EndsAt) }

func (s *Service) requireOpenVoting(ctx context.Context, id int64) error {
	v, err := s.votings.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if !s.isOpen(v) {
		return apperr.Conflict("voting is closed")
	}
	return nil
}

func (s *Service) validateVoting(req dto.VotingRequest) (title, desc string, err error) {
	title, err = validateTitle(req.Title)
	if err != nil {
		return "", "", err
	}
	desc = strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) > 500 {
		return "", "", apperr.Validation("description must be at most 500 characters")
	}
	if !req.EndsAt.After(s.now()) {
		return "", "", apperr.Validation("endsAt must be a date in the future")
	}
	return title, desc, nil
}

func validateTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(title); n < 3 || n > 100 {
		return "", apperr.Validation("title must be 3 to 100 characters")
	}
	return title, nil
}

func (s *Service) votingDTO(v *model.Voting) dto.VotingResponse {
	return dto.VotingResponse{ID: v.ID, Title: v.Title, Description: v.Description,
		EndsAt: v.EndsAt, CreatedAt: v.CreatedAt, IsOpen: s.isOpen(v)}
}

func optionDTO(o *model.Option) dto.OptionResponse {
	return dto.OptionResponse{ID: o.ID, VotingID: o.VotingID, Title: o.Title}
}
