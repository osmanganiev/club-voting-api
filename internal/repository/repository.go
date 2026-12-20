// Package repository описывает доступ к данным. Сервис зависит только от интерфейсов.
package repository

import (
	"context"

	"clubvoting/internal/model"
)

type VotingRepository interface {
	Create(ctx context.Context, v *model.Voting) error
	GetByID(ctx context.Context, id int64) (*model.Voting, error)
	List(ctx context.Context) ([]model.Voting, error)
	Update(ctx context.Context, v *model.Voting) error
	Delete(ctx context.Context, id int64) error
}

type OptionRepository interface {
	Create(ctx context.Context, o *model.Option) error
	GetByID(ctx context.Context, votingID, id int64) (*model.Option, error)
	ListByVoting(ctx context.Context, votingID int64) ([]model.Option, error)
	Update(ctx context.Context, o *model.Option) error
	Delete(ctx context.Context, votingID, id int64) error
}

type VoteRepository interface {
	// Create возвращает apperr.Conflict, если участник уже голосовал.
	Create(ctx context.Context, v *model.Vote) error
	Results(ctx context.Context, votingID int64) ([]model.OptionResult, error)
}
