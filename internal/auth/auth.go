package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Muniabi/kubercode-api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"golang.org/x/crypto/bcrypt"
)

const (
	AccessCookieName  = "access_token"
	RefreshCookieName = "refresh_token"
	ContextUserIDKey  = "userID"
	ContextRoleKey    = "userRole"
)

type TokenPair struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

type AccessClaims struct {
	UserID string `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type Service struct {
	cfg config.Config
}

func NewService(cfg config.Config) *Service {
	return &Service{cfg: cfg}
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func RandomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *Service) IssueAccess(userID primitive.ObjectID, role string) (string, time.Time, error) {
	if role == "" {
		role = "student"
	}
	exp := time.Now().UTC().Add(s.cfg.AccessTTL)
	claims := AccessClaims{
		UserID: userID.Hex(),
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			Subject:   userID.Hex(),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString([]byte(s.cfg.JWTAccessSecret))
	return signed, exp, err
}

func (s *Service) ParseAccess(tokenStr string) (*AccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &AccessClaims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(s.cfg.JWTAccessSecret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*AccessClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid access token")
	}
	return claims, nil
}

func (s *Service) NewRefreshRaw() (raw string, hash string, exp time.Time, err error) {
	raw, err = RandomToken()
	if err != nil {
		return "", "", time.Time{}, err
	}
	exp = time.Now().UTC().Add(s.cfg.RefreshTTL)
	return raw, HashToken(raw), exp, nil
}

func (s *Service) SetAuthCookies(c *gin.Context, access, refresh string, accessExp, refreshExp time.Time) {
	secure := s.cfg.CookieSecure
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AccessCookieName,
		Value:    access,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  accessExp,
		MaxAge:   int(time.Until(accessExp).Seconds()),
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    refresh,
		Path:     "/v1/auth",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  refreshExp,
		MaxAge:   int(time.Until(refreshExp).Seconds()),
	})
}

func (s *Service) ClearAuthCookies(c *gin.Context) {
	secure := s.cfg.CookieSecure
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     AccessCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     RefreshCookieName,
		Value:    "",
		Path:     "/v1/auth",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func ExtractBearer(c *gin.Context) string {
	h := c.GetHeader("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (s *Service) AccessFromRequest(c *gin.Context) (string, error) {
	if t := ExtractBearer(c); t != "" {
		return t, nil
	}
	cookie, err := c.Cookie(AccessCookieName)
	if err != nil || cookie == "" {
		return "", errors.New("no access token")
	}
	return cookie, nil
}

func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := s.AccessFromRequest(c)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		claims, err := s.ParseAccess(raw)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Set(ContextUserIDKey, claims.UserID)
		role := claims.Role
		if role == "" {
			role = "student"
		}
		c.Set(ContextRoleKey, role)
		c.Next()
	}
}

func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get(ContextRoleKey)
		if role != "admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "admin only"})
			return
		}
		c.Next()
	}
}

func UserIDFromContext(c *gin.Context) (primitive.ObjectID, error) {
	v, ok := c.Get(ContextUserIDKey)
	if !ok {
		return primitive.NilObjectID, errors.New("no user in context")
	}
	s, _ := v.(string)
	return primitive.ObjectIDFromHex(s)
}

func RoleFromContext(c *gin.Context) string {
	v, _ := c.Get(ContextRoleKey)
	s, _ := v.(string)
	if s == "" {
		return "student"
	}
	return s
}
