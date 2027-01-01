package db

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"src/config"
)

var (
	vectorEnabled   bool
	vectorDimension int = 768
)

// GetVectorDimension returns the configured vector embedding dimension.
func GetVectorDimension() int {
	cfg := config.Get()
	if cfg != nil {
		if cfg.Database.Postgres.VectorDimension > 0 {
			return cfg.Database.Postgres.VectorDimension
		}
		if cfg.Ollama.EmbeddingDimension > 0 {
			return cfg.Ollama.EmbeddingDimension
		}
	}
	return 768
}

// InitVectorDB checks for the pgvector extension (PostgreSQL) or initializes SQLite embeddings table.
func InitVectorDB() {
	dbMu.RLock()
	enabled := dbEnabled
	backend := dbBackend
	sDB := sqliteDB
	pPool := pgPool
	dbMu.RUnlock()

	if !enabled {
		return
	}

	if backend == "sqlite" && sDB != nil {
		schema := `
		CREATE TABLE IF NOT EXISTS page_embeddings (
			url TEXT PRIMARY KEY,
			embedding TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		`
		_, err := sDB.Exec(schema)
		dbMu.Lock()
		if err != nil {
			vectorEnabled = false
			dbMu.Unlock()
			log.Printf("[Database] SQLite page_embeddings table initialization notice: %v", err)
			return
		}
		vectorEnabled = true
		dbMu.Unlock()
		log.Println("[Database] SQLite embeddings table initialized successfully.")
		return
	}

	if backend == "postgres" && pPool != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, err := pPool.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS vector;")
		if err != nil {
			dbMu.Lock()
			vectorEnabled = false
			dbMu.Unlock()
			log.Printf("[Database] pgvector extension not available/supported: %v. Semantic search is DISABLED.", err)
			return
		}

		dim := GetVectorDimension()
		dbMu.Lock()
		vectorDimension = dim
		dbMu.Unlock()

		schema := fmt.Sprintf(`
		CREATE TABLE IF NOT EXISTS page_embeddings (
			url TEXT PRIMARY KEY,
			embedding VECTOR(%d) NOT NULL,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_page_embeddings_cosine ON page_embeddings USING hnsw (embedding vector_cosine_ops);
		`, dim)
		_, err = pPool.Exec(ctx, schema)
		if err != nil {
			dbMu.Lock()
			vectorEnabled = false
			dbMu.Unlock()
			log.Printf("[Database] Failed to initialize PostgreSQL page_embeddings table: %v. Semantic search is DISABLED.", err)
			return
		}

		// Dynamically handle vector dimension alteration/migration if existing table dimension differs
		var existingDim int
		err = pPool.QueryRow(ctx, `
			SELECT atttypmod 
			FROM pg_attribute 
			WHERE attrelid = 'page_embeddings'::regclass AND attname = 'embedding'
		`).Scan(&existingDim)
		if err == nil && existingDim > 0 && existingDim != dim {
			log.Printf("[Database] Migrating page_embeddings vector dimension from %d to %d", existingDim, dim)
			_, _ = pPool.Exec(ctx, "DROP INDEX IF EXISTS idx_page_embeddings_cosine;")
			alterQuery := fmt.Sprintf("ALTER TABLE page_embeddings ALTER COLUMN embedding TYPE VECTOR(%d);", dim)
			if _, aErr := pPool.Exec(ctx, alterQuery); aErr != nil {
				log.Printf("[Database] Notice on vector dimension migration: %v", aErr)
			}
			_, _ = pPool.Exec(ctx, "CREATE INDEX IF NOT EXISTS idx_page_embeddings_cosine ON page_embeddings USING hnsw (embedding vector_cosine_ops);")
		}

		dbMu.Lock()
		vectorEnabled = true
		dbMu.Unlock()
		log.Printf("[Database] PostgreSQL pgvector semantic embeddings table initialized successfully (dimension: %d).", dim)
	}
}

// SavePageEmbedding stores the vector embedding for a page in SQLite or PostgreSQL.
func SavePageEmbedding(targetURL string, embedding []float32) {
	dbMu.RLock()
	enabled := dbEnabled && vectorEnabled
	backend := dbBackend
	sDB := sqliteDB
	pPool := pgPool
	vecDim := vectorDimension
	dbMu.RUnlock()

	if !enabled || len(embedding) == 0 {
		return
	}

	if backend == "sqlite" && sDB != nil {
		embJSON, err := json.Marshal(embedding)
		if err != nil {
			return
		}
		_, err = sDB.Exec(`
			INSERT INTO page_embeddings (url, embedding, created_at)
			VALUES (?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(url) DO UPDATE SET
				embedding = excluded.embedding,
				created_at = CURRENT_TIMESTAMP
		`, targetURL, string(embJSON))
		if err != nil {
			log.Printf("[Database] SQLite failed to save embedding for %s: %v", targetURL, err)
		}
		return
	}

	if backend == "postgres" && pPool != nil {
		if vecDim > 0 && len(embedding) != vecDim {
			log.Printf("[Database] Skipping embedding for %s: dimension mismatch (got %d, expected %d)", targetURL, len(embedding), vecDim)
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		_, err := pPool.Exec(ctx, `
			INSERT INTO page_embeddings (url, embedding, created_at)
			VALUES ($1, $2::vector, CURRENT_TIMESTAMP)
			ON CONFLICT (url) DO UPDATE
			SET embedding = EXCLUDED.embedding, created_at = CURRENT_TIMESTAMP
		`, targetURL, formatPgVectorLiteral(embedding))

		if err != nil {
			log.Printf("[Database] PostgreSQL failed to save embedding for %s: %v", targetURL, err)
		}
	}
}

func formatPgVectorLiteral(vec []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(v), 'f', -1, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}
