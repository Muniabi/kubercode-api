package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const QueueKey = "kubercode:run_jobs"

type RedisQueue struct {
	Client *redis.Client
}

func Connect(redisURL string) (*RedisQueue, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		// allow host:port
		opt = &redis.Options{Addr: redisURL}
	}
	client := redis.NewClient(opt)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return &RedisQueue{Client: client}, nil
}

func (q *RedisQueue) Enqueue(ctx context.Context, jobID string) error {
	return q.Client.LPush(ctx, QueueKey, jobID).Err()
}

func (q *RedisQueue) Dequeue(ctx context.Context, timeout time.Duration) (string, error) {
	res, err := q.Client.BRPop(ctx, timeout, QueueKey).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if len(res) < 2 {
		return "", nil
	}
	return res[1], nil
}

func (q *RedisQueue) Close() error {
	return q.Client.Close()
}
