package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Muniabi/kubercode-api/internal/auth"
	"github.com/Muniabi/kubercode-api/internal/db"
	"github.com/Muniabi/kubercode-api/internal/models"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuthHandler struct {
	Store *db.Store
	Auth  *auth.Service
}

type credentialsBody struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var body credentialsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	password := body.Password
	if email == "" || len(password) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password (min 8) required"})
		return
	}
	name := strings.TrimSpace(body.DisplayName)
	if name == "" {
		name = strings.Split(email, "@")[0]
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not hash password"})
		return
	}

	now := time.Now().UTC()
	user := models.User{
		Email:        email,
		PasswordHash: hash,
		DisplayName:  name,
		Role:         models.RoleStudent,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	res, err := h.Store.Users.InsertOne(ctx, user)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "email already registered"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create user"})
		return
	}
	user.ID = res.InsertedID.(primitive.ObjectID)

	if err := h.issueSession(c, user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue tokens"})
		return
	}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var body credentialsBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}
	email := strings.TrimSpace(strings.ToLower(body.Email))
	if email == "" || body.Password == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email and password required"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var user models.User
	err := h.Store.Users.FindOne(ctx, bson.M{"email": email}).Decode(&user)
	if err != nil || !auth.CheckPassword(user.PasswordHash, body.Password) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid email or password"})
		return
	}
	if user.DeletedAt != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "account disabled"})
		return
	}

	if err := h.issueSession(c, user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not issue tokens"})
		return
	}
}

func (h *AuthHandler) Logout(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	if raw, err := c.Cookie(auth.RefreshCookieName); err == nil && raw != "" {
		_, _ = h.Store.Tokens.UpdateOne(ctx,
			bson.M{"tokenHash": auth.HashToken(raw), "revoked": false},
			bson.M{"$set": bson.M{"revoked": true}},
		)
	}

	h.Auth.ClearAuthCookies(c)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	raw, err := c.Cookie(auth.RefreshCookieName)
	if err != nil || raw == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "no refresh token"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	hash := auth.HashToken(raw)
	var stored models.RefreshToken
	err = h.Store.Tokens.FindOne(ctx, bson.M{
		"tokenHash": hash,
		"revoked":   false,
		"expiresAt": bson.M{"$gt": time.Now().UTC()},
	}).Decode(&stored)
	if err != nil {
		h.Auth.ClearAuthCookies(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid refresh token"})
		return
	}

	_, _ = h.Store.Tokens.UpdateOne(ctx,
		bson.M{"_id": stored.ID},
		bson.M{"$set": bson.M{"revoked": true}},
	)

	var user models.User
	if err := h.Store.Users.FindOne(ctx, bson.M{"_id": stored.UserID}).Decode(&user); err != nil {
		h.Auth.ClearAuthCookies(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
		return
	}
	if user.DeletedAt != nil {
		h.Auth.ClearAuthCookies(c)
		c.JSON(http.StatusForbidden, gin.H{"error": "account disabled"})
		return
	}

	if err := h.issueSession(c, user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not rotate tokens"})
		return
	}
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	var user models.User
	if err := h.Store.Users.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}

	if user.DeletedAt != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": "account disabled"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"authenticated": true,
		"user":          user.Public(),
	})
}

type profileBody struct {
	DisplayName *string `json:"displayName"`
	AvatarURL   *string `json:"avatarUrl"`
}

func (h *AuthHandler) UpdateMe(c *gin.Context) {
	userID, err := auth.UserIDFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	var body profileBody
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body"})
		return
	}

	set := bson.M{"updatedAt": time.Now().UTC()}
	if body.DisplayName != nil {
		name := strings.TrimSpace(*body.DisplayName)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "displayName required"})
			return
		}
		set["displayName"] = name
	}
	if body.AvatarURL != nil {
		set["avatarUrl"] = strings.TrimSpace(*body.AvatarURL)
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	res, err := h.Store.Users.UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$set": set})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	if res.MatchedCount == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	var user models.User
	if err := h.Store.Users.FindOne(ctx, bson.M{"_id": userID}).Decode(&user); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db error"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user.Public()})
}

func (h *AuthHandler) issueSession(c *gin.Context, user models.User) error {
	access, accessExp, err := h.Auth.IssueAccess(user.ID, user.EffectiveRole())
	if err != nil {
		return err
	}
	refreshRaw, refreshHash, refreshExp, err := h.Auth.NewRefreshRaw()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()

	_, err = h.Store.Tokens.InsertOne(ctx, models.RefreshToken{
		UserID:    user.ID,
		TokenHash: refreshHash,
		ExpiresAt: refreshExp,
		CreatedAt: time.Now().UTC(),
		Revoked:   false,
	})
	if err != nil {
		return err
	}

	h.Auth.SetAuthCookies(c, access, refreshRaw, accessExp, refreshExp)

	c.JSON(http.StatusOK, gin.H{
		"ok":            true,
		"access_token":  access,
		"expires_at":    accessExp.UTC().Format(time.RFC3339),
		"user":          user.Public(),
	})
	return nil
}
