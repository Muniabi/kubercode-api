package db

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Store struct {
	Client    *mongo.Client
	DB        *mongo.Database
	Users     *mongo.Collection
	Tokens    *mongo.Collection
	Tracks    *mongo.Collection
	Modules   *mongo.Collection
	Exercises   *mongo.Collection
	Resources   *mongo.Collection
	Progress    *mongo.Collection
	Enrollments *mongo.Collection
	RunJobs     *mongo.Collection
}

func Connect(ctx context.Context, uri, dbName string) (*Store, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}

	database := client.Database(dbName)
	store := &Store{
		Client:    client,
		DB:        database,
		Users:     database.Collection("users"),
		Tokens:    database.Collection("refresh_tokens"),
		Tracks:    database.Collection("tracks"),
		Modules:   database.Collection("modules"),
		Exercises:   database.Collection("exercises"),
		Resources:   database.Collection("resources"),
		Progress:    database.Collection("exercise_progress"),
		Enrollments: database.Collection("track_enrollments"),
		RunJobs:     database.Collection("run_jobs"),
	}

	if err := store.ensureIndexes(ctx); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}

	return store, nil
}

func (s *Store) ensureIndexes(ctx context.Context) error {
	_, err := s.Users.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "email", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("users email index: %w", err)
	}

	_, err = s.Tokens.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "tokenHash", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("refresh tokenHash index: %w", err)
	}

	_, err = s.Tokens.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expiresAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0),
	})
	if err != nil {
		return fmt.Errorf("refresh expiresAt TTL index: %w", err)
	}

	_, err = s.Tracks.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("tracks slug index: %w", err)
	}

	_, err = s.Modules.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "trackId", Value: 1}, {Key: "sortOrder", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("modules trackId index: %w", err)
	}

	_, err = s.Exercises.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "moduleId", Value: 1}, {Key: "sortOrder", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("exercises moduleId index: %w", err)
	}

	_, err = s.Resources.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "trackId", Value: 1}, {Key: "sortOrder", Value: 1}},
	})
	if err != nil {
		return fmt.Errorf("resources trackId index: %w", err)
	}

	_, err = s.Progress.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "userId", Value: 1}, {Key: "exerciseId", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("progress userId_exerciseId index: %w", err)
	}

	_, err = s.Enrollments.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "userId", Value: 1}, {Key: "trackId", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("enrollments userId_trackId index: %w", err)
	}

	_, err = s.RunJobs.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "userId", Value: 1}, {Key: "createdAt", Value: -1}},
	})
	if err != nil {
		return fmt.Errorf("run_jobs userId index: %w", err)
	}
	_, err = s.RunJobs.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "createdAt", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(60 * 60 * 24 * 7), // 7 days
	})
	if err != nil {
		return fmt.Errorf("run_jobs TTL index: %w", err)
	}

	return nil
}

func (s *Store) Close(ctx context.Context) error {
	return s.Client.Disconnect(ctx)
}

func NotDeletedFilter() bson.M {
	return bson.M{
		"$or": []bson.M{
			{"deletedAt": bson.M{"$exists": false}},
			{"deletedAt": nil},
		},
	}
}

func DeletedOnlyFilter() bson.M {
	return bson.M{"deletedAt": bson.M{"$ne": nil}}
}
