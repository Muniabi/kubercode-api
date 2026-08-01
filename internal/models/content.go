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

type Exercise struct {
	ID        primitive.ObjectID `bson:"_id,omitempty" json:"id"`
	ModuleID  primitive.ObjectID `bson:"moduleId" json:"moduleId"`
	TrackID   primitive.ObjectID `bson:"trackId" json:"trackId"`
	Title     string             `bson:"title" json:"title"`
	Type      ExerciseType       `bson:"type" json:"type"`
	SortOrder int                `bson:"sortOrder" json:"sortOrder"`
	DeletedAt *time.Time         `bson:"deletedAt,omitempty" json:"deletedAt,omitempty"`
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
