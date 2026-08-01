package handlers

import (
	"context"
	"time"

	"github.com/Muniabi/kubercode-api/internal/db"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (h *AdminHandler) recountTrack(ctx context.Context, trackID primitive.ObjectID) {
	modN, _ := h.Store.Modules.CountDocuments(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": trackID}))
	exN, _ := h.Store.Exercises.CountDocuments(ctx, mergeFilter(db.NotDeletedFilter(), bson.M{"trackId": trackID}))
	_, _ = h.Store.Tracks.UpdateOne(ctx, bson.M{"_id": trackID}, bson.M{
		"$set": bson.M{
			"modulesCount":  int(modN),
			"exerciseCount": int(exN),
			"updatedAt":     time.Now().UTC(),
		},
	})
}
