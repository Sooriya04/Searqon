package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"src/config"
	"src/models"
)

func TestSQLiteDatabaseOperations(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon_db_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test_searqon.db")

	cfg := config.DefaultConfig()
	cfg.Database.Enabled = true
	cfg.Database.Type = "sqlite"
	cfg.Database.SQLite.Path = dbPath
	cfg.Redis.Enabled = false

	initSQLite(dbPath)
	defer CloseDB()

	if !DbEnabled() {
		t.Fatalf("expected DB to be enabled")
	}
	if GetBackend() != "sqlite" {
		t.Fatalf("expected backend 'sqlite', got '%s'", GetBackend())
	}
	if stats := sqliteDB.Stats(); stats.MaxOpenConnections != 4 {
		t.Fatalf("expected MaxOpenConnections=4, got %d", stats.MaxOpenConnections)
	}

	// 1. Test Search Cache
	testResults := []models.SearchResult{
		{
			Title:   "Searqon Intelligence",
			URL:     "https://searqon.local",
			Snippet: "Deep search and scraping engine",
			Source:  "test",
		},
	}
	embedding := []float32{0.1, 0.2, 0.3, 0.9}
	SaveSearchCacheWithEmbedding("golang intelligence", testResults, "searxng", embedding)

	cached, provider, found := GetSearchCache("golang intelligence")
	if !found {
		t.Fatalf("expected to find cached search results")
	}
	if provider != "searxng" {
		t.Fatalf("expected provider 'searxng', got '%s'", provider)
	}
	if len(cached) != 1 || cached[0].Title != "Searqon Intelligence" {
		t.Fatalf("unexpected cached results: %+v", cached)
	}

	// 1b. Test Semantic Cache Near-Match
	nearEmbedding := []float32{0.1, 0.2, 0.31, 0.89}
	semResults, semProvider, sim, semFound := GetSemanticSearchCache("golang ai agent intelligence", nearEmbedding, 0.92)
	if !semFound {
		t.Fatalf("expected semantic cache near match to be found")
	}
	if semProvider != "searxng" {
		t.Fatalf("expected provider 'searxng', got '%s'", semProvider)
	}
	if sim < 0.92 {
		t.Fatalf("expected similarity >= 0.92, got %f", sim)
	}
	if len(semResults) != 1 || semResults[0].Title != "Searqon Intelligence" {
		t.Fatalf("unexpected semantic cached results: %+v", semResults)
	}

	// Dissimilar query should NOT match
	dissimilarEmbedding := []float32{0.9, -0.2, 0.0, 0.1}
	_, _, _, dissFound := GetSemanticSearchCache("completely different topic", dissimilarEmbedding, 0.92)
	if dissFound {
		t.Fatalf("expected dissimilar query not to match semantic cache")
	}

	// 2. Test Scrape Cache
	scrapeTime := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC).Format(time.RFC3339)
	scrapeRes := models.ScrapeResult{
		URL:         "https://example.com/test",
		Title:       "Test Page",
		Content:     "This is full text content for extraction verification.",
		Markdown:    "# Test Page\n\nThis is full text content.",
		WordCount:   8,
		Scraped:     true,
		StatusCode:  200,
		ContentType: "text/html",
		ContentHash: "a1b2c3d4e5f67890abcdef1234567890abcdef1234567890abcdef1234567890",
		ScrapedAt:   scrapeTime,
	}
	SaveScrapeCache(scrapeRes)

	cachedScrape, foundScrape := GetScrapeCache("https://example.com/test")
	if !foundScrape {
		t.Fatalf("expected to find cached scrape result")
	}
	if cachedScrape.Title != "Test Page" || cachedScrape.WordCount != 8 {
		t.Fatalf("unexpected scrape cache result: %+v", cachedScrape)
	}
	if cachedScrape.ContentHash != scrapeRes.ContentHash {
		t.Fatalf("expected content_hash %s, got %s", scrapeRes.ContentHash, cachedScrape.ContentHash)
	}
	if cachedScrape.ScrapedAt != scrapeRes.ScrapedAt {
		t.Fatalf("expected scraped_at %s, got %s", scrapeRes.ScrapedAt, cachedScrape.ScrapedAt)
	}

	// 3. Test Sessions
	err = SaveSessionCookies("example.com", `[{"name":"session_id","value":"xyz123"}]`)
	if err != nil {
		t.Fatalf("failed to save session cookies: %v", err)
	}
	cookies, err := GetSessionCookies("example.com")
	if err != nil {
		t.Fatalf("failed to get session cookies: %v", err)
	}
	if cookies != `[{"name":"session_id","value":"xyz123"}]` {
		t.Fatalf("unexpected cookies: %s", cookies)
	}

	// 4. Test Local Index FTS
	IndexScrapeInFTS("https://example.com/test", "Test Page", "A short description", "This is full text content for extraction verification.")
	// Re-indexing the same URL must not duplicate results
	IndexScrapeInFTS("https://example.com/test", "Test Page Updated", "A short description", "This is full text content for extraction verification.")
	time.Sleep(50 * time.Millisecond)

	ftsResults, err := SearchLocalIndex("extraction verification", 5)
	if err != nil {
		t.Fatalf("failed to search local index: %v", err)
	}
	if len(ftsResults) != 1 {
		t.Fatalf("expected exactly 1 deduplicated result from FTS search, got %d", len(ftsResults))
	}
	if ftsResults[0].URL != "https://example.com/test" {
		t.Fatalf("unexpected FTS result URL: %s", ftsResults[0].URL)
	}
	if ftsResults[0].Title != "Test Page Updated" {
		t.Fatalf("expected updated title in FTS index, got %s", ftsResults[0].Title)
	}
}

func TestSQLiteSchemaMigrationPreExistingDB(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon_migration_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "legacy_searqon.db")

	// Create legacy database lacking content_hash and scraped_at
	legacyDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to create legacy db: %v", err)
	}
	legacySchema := `
	CREATE TABLE scrape_cache (
		url                 TEXT PRIMARY KEY,
		canonical_url       TEXT,
		domain              TEXT NOT NULL DEFAULT 'unknown',
		title               TEXT,
		content             TEXT,
		markdown            TEXT,
		metadata            TEXT DEFAULT '{}',
		structured_data     TEXT DEFAULT 'null',
		word_count          INTEGER DEFAULT 0,
		description         TEXT,
		author              TEXT,
		published_at        DATETIME,
		language            TEXT,
		outbound_links      TEXT DEFAULT '[]',
		status_code         INTEGER,
		content_type        TEXT,
		scraped             INTEGER DEFAULT 1,
		extraction_method   TEXT,
		error_msg           TEXT,
		fetch_duration_ms   INTEGER,
		created_at          DATETIME DEFAULT CURRENT_TIMESTAMP,
		expires_at          DATETIME
	);
	`
	if _, err := legacyDB.Exec(legacySchema); err != nil {
		legacyDB.Close()
		t.Fatalf("failed to create legacy scrape_cache table: %v", err)
	}
	legacyDB.Close()

	// Initialize with Searqon - this triggers initSQLite and migrateSQLiteTables
	initSQLite(dbPath)
	defer CloseDB()

	// Verify columns exist now
	rows, err := sqliteDB.Query("PRAGMA table_info(scrape_cache);")
	if err != nil {
		t.Fatalf("PRAGMA table_info failed: %v", err)
	}
	defer rows.Close()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltValue interface{}
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err == nil {
			cols[name] = true
		}
	}

	if !cols["content_hash"] {
		t.Errorf("migration failed: content_hash column missing")
	}
	if !cols["scraped_at"] {
		t.Errorf("migration failed: scraped_at column missing")
	}

	// Verify SaveScrapeCache works on this migrated DB without error
	nowISO := time.Now().UTC().Format(time.RFC3339)
	res := models.ScrapeResult{
		URL:         "https://migrated.local/article",
		Title:       "Migrated Page",
		Content:     "Content on migrated sqlite table",
		Markdown:    "Content on migrated sqlite table",
		Scraped:     true,
		ContentHash: "hash-legacy-12345",
		ScrapedAt:   nowISO,
	}
	SaveScrapeCache(res)

	got, found := GetScrapeCache("https://migrated.local/article")
	if !found {
		t.Fatalf("expected to find saved scrape cache in migrated table")
	}
	if got.ContentHash != "hash-legacy-12345" {
		t.Errorf("expected ContentHash 'hash-legacy-12345', got '%s'", got.ContentHash)
	}
}

func TestSQLiteConcurrentReaders(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon_wal_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test_wal.db")
	initSQLite(dbPath)
	defer CloseDB()

	stats := sqliteDB.Stats()
	if stats.MaxOpenConnections != 4 {
		t.Fatalf("expected MaxOpenConnections=4, got %d", stats.MaxOpenConnections)
	}

	// Save an item to read concurrently
	res := models.ScrapeResult{
		URL:     "https://concurrent.local/test",
		Title:   "Concurrent Read Test",
		Content: "Concurrent read content",
	}
	SaveScrapeCache(res)

	// Launch concurrent readers
	const numReaders = 8
	errChan := make(chan error, numReaders)
	for i := 0; i < numReaders; i++ {
		go func() {
			_, found := GetScrapeCache("https://concurrent.local/test")
			if !found {
				errChan <- fmt.Errorf("failed to find cache entry in concurrent reader")
				return
			}
			errChan <- nil
		}()
	}

	for i := 0; i < numReaders; i++ {
		if err := <-errChan; err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunCleanup_PrunesExpiredFTS5(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon_db_cleanup_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "test_cleanup.db")
	initSQLite(dbPath)
	defer CloseDB()

	expiredURL := "https://expired.local/test"
	_, err = sqliteDB.Exec(`
		INSERT INTO scrape_cache (url, title, content, expires_at)
		VALUES (?, ?, ?, DATETIME('now', '-10 seconds'))
	`, expiredURL, "Expired Title", "Expired content search query")
	if err != nil {
		t.Fatalf("failed to insert expired record: %v", err)
	}

	IndexScrapeInFTS(expiredURL, "Expired Title", "Expired Description", "Expired content search query")

	results, err := SearchLocalIndex("Expired", 5)
	if err != nil || len(results) == 0 {
		t.Fatalf("expected FTS entry to exist before cleanup, err: %v", err)
	}

	runCleanup()

	resultsAfter, err := SearchLocalIndex("Expired", 5)
	if err != nil {
		t.Fatalf("unexpected error searching FTS after cleanup: %v", err)
	}
	if len(resultsAfter) != 0 {
		t.Fatalf("expected 0 FTS results after cleanup, got %d", len(resultsAfter))
	}
}

func TestPGCleanupSearchCacheQuery_UsesMakeInterval(t *testing.T) {
	if !strings.Contains(pgCleanupSearchCacheQuery, "make_interval(secs => $1)") {
		t.Fatalf("expected pgCleanupSearchCacheQuery to use make_interval(secs => $1), got: %s", pgCleanupSearchCacheQuery)
	}
	if strings.Contains(pgCleanupSearchCacheQuery, "::interval") {
		t.Fatalf("pgCleanupSearchCacheQuery must not cast Go duration string with ::interval: %s", pgCleanupSearchCacheQuery)
	}
	if searchCacheTTL.Seconds() <= 0 {
		t.Fatalf("expected positive searchCacheTTL.Seconds(), got %v", searchCacheTTL.Seconds())
	}
}

func TestVectorDB_ConcurrentSaveAndInitNoRace(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon-vec-race-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	initSQLite(filepath.Join(tmpDir, "vec.db"))
	defer CloseDB()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			InitVectorDB()
			SavePageEmbedding(fmt.Sprintf("https://example.com/p/%d", idx), []float32{0.1, 0.2, 0.3})
		}(i)
	}
	wg.Wait()
}

func TestGetSemanticSearchCache_DiskFallbackSingleMatch(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon-sem-cache-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	initSQLite(filepath.Join(tmpDir, "sem.db"))
	defer CloseDB()

	emb := []float32{0.8, 0.6, 0.0}
	SaveSearchCacheWithEmbedding("disk sem query", []models.SearchResult{{Title: "Disk Hit", URL: "https://example.com"}}, "searxng", emb)
	// Clear in-memory cache to force SQLite path
	searchMemoryCache.Delete("disk sem query")

	res, prov, sim, ok := GetSemanticSearchCache("different wording", []float32{0.8, 0.6, 0.0}, 0.95)
	if !ok || prov != "searxng" || sim < 0.99 || len(res) != 1 || res[0].Title != "Disk Hit" {
		t.Fatalf("unexpected semantic cache disk hit: ok=%v prov=%q sim=%f res=%+v", ok, prov, sim, res)
	}
}

func TestFormatPgVectorLiteral(t *testing.T) {
	got := formatPgVectorLiteral([]float32{0.1, -0.25, 3})
	if got != "[0.1,-0.25,3]" {
		t.Fatalf("expected [0.1,-0.25,3], got %q", got)
	}
	if empty := formatPgVectorLiteral(nil); empty != "[]" {
		t.Fatalf("expected [], got %q", empty)
	}
}

func TestSaveScrapeCache_SQLiteStoresUTCExpiresAt(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon-utc-cache-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	initSQLite(filepath.Join(tmpDir, "utc.db"))
	defer CloseDB()

	SaveScrapeCache(models.ScrapeResult{
		URL:     "https://example.com/utc-test",
		Title:   "UTC Test",
		Content: "hello",
		Scraped: true,
	})

	var expiresAtStr string
	if err := sqliteDB.QueryRow(`SELECT CAST(expires_at AS TEXT) FROM scrape_cache WHERE url = ?`, "https://example.com/utc-test").Scan(&expiresAtStr); err != nil {
		t.Fatalf("scan expires_at failed: %v", err)
	}
	if _, err := time.Parse("2006-01-02 15:04:05", expiresAtStr); err != nil {
		t.Fatalf("expected SQLite UTC timestamp format 2006-01-02 15:04:05, got %q (%v)", expiresAtStr, err)
	}
	if _, ok := GetScrapeCache("https://example.com/utc-test"); !ok {
		t.Fatalf("expected GetScrapeCache to hit newly saved UTC row")
	}
}

func TestSaveSearchCache_SkipsMemoryCacheWhenPersistentDBEnabled(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon-mem-skip-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	initSQLite(filepath.Join(tmpDir, "mem.db"))
	defer CloseDB()

	searchMemoryCache.Delete("persistent-only-query")
	SaveSearchCacheWithEmbedding("persistent-only-query", []models.SearchResult{{Title: "R", URL: "https://example.com"}}, "searxng", nil)
	if _, loaded := searchMemoryCache.Load("persistent-only-query"); loaded {
		t.Fatalf("expected searchMemoryCache not to be populated when sqlite backend is active")
	}
}

func TestSearchLocalIndex_LikeFallbackEscapesWildcardsAndFiltersExpired(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "searqon-index-like-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	initSQLite(filepath.Join(tmpDir, "idx.db"))
	defer CloseDB()

	SaveScrapeCache(models.ScrapeResult{
		URL:     "https://example.com/fresh",
		Title:   "Fresh Page",
		Content: "plain text without percent",
		Scraped: true,
	})
	// Insert expired row directly containing literal "%"
	_, err = sqliteDB.Exec(`
		INSERT INTO scrape_cache (url, title, content, scraped, expires_at)
		VALUES ('https://example.com/expired', '100% Expired', 'c++ % expired', 1, '2000-01-01 00:00:00')
	`)
	if err != nil {
		t.Fatalf("insert expired row failed: %v", err)
	}

	// "%" triggers FTS5 syntax error -> LIKE fallback; escaped "%" must not match fresh row, and expired row must be filtered
	res, err := SearchLocalIndex("%", 10)
	if err != nil {
		t.Fatalf("SearchLocalIndex failed: %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("expected 0 results for wildcard '%%' query, got %+v", res)
	}
}
