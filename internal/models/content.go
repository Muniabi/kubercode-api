package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

type Difficulty string

const (
	DifficultyBeginner     Difficulty = "beginner"
	DifficultyIntermediate Difficulty = "intermediate"
	DifficultyAdvanced     Difficulty = "advanced"
)

type TrackResourceEmbedded struct {
	Title string `bson:"title" json:"title"`
	URL   string `bson:"url" json:"url"`
	Note  string `bson:"note" json:"note"`
}

type Track struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	Slug        string             `bson:"slug" json:"slug"`
	Title       string             `bson:"title" json:"title"`
	Description string             `bson:"description" json:"description"`
	Icon        string             `bson:"icon" json:"icon"`
	Color       string             `bson:"color" json:"color"`
	Border      string             `bson:"border" json:"border"`
	Difficulty  Difficulty         `bson:"difficulty" json:"difficulty"`
	Tags        []string           `bson:"tags" json:"tags"`
	HoursLabel  string             `bson:"hoursLabel" json:"hoursLabel"`
	SortOrder   int                `bson:"sortOrder" json:"sortOrder"`
	Published   bool               `bson:"published" json:"published"`

	Tagline      string `bson:"tagline" json:"tagline"`
	Overview     string `bson:"overview" json:"overview"`
	UsedFor      string `bson:"usedFor" json:"usedFor"`
	CompanyStory string `bson:"companyStory" json:"companyStory"`
	Motivation   string `bson:"motivation" json:"motivation"`

	ModulesCount  int `bson:"modulesCount" json:"modulesCount"`
	ExerciseCount int `bson:"exerciseCount" json:"exerciseCount"`

	DeletedAt *time.Time `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
	CreatedAt time.Time  `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time  `bson:"updatedAt" json:"updatedAt"`
}

type Module struct {
	ID          primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	TrackID     primitive.ObjectID `bson:"trackId" json:"trackId"`
	Key         string             `bson:"key" json:"key"`
	Title       string             `bson:"title" json:"title"`
	Description string             `bson:"description" json:"description"`
	SortOrder   int                `bson:"sortOrder" json:"sortOrder"`
	DeletedAt   *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
	CreatedAt   time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt   time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type ExerciseType string

const (
	ExerciseTutorial ExerciseType = "tutorial"
	ExercisePractice ExerciseType = "practice"
)

type TestCase struct {
	ID    string `bson:"id" json:"id"`
	Label string `bson:"label" json:"label"`
	Code  string `bson:"code" json:"code"`
}

type ExerciseMaterial struct {
	Title string `bson:"title" json:"title"`
	URL   string `bson:"url" json:"url"`
	Note  string `bson:"note,omitempty" json:"note,omitempty"`
}

type Exercise struct {
	ID               primitive.ObjectID  `bson:"_id,omitempty" json:"id"`
	ModuleID         primitive.ObjectID  `bson:"moduleId" json:"moduleId"`
	TrackID          primitive.ObjectID  `bson:"trackId" json:"trackId"`
	Title            string              `bson:"title" json:"title"`
	Type             ExerciseType        `bson:"type" json:"type"`
	SortOrder        int                 `bson:"sortOrder" json:"sortOrder"`
	Description      string              `bson:"description,omitempty" json:"description,omitempty"`
	Article          string              `bson:"article,omitempty" json:"article,omitempty"`
	Example          string              `bson:"example,omitempty" json:"example,omitempty"`
	VideoURL         string              `bson:"videoUrl,omitempty" json:"videoUrl,omitempty"`
	Materials        []ExerciseMaterial  `bson:"materials,omitempty" json:"materials,omitempty"`
	Language         string              `bson:"language,omitempty" json:"language,omitempty"`
	StarterCode      string              `bson:"starterCode,omitempty" json:"starterCode,omitempty"`
	SolutionFileName string              `bson:"solutionFileName,omitempty" json:"solutionFileName,omitempty"`
	Tests            []TestCase          `bson:"tests,omitempty" json:"tests,omitempty"`
	Hints            []string            `bson:"hints,omitempty" json:"hints,omitempty"`
	Points           int                 `bson:"points,omitempty" json:"points,omitempty"`
	DeletedAt        *time.Time          `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
	CreatedAt        time.Time           `bson:"createdAt" json:"createdAt"`
	UpdatedAt        time.Time           `bson:"updatedAt" json:"updatedAt"`
}

type UserExerciseProgress struct {
	ID            primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID        primitive.ObjectID `bson:"userId" json:"userId"`
	TrackID       primitive.ObjectID `bson:"trackId" json:"trackId"`
	ExerciseID    primitive.ObjectID `bson:"exerciseId" json:"exerciseId"`
	Status        string             `bson:"status" json:"status"`
	Code          string             `bson:"code,omitempty" json:"code,omitempty"`
	PointsAwarded int                `bson:"pointsAwarded,omitempty" json:"pointsAwarded,omitempty"`
	UpdatedAt     time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type TrackEnrollment struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	UserID    primitive.ObjectID `bson:"userId" json:"userId"`
	TrackID   primitive.ObjectID `bson:"trackId" json:"trackId"`
	Status    string             `bson:"status" json:"status"`
	Points    int                `bson:"points,omitempty" json:"points,omitempty"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time          `bson:"updatedAt" json:"updatedAt"`
}

type Resource struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	TrackID   primitive.ObjectID `bson:"trackId" json:"trackId"`
	Title     string             `bson:"title" json:"title"`
	URL       string             `bson:"url" json:"url"`
	Note      string             `bson:"note" json:"note"`
	SortOrder int                `bson:"sortOrder" json:"sortOrder"`
	DeletedAt *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	UpdatedAt time.Time          `bson:"updatedAt" json:"updatedAt"`
}
