package matchmaking

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Queue struct {
	R *redis.Client
}

func New(r *redis.Client) *Queue { return &Queue{R: r} }

func key(band string) string { return "mm:queue:" + band }

func (q *Queue) Enqueue(ctx context.Context, band string, userID uuid.UUID) error {
	return q.R.ZAdd(ctx, key(band), redis.Z{Score: float64(time.Now().Unix()), Member: userID.String()}).Err()
}

func (q *Queue) Dequeue(ctx context.Context, band string, userID uuid.UUID) error {
	return q.R.ZRem(ctx, key(band), userID.String()).Err()
}

// DequeueOld takes everyone out of a band's queue who joined it before t.
func (q *Queue) DequeueOld(ctx context.Context, band string, t time.Time) error {
	return q.R.ZRemRangeByScore(ctx, key(band), "-inf", fmt.Sprintf("(%d", t.Unix())).Err()
}

// Waiting is the players looking for an opponent in a band, the longest waiting
// first. They stay in the queue.
func (q *Queue) Waiting(ctx context.Context, band string) ([]uuid.UUID, error) {
	vals, err := q.R.ZRange(ctx, key(band), 0, 20).Result()
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, v := range vals {
		if id, err := uuid.Parse(v); err == nil {
			out = append(out, id)
		}
	}
	return out, nil
}

// WaitedSeconds is how long a player has been in the queue. ok is false if they
// aren't in it.
func (q *Queue) WaitedSeconds(ctx context.Context, band string, userID uuid.UUID) (seconds int, ok bool, err error) {
	sc, err := q.R.ZScore(ctx, key(band), userID.String()).Result()
	if err == redis.Nil {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return int(time.Now().Unix() - int64(sc)), true, nil
}

func EventChannel(matchID uuid.UUID) string { return fmt.Sprintf("match:%s:events", matchID) }

func (q *Queue) Publish(ctx context.Context, matchID uuid.UUID, payload string) error {
	return q.R.Publish(ctx, EventChannel(matchID), payload).Err()
}

func LBKey() string { return "lb:trophies" }

func (q *Queue) SetScore(ctx context.Context, userID uuid.UUID, trophies int) error {
	return q.R.ZAdd(ctx, LBKey(), redis.Z{Score: float64(trophies), Member: userID.String()}).Err()
}

func (q *Queue) RebuildLB(ctx context.Context, scores map[string]int) error {
	pipe := q.R.Pipeline()
	pipe.Del(ctx, LBKey())
	for id, t := range scores {
		pipe.ZAdd(ctx, LBKey(), redis.Z{Score: float64(t), Member: id})
	}
	_, err := pipe.Exec(ctx)
	return err
}
