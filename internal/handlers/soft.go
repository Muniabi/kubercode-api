package handlers

import (
	"net/http"

	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func parseObjectID(c *gin.Context, param string) (primitive.ObjectID, bool) {
	id, err := primitive.ObjectIDFromHex(c.Param(param))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return primitive.NilObjectID, false
	}
	return id, true
}

func includeDeleted(c *gin.Context) bool {
	v := c.Query("includeDeleted")
	return v == "1" || v == "true"
}

func listFilter(c *gin.Context) bson.M {
	if includeDeleted(c) {
		return bson.M{}
	}
	return db.NotDeletedFilter()
}

func mergeFilter(base bson.M, extra bson.M) bson.M {
	if len(extra) == 0 {
		return base
	}
	if len(base) == 0 {
		return extra
	}
	return bson.M{"$and": []bson.M{base, extra}}
}
