package service

import (
	"context"
	"errors"
	"iter"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/slackerkids/plata-currency-exchange.git/internal/model"
)

var (
	finishedAt = time.Date(2026, time.December, 20, 13, 19, 50, 00, &time.Location{})
	createdAt  = time.Date(2026, time.December, 20, 13, 19, 50, 00, &time.Location{})

	NewJobUUID      = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	ExistingJobUUID = uuid.MustParse("22222222-2222-2222-2222-222222222222")

	errDB    = errors.New("db error")
	errQueue = errors.New("queue error")
)

type MockQuoteRepository struct {
	GetOrCreateJobFunc  func(ctx context.Context, job *Job) (*Job, error)
	GetQuoteByIDFunc    func(ctx context.Context, id uuid.UUID) (*model.QuoteResult, error)
	GetLatestQuoteFunc  func(ctx context.Context, base, quote string) (*model.QuoteResult, error)
	ListPendingJobsFunc func(ctx context.Context) (iter.Seq2[*Job, error], error)
}

func (m *MockQuoteRepository) GetOrCreateJob(ctx context.Context, job *Job) (*Job, error) {
	return m.GetOrCreateJobFunc(ctx, job)
}

func (m *MockQuoteRepository) GetLatestQuote(ctx context.Context, base, quote string) (*model.QuoteResult, error) {
	return m.GetLatestQuoteFunc(ctx, base, quote)
}

func (m *MockQuoteRepository) GetQuoteByID(ctx context.Context, id uuid.UUID) (*model.QuoteResult, error) {
	return m.GetQuoteByIDFunc(ctx, id)
}

func (m *MockQuoteRepository) ListPendingJobs(ctx context.Context) (iter.Seq2[*Job, error], error) {
	return m.ListPendingJobsFunc(ctx)
}

type MockJobQueue struct {
	Counter    int
	AddJobFunc func(job *Job) error
}

func (m *MockJobQueue) AddJob(job *Job) error {
	m.Counter++
	return m.AddJobFunc(job)
}

func TestUpdateQuote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		base       string
		quote      string
		repoFunc   func(ctx context.Context, job *Job) (*Job, error)
		queueFunc  func(job *Job) error
		wantId     uuid.UUID
		wantError  error
		queueCount int
	}{
		{
			name:  "new job created",
			base:  "USD",
			quote: "MXN",
			repoFunc: func(ctx context.Context, job *Job) (*Job, error) {
				// should return same job since it's a new job
				return job, nil
			},
			queueFunc: func(job *Job) error {
				return nil
			},
			wantId:     NewJobUUID,
			wantError:  nil,
			queueCount: 1,
		},
		{
			name:  "existing job",
			base:  "USD",
			quote: "MXN",
			repoFunc: func(ctx context.Context, job *Job) (*Job, error) {
				// db returns the existing job id
				return &Job{ID: ExistingJobUUID, Base: job.Base, Quote: job.Quote}, nil
			},
			wantId:     ExistingJobUUID, // service should return existing id
			wantError:  nil,
			queueCount: 0, // no new job should started
		},
		{
			name:  "error db",
			base:  "USD",
			quote: "MXN",
			repoFunc: func(ctx context.Context, job *Job) (*Job, error) {
				return nil, errDB
			},
			wantError:  errDB,
			queueCount: 0,
		},
		{
			name:  "error adding job to queue",
			base:  "USD",
			quote: "MXN",
			repoFunc: func(ctx context.Context, job *Job) (*Job, error) {
				return job, nil
			},
			queueFunc: func(job *Job) error {
				return errQueue
			},
			wantError:  errQueue,
			queueCount: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockQuoteRepository{GetOrCreateJobFunc: tt.repoFunc}
			queue := &MockJobQueue{AddJobFunc: tt.queueFunc}

			svc := Service{
				jobQueue:        queue,
				quoteRepository: repo,
				newID:           func() uuid.UUID { return NewJobUUID },
			}

			result, err := svc.UpdateQuote(t.Context(), tt.base, tt.quote)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("got err: %v, want err: %v", err, tt.wantError)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}
			if result.ID != tt.wantId {
				t.Fatalf("got id: %s, want id: %s", result.ID, tt.wantId)
			}

			if queue.Counter != tt.queueCount {
				t.Fatalf("got jobs: %d, want jobs: %d", queue.Counter, tt.queueCount)
			}
		})
	}
}

func TestGetQuoteByID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		id        uuid.UUID
		want      *model.QuoteResult
		repoFunc  func(ctx context.Context, id uuid.UUID) (*model.QuoteResult, error)
		wantError error
	}{
		{
			name: "got quote by id",
			id:   ExistingJobUUID,
			want: &model.QuoteResult{
				ID:         ExistingJobUUID,
				Base:       "USD",
				Quote:      "MXN",
				Rate:       new(float64(20.12)),
				Status:     "DONE",
				FinishedAt: &finishedAt,
				CreatedAt:  &createdAt,
			},
			repoFunc: func(ctx context.Context, id uuid.UUID) (*model.QuoteResult, error) {
				return &model.QuoteResult{
					ID:         ExistingJobUUID,
					Base:       "USD",
					Quote:      "MXN",
					Rate:       new(float64(20.12)),
					Status:     "DONE",
					FinishedAt: &finishedAt,
					CreatedAt:  &createdAt,
				}, nil
			},
			wantError: nil,
		},
		{
			name: "error db",
			id:   ExistingJobUUID,
			want: nil,
			repoFunc: func(ctx context.Context, id uuid.UUID) (*model.QuoteResult, error) {
				return nil, errDB
			},
			wantError: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockQuoteRepository{GetQuoteByIDFunc: tt.repoFunc}
			queue := &MockJobQueue{}

			svc := Service{
				jobQueue:        queue,
				quoteRepository: repo,
				newID:           func() uuid.UUID { return NewJobUUID },
			}

			result, err := svc.GetQuoteByID(t.Context(), tt.id)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("got err: %v, want err: %v", err, tt.wantError)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(result, tt.want) {
				t.Fatalf("got model result: %v, want: %v", &result, &tt.want)
			}
		})
	}
}

func TestGetLatestQuote(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		base      string
		quote     string
		want      *model.QuoteResult
		repoFunc  func(ctx context.Context, base, quote string) (*model.QuoteResult, error)
		wantError error
	}{
		{
			name:  "got latest quote",
			base:  "USD",
			quote: "MXN",
			want: &model.QuoteResult{
				ID:         ExistingJobUUID,
				Base:       "USD",
				Quote:      "MXN",
				Rate:       new(float64(20.12)),
				Status:     "DONE",
				FinishedAt: &finishedAt,
				CreatedAt:  &createdAt,
			},
			repoFunc: func(ctx context.Context, base, quote string) (*model.QuoteResult, error) {
				return &model.QuoteResult{
					ID:         ExistingJobUUID,
					Base:       "USD",
					Quote:      "MXN",
					Rate:       new(float64(20.12)),
					Status:     "DONE",
					FinishedAt: &finishedAt,
					CreatedAt:  &createdAt,
				}, nil
			},
			wantError: nil,
		},
		{
			name:  "error db",
			base:  "USD",
			quote: "MXN",
			want:  nil,
			repoFunc: func(ctx context.Context, base, quote string) (*model.QuoteResult, error) {
				return nil, errDB
			},
			wantError: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockQuoteRepository{GetLatestQuoteFunc: tt.repoFunc}
			queue := &MockJobQueue{}

			svc := Service{
				jobQueue:        queue,
				quoteRepository: repo,
				newID:           func() uuid.UUID { return NewJobUUID },
			}

			result, err := svc.GetLatestQuote(t.Context(), tt.base, tt.quote)
			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("got err: %v, want err: %v", err, tt.wantError)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !reflect.DeepEqual(result, tt.want) {
				t.Fatalf("got model result: %v, want: %v", &result, &tt.want)
			}
		})
	}
}

func TestRecoverJobs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		repoFunc   func(ctx context.Context) (iter.Seq2[*Job, error], error)
		queueFunc  func(job *Job) error
		wantError  error
		queueCount int
	}{
		{
			name: "job recovery successful",
			repoFunc: func(ctx context.Context) (iter.Seq2[*Job, error], error) {
				return func(yield func(*Job, error) bool) {
					job := Job{
						ID:    ExistingJobUUID,
						Base:  "USD",
						Quote: "MXN",
					}
					yield(&job, nil)
				}, nil
			},
			queueFunc: func(job *Job) error {
				return nil
			},
			wantError:  nil,
			queueCount: 1,
		},
		{
			name: "multiple recovery jobs successful",
			repoFunc: func(ctx context.Context) (iter.Seq2[*Job, error], error) {
				return func(yield func(*Job, error) bool) {
					for range 3 {
						job := Job{
							ID:    ExistingJobUUID,
							Base:  "USD",
							Quote: "MXN",
						}
						if !yield(&job, nil) {
							break
						}
					}
				}, nil
			},
			queueFunc: func(job *Job) error {
				return nil
			},
			wantError:  nil,
			queueCount: 3,
		},
		{
			name: "db error",
			repoFunc: func(ctx context.Context) (iter.Seq2[*Job, error], error) {
				return nil, errDB
			},
			wantError: errDB,
		},
		{
			name: "db error during iterations",
			repoFunc: func(ctx context.Context) (iter.Seq2[*Job, error], error) {
				return func(yield func(*Job, error) bool) {
					if !yield(&Job{ID: ExistingJobUUID, Base: "USD", Quote: "MXN"}, nil) {
						return
					}

					yield(nil, errDB)
				}, nil
			},
			queueFunc:  func(job *Job) error { return nil },
			wantError:  errDB,
			queueCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockQuoteRepository{ListPendingJobsFunc: tt.repoFunc}
			queue := &MockJobQueue{AddJobFunc: tt.queueFunc}

			svc := Service{
				jobQueue:        queue,
				quoteRepository: repo,
			}

			err := svc.RecoverJobs(t.Context())

			if queue.Counter != tt.queueCount {
				t.Fatalf("got jobs: %d, want jobs: %d", queue.Counter, tt.queueCount)
			}

			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("got err: %v, want err: %v", err, tt.wantError)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

		})
	}
}
