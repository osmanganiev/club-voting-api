package repository

import (
	"context"
	"errors"

	"clubvoting/internal/apperr"
	"clubvoting/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// mapPgError переводит ошибки PostgreSQL в ошибки приложения.
func mapPgError(err error, conflictMsg string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return apperr.Conflict(conflictMsg)
		case "23503": // foreign_key_violation
			return apperr.NotFound("related resource not found")
		}
	}
	return err
}

// ---------- votings ----------

type votingRepo struct{ pool *pgxpool.Pool }

func NewVotingRepository(pool *pgxpool.Pool) VotingRepository { return &votingRepo{pool: pool} }

func (r *votingRepo) Create(ctx context.Context, v *model.Voting) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO votings (title, description, ends_at) VALUES ($1, $2, $3)
		 RETURNING id, created_at`, v.Title, v.Description, v.EndsAt).Scan(&v.ID, &v.CreatedAt)
	return mapPgError(err, "voting already exists")
}

func (r *votingRepo) GetByID(ctx context.Context, id int64) (*model.Voting, error) {
	var v model.Voting
	err := r.pool.QueryRow(ctx,
		`SELECT id, title, description, ends_at, created_at FROM votings WHERE id = $1`, id).
		Scan(&v.ID, &v.Title, &v.Description, &v.EndsAt, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("voting not found")
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *votingRepo) List(ctx context.Context) ([]model.Voting, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, title, description, ends_at, created_at FROM votings ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.Voting{}
	for rows.Next() {
		var v model.Voting
		if err := rows.Scan(&v.ID, &v.Title, &v.Description, &v.EndsAt, &v.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, rows.Err()
}

func (r *votingRepo) Update(ctx context.Context, v *model.Voting) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE votings SET title = $2, description = $3, ends_at = $4 WHERE id = $1`,
		v.ID, v.Title, v.Description, v.EndsAt)
	if err != nil {
		return mapPgError(err, "voting already exists")
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("voting not found")
	}
	return nil
}

func (r *votingRepo) Delete(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM votings WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("voting not found")
	}
	return nil
}

// ---------- options ----------

type optionRepo struct{ pool *pgxpool.Pool }

func NewOptionRepository(pool *pgxpool.Pool) OptionRepository { return &optionRepo{pool: pool} }

func (r *optionRepo) Create(ctx context.Context, o *model.Option) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO options (voting_id, title) VALUES ($1, $2) RETURNING id`,
		o.VotingID, o.Title).Scan(&o.ID)
	return mapPgError(err, "option with this title already exists")
}

func (r *optionRepo) GetByID(ctx context.Context, votingID, id int64) (*model.Option, error) {
	var o model.Option
	err := r.pool.QueryRow(ctx,
		`SELECT id, voting_id, title FROM options WHERE id = $1 AND voting_id = $2`, id, votingID).
		Scan(&o.ID, &o.VotingID, &o.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("option not found")
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *optionRepo) ListByVoting(ctx context.Context, votingID int64) ([]model.Option, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, voting_id, title FROM options WHERE voting_id = $1 ORDER BY id`, votingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.Option{}
	for rows.Next() {
		var o model.Option
		if err := rows.Scan(&o.ID, &o.VotingID, &o.Title); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

func (r *optionRepo) Update(ctx context.Context, o *model.Option) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE options SET title = $3 WHERE id = $1 AND voting_id = $2`, o.ID, o.VotingID, o.Title)
	if err != nil {
		return mapPgError(err, "option with this title already exists")
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("option not found")
	}
	return nil
}

func (r *optionRepo) Delete(ctx context.Context, votingID, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM options WHERE id = $1 AND voting_id = $2`, id, votingID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("option not found")
	}
	return nil
}

// ---------- votes ----------

type voteRepo struct{ pool *pgxpool.Pool }

func NewVoteRepository(pool *pgxpool.Pool) VoteRepository { return &voteRepo{pool: pool} }

func (r *voteRepo) Create(ctx context.Context, v *model.Vote) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO votes (voting_id, option_id, voter_id) VALUES ($1, $2, $3)
		 RETURNING id, created_at`, v.VotingID, v.OptionID, v.VoterID).Scan(&v.ID, &v.CreatedAt)
	return mapPgError(err, "voter has already voted in this voting")
}

func (r *voteRepo) Results(ctx context.Context, votingID int64) ([]model.OptionResult, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT o.id, o.title, COUNT(v.id)
		   FROM options o
		   LEFT JOIN votes v ON v.option_id = o.id
		  WHERE o.voting_id = $1
		  GROUP BY o.id, o.title
		  ORDER BY o.id`, votingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []model.OptionResult{}
	for rows.Next() {
		var res model.OptionResult
		if err := rows.Scan(&res.OptionID, &res.Title, &res.Votes); err != nil {
			return nil, err
		}
		list = append(list, res)
	}
	return list, rows.Err()
}
