package service

import (
	"context"
	"testing"
	"time"

	"clubvoting/internal/apperr"
	"clubvoting/internal/dto"
	"clubvoting/internal/model"
)

// ---------- in-memory fakes ----------

type store struct {
	nextID  int64
	votings map[int64]*model.Voting
	options map[int64]*model.Option
	votes   []model.Vote
}

func newStore() *store {
	return &store{votings: map[int64]*model.Voting{}, options: map[int64]*model.Option{}}
}

func (s *store) id() int64 { s.nextID++; return s.nextID }

type fVotings struct{ s *store }
type fOptions struct{ s *store }
type fVotes struct{ s *store }

func (r fVotings) Create(_ context.Context, v *model.Voting) error {
	v.ID = r.s.id()
	cp := *v
	r.s.votings[v.ID] = &cp
	return nil
}
func (r fVotings) GetByID(_ context.Context, id int64) (*model.Voting, error) {
	v, ok := r.s.votings[id]
	if !ok {
		return nil, apperr.NotFound("voting not found")
	}
	cp := *v
	return &cp, nil
}
func (r fVotings) List(context.Context) ([]model.Voting, error) {
	out := []model.Voting{}
	for _, v := range r.s.votings {
		out = append(out, *v)
	}
	return out, nil
}
func (r fVotings) Update(_ context.Context, v *model.Voting) error {
	cp := *v
	r.s.votings[v.ID] = &cp
	return nil
}
func (r fVotings) Delete(_ context.Context, id int64) error {
	if _, ok := r.s.votings[id]; !ok {
		return apperr.NotFound("voting not found")
	}
	delete(r.s.votings, id)
	return nil
}

func (r fOptions) Create(_ context.Context, o *model.Option) error {
	o.ID = r.s.id()
	cp := *o
	r.s.options[o.ID] = &cp
	return nil
}
func (r fOptions) GetByID(_ context.Context, votingID, id int64) (*model.Option, error) {
	o, ok := r.s.options[id]
	if !ok || o.VotingID != votingID {
		return nil, apperr.NotFound("option not found")
	}
	cp := *o
	return &cp, nil
}
func (r fOptions) ListByVoting(_ context.Context, votingID int64) ([]model.Option, error) {
	out := []model.Option{}
	for _, o := range r.s.options {
		if o.VotingID == votingID {
			out = append(out, *o)
		}
	}
	return out, nil
}
func (r fOptions) Update(_ context.Context, o *model.Option) error {
	cp := *o
	r.s.options[o.ID] = &cp
	return nil
}
func (r fOptions) Delete(_ context.Context, votingID, id int64) error {
	o, ok := r.s.options[id]
	if !ok || o.VotingID != votingID {
		return apperr.NotFound("option not found")
	}
	delete(r.s.options, id)
	return nil
}

func (r fVotes) Create(_ context.Context, v *model.Vote) error {
	for _, x := range r.s.votes {
		if x.VotingID == v.VotingID && x.VoterID == v.VoterID {
			return apperr.Conflict("voter has already voted in this voting")
		}
	}
	v.ID = r.s.id()
	r.s.votes = append(r.s.votes, *v)
	return nil
}
func (r fVotes) Results(_ context.Context, votingID int64) ([]model.OptionResult, error) {
	out := []model.OptionResult{}
	for _, o := range r.s.options {
		if o.VotingID != votingID {
			continue
		}
		res := model.OptionResult{OptionID: o.ID, Title: o.Title}
		for _, v := range r.s.votes {
			if v.OptionID == o.ID {
				res.Votes++
			}
		}
		out = append(out, res)
	}
	return out, nil
}

// ---------- helpers ----------

var testNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func newService() (*Service, *time.Time) {
	st := newStore()
	now := testNow
	svc := New(fVotings{st}, fOptions{st}, fVotes{st}, func() time.Time { return now })
	return svc, &now
}

func mustVoting(t *testing.T, svc *Service) dto.VotingResponse {
	t.Helper()
	v, err := svc.CreateVoting(context.Background(), dto.VotingRequest{
		Title: "Выбор председателя клуба", EndsAt: testNow.Add(24 * time.Hour)})
	if err != nil {
		t.Fatalf("create voting: %v", err)
	}
	return v
}

func wantKind(t *testing.T, err error, want apperr.Kind) {
	t.Helper()
	got, ok := apperr.KindOf(err)
	if !ok || got != want {
		t.Fatalf("want error kind %v, got %v (err=%v)", want, got, err)
	}
}

// ---------- tests ----------

func TestCreateVoting_Validation(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()

	_, err := svc.CreateVoting(ctx, dto.VotingRequest{Title: "ab", EndsAt: testNow.Add(time.Hour)})
	wantKind(t, err, apperr.KindValidation)

	_, err = svc.CreateVoting(ctx, dto.VotingRequest{Title: "Нормальный заголовок", EndsAt: testNow.Add(-time.Hour)})
	wantKind(t, err, apperr.KindValidation)
}

func TestCreateVoting_OK(t *testing.T) {
	svc, _ := newService()
	v := mustVoting(t, svc)
	if v.ID == 0 || !v.IsOpen {
		t.Fatalf("unexpected response: %+v", v)
	}
}

func TestVote_SuccessAndResults(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	v := mustVoting(t, svc)
	a, _ := svc.CreateOption(ctx, v.ID, dto.OptionRequest{Title: "Кандидат А"})
	b, _ := svc.CreateOption(ctx, v.ID, dto.OptionRequest{Title: "Кандидат Б"})

	for _, in := range []struct {
		voter string
		opt   int64
	}{{"s1", a.ID}, {"s2", a.ID}, {"s3", b.ID}} {
		if _, err := svc.Vote(ctx, v.ID, dto.VoteRequest{OptionID: in.opt, VoterID: in.voter}); err != nil {
			t.Fatalf("vote: %v", err)
		}
	}

	res, err := svc.Results(ctx, v.ID)
	if err != nil {
		t.Fatalf("results: %v", err)
	}
	if res.TotalVotes != 3 {
		t.Fatalf("total votes = %d, want 3", res.TotalVotes)
	}
	for _, o := range res.Options {
		if o.OptionID == a.ID && (o.Votes != 2 || o.Percent != 66.7) {
			t.Fatalf("option A result wrong: %+v", o)
		}
	}
}

func TestVote_DuplicateVoterConflict(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	v := mustVoting(t, svc)
	o, _ := svc.CreateOption(ctx, v.ID, dto.OptionRequest{Title: "Вариант 1"})

	req := dto.VoteRequest{OptionID: o.ID, VoterID: "student-1"}
	if _, err := svc.Vote(ctx, v.ID, req); err != nil {
		t.Fatalf("first vote: %v", err)
	}
	_, err := svc.Vote(ctx, v.ID, req)
	wantKind(t, err, apperr.KindConflict)
}

func TestVote_ClosedVotingConflict(t *testing.T) {
	svc, now := newService()
	ctx := context.Background()
	v := mustVoting(t, svc)
	o, _ := svc.CreateOption(ctx, v.ID, dto.OptionRequest{Title: "Вариант 1"})

	*now = testNow.Add(48 * time.Hour) // голосование закончилось
	_, err := svc.Vote(ctx, v.ID, dto.VoteRequest{OptionID: o.ID, VoterID: "s1"})
	wantKind(t, err, apperr.KindConflict)
}

func TestVote_OptionFromAnotherVotingNotFound(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	v1 := mustVoting(t, svc)
	v2 := mustVoting(t, svc)
	o, _ := svc.CreateOption(ctx, v1.ID, dto.OptionRequest{Title: "Вариант 1"})

	_, err := svc.Vote(ctx, v2.ID, dto.VoteRequest{OptionID: o.ID, VoterID: "s1"})
	wantKind(t, err, apperr.KindNotFound)
}

func TestVote_EmptyVoterIDValidation(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	v := mustVoting(t, svc)
	o, _ := svc.CreateOption(ctx, v.ID, dto.OptionRequest{Title: "Вариант 1"})

	_, err := svc.Vote(ctx, v.ID, dto.VoteRequest{OptionID: o.ID, VoterID: "  "})
	wantKind(t, err, apperr.KindValidation)
}

func TestGetVoting_NotFound(t *testing.T) {
	svc, _ := newService()
	_, err := svc.GetVoting(context.Background(), 999)
	wantKind(t, err, apperr.KindNotFound)
}
