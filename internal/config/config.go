package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port             string
	CORSOrigins      []string
	MongoURI         string
	MongoDB          string
	JWTAccessSecret  string
	JWTRefreshSecret string
	AccessTTL        time.Duration
	RefreshTTL       time.Duration
	CookieSecure     bool
	SeedOnBoot       bool
	RedisURL         string
	Judge0URL        string
	Judge0Token      string
	RunnerWorkers    int
}

func Load() Config {
	port := getenv("PORT", "4000")
	originsRaw := getenv(
		"CORS_ORIGINS",
		"http://localhost:3001,http://localhost:3002,http://localhost:3003",
	)

	parts := strings.Split(originsRaw, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			origins = append(origins, p)
		}
	}

	workers := 2
	if v := getenv("RUNNER_WORKERS", "2"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			workers = n
		}
	}

	return Config{
		Port:             port,
		CORSOrigins:      origins,
		MongoURI:         getenv("MONGODB_URI", "mongodb://127.0.0.1:27018"),
		MongoDB:          getenv("MONGODB_DB", "kubercode"),
		JWTAccessSecret:  getenv("JWT_ACCESS_SECRET", "dev-access-secret-change-me"),
		JWTRefreshSecret: getenv("JWT_REFRESH_SECRET", "dev-refresh-secret-change-me"),
		AccessTTL:        parseDuration(getenv("ACCESS_TTL", "1h"), time.Hour),
		RefreshTTL:       parseDuration(getenv("REFRESH_TTL", "168h"), 168*time.Hour),
		CookieSecure:     strings.EqualFold(getenv("COOKIE_SECURE", "false"), "true"),
		SeedOnBoot:       strings.EqualFold(getenv("SEED_ON_BOOT", "true"), "true"),
		RedisURL:         getenv("REDIS_URL", "redis://127.0.0.1:6379"),
		Judge0URL:        getenv("JUDGE0_URL", ""),
		Judge0Token:      getenv("JUDGE0_TOKEN", ""),
		RunnerWorkers:    workers,
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func parseDuration(raw string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return d
}
