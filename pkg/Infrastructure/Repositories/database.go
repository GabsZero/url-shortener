package repositories

import (
	"fmt"
	"log"
	"os"
	"time"

	models "github.com/gabszero/url-shortener/pkg/Infrastructure/Models"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var dbShards []*gorm.DB
var redisInstance *redis.Client

type Repository struct {
}

func (r *Repository) GetDbInstance(shard int) *gorm.DB {
	return dbShards[shard-1]
}

func (r *Repository) GetRedisInstance() *redis.Client {
	return redisInstance
}

// UseConnections replaces the shard and cache connections. StartDatabase uses it,
// and tests use it to plug in in-memory databases.
func UseConnections(shards []*gorm.DB, cache *redis.Client) {
	dbShards = shards
	redisInstance = cache
}

func (r *Repository) StartDatabase() error {
	// In Docker the variables come from env_file, so a missing .env is not an error.
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, reading configuration from the environment")
	}

	shards := []*gorm.DB{}
	for _, shard := range []string{"1", "2"} {
		databaseConnection, err := gorm.Open(mysql.Open(GetConnectionString(shard)), &gorm.Config{})
		if err != nil {
			return fmt.Errorf("shard %s: %w", shard, err)
		}

		if err := databaseConnection.AutoMigrate(&models.Url{}); err != nil {
			return fmt.Errorf("shard %s migration: %w", shard, err)
		}
		shards = append(shards, databaseConnection)
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "cache:6379"
	}

	cache := redis.NewClient(&redis.Options{
		Addr:     redisAddr,
		Password: os.Getenv("REDIS_PASSWORD"),
		DB:       0, // use default DB
		// Fail fast so requests fall back to the database when Redis is down.
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
		MaxRetries:   1,
	})

	UseConnections(shards, cache)
	return nil
}

func GetConnectionString(shard string) string {
	host := os.Getenv("URL_SHORTENER_DATABASE_HOST_" + shard)
	user := os.Getenv("URL_SHORTENER_DATABASE_USER_" + shard)
	password := os.Getenv("URL_SHORTENER_DATABASE_PASSWORD_" + shard)
	database := os.Getenv("URL_SHORTENER_DATABASE_DATABASE_" + shard)
	port := os.Getenv("URL_SHORTENER_DATABASE_PORT_" + shard)
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local", user, password, host, port, database)
}
