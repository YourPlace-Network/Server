package db

import (
	"YourPlace/src/core"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
)

const mysqlFollowFeedIndexColumns = "followerAddress(128), followerBlockchain(32), followeeBlockchain(32), followeeAddress(128)"

type MySQL struct {
	database *sql.DB
	dsn      string
}

func (db *MySQL) ensureFileTrackingTables() {
	if db.mysqlTableExists("local_files") &&
		db.mysqlTableExists("local_posts") &&
		db.mysqlTableExists("local_post_files") &&
		db.mysqlTableExists("onchain_base_files") &&
		db.mysqlTableExists("onchain_algorand_files") &&
		db.mysqlTableExists("onchain_ethereum_files") &&
		db.mysqlTableExists("onchain_solana_files") {
		return
	}
	if err := db.createFileTrackingTablesMySQL(); err != nil {
		core.LogDebug("Could not create file tracking tables: " + err.Error())
		return
	}
	if err := db.backfillLegacyFilesMySQL(); err != nil {
		core.LogDebug("Could not backfill legacy files: " + err.Error())
	}
}

func (db *MySQL) Init(dsn string) {
	// DSN == <db-username>:<URL-encoded-password>@tcp(<db-host>:<db-port>)/<db-name>
	startupCtx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db.dsn = dsn
	dsnArgs := dsn + "?charset=utf8mb4&parseTime=true&multiStatements=true"
	initDB, err := sql.Open("mysql", dsnArgs)
	if err != nil || initDB == nil {
		core.LogFatal("Could not open MySQL db: " + err.Error())
		return
	}
	_, err = initDB.ExecContext(startupCtx,
		"CREATE DATABASE "+ // String break to stop IntelliJ static analysis from complaining about SQL dialects
			"IF NOT EXISTS `yourplace`")
	if err != nil {
		core.LogDebug("Could not create database: " + err.Error())
	}
	initDB.Close()
	database, err := sql.Open("mysql", dsnArgs)
	if err != nil || database == nil {
		core.LogFatal("Could not open MySQL db: " + err.Error())
		return
	}
	database.SetMaxOpenConns(50)
	database.SetMaxIdleConns(20)
	database.SetConnMaxLifetime(15 * time.Minute)
	database.SetConnMaxIdleTime(3 * time.Minute)
	db.database = database
	err = db.createTables(startupCtx)
	if err != nil {
		core.LogDebug("Could not create tables: " + err.Error())
	}
	if err := db.RunMigrations(); err != nil {
		core.LogFatal("Schema migration failed: " + err.Error())
		return
	}
}

func (db *MySQL) runSQL(query string) {
	_, err := db.database.Exec(query)
	if err != nil {
		core.LogDebug("Could not run MySQL query: " + query + " - " + err.Error())
	}
}
func (db *MySQL) runParamSQLSelect(query string, params ...interface{}) (*sql.Rows, error) {
	queryUpper := strings.ToUpper(strings.TrimSpace(query))
	timeout := 30 * time.Second
	if strings.Contains(query, "settings") || strings.Contains(query, "meta") {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if strings.HasPrefix(queryUpper, "SELECT") || strings.HasPrefix(queryUpper, "EXPLAIN") || strings.HasPrefix(queryUpper, "WITH") {
		statement, err := db.database.PrepareContext(ctx, query)
		if err != nil {
			if ctx.Err() == context.Canceled {
				return nil, core.LogDebugReturn("Query preparation canceled: " + err.Error())
			}
			return nil, core.LogDebugReturn("Could not prepare MySQL query: " + query + " - " + err.Error())
		}
		defer statement.Close()
		queryCtx := context.Background()
		rows, err := statement.QueryContext(queryCtx, params...)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, core.LogDebugReturn("Query canceled: " + err.Error())
			}
			return nil, core.LogDebugReturn("Could not run MySQL query: " + err.Error())
		}
		return rows, nil
	}
	return nil, core.LogDebugReturn("Invalid sql method")
}
func (db *MySQL) runParamSQLUpdate(query string, params ...interface{}) (sql.Result, error) {
	queryUpper := strings.ToUpper(strings.TrimSpace(query))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if strings.HasPrefix(queryUpper, "SELECT") || strings.HasPrefix(queryUpper, "EXPLAIN") {
		return nil, core.LogDebugReturn("Invalid method for SQL update")
	}
	statement, err := db.database.PrepareContext(ctx, query)
	if err != nil {
		return nil, core.LogDebugReturn("Could not prepare MySQL query: " + query + " - " + err.Error())
	}
	defer statement.Close()
	result, err := statement.ExecContext(ctx, params...)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, core.LogDebugReturn("Query timed out after 15s: " + err.Error())
		}
		return nil, core.LogDebugReturn("Could not run MySQL query: " + query + " - " + err.Error())
	}
	return result, nil
}
func (db *MySQL) getRows(query string) (*sql.Rows, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stmt, err := db.database.PrepareContext(ctx, query)
	if err != nil {
		return nil, core.LogDebugReturn("prepare failed: " + err.Error())
	}
	defer stmt.Close()
	return stmt.QueryContext(ctx)
}
func (db *MySQL) execWithRetry(ctx context.Context, query string, maxRetries int) error {
	if db.database == nil {
		return core.LogDebugReturn("Database connection not initialized")
	}
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			_, err := db.database.ExecContext(ctx, query)
			if err == nil {
				return nil
			}
			lastErr = err
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
		}
	}
	return lastErr
}
func (db *MySQL) withTransaction(fn func(*sql.Tx) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := db.database.BeginTx(ctx, nil)
	if err != nil {
		return core.LogDebugReturn("Begin transaction failed: " + err.Error())
	}
	if err = fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return core.LogDebugReturn(fmt.Sprintf("Rollback failed: %v (original error: %v)", rbErr, err))
		}
		return err
	}
	if err = tx.Commit(); err != nil {
		return core.LogDebugReturn("Commit failed: " + err.Error())
	}
	return nil
}
func (db *MySQL) createTables(ctx context.Context) error {
	if err := createNFTTables(db.database, true); err != nil {
		return err
	}
	tables := map[string]string{
		"auth_expired":           "CREATE TABLE IF NOT EXISTS auth_expired (uuid VARCHAR(255) PRIMARY KEY, status VARCHAR(255))",
		"auth_nonce":             "CREATE TABLE IF NOT EXISTS auth_nonce (nonce VARCHAR(255) PRIMARY KEY, status VARCHAR(255), timestamp BIGINT)",
		"csrf_tokens":            "CREATE TABLE IF NOT EXISTS csrf_tokens (token VARCHAR(255) PRIMARY KEY, expiration BIGINT)",
		"local_files":            "CREATE TABLE IF NOT EXISTS local_files (ownerAddress VARCHAR(255), ownerBlockchain VARCHAR(255), cid VARCHAR(255), fileHash VARCHAR(255), mimeType VARCHAR(255), fileName VARCHAR(1024), size BIGINT, addedDate BIGINT, source VARCHAR(255), state VARCHAR(255), PRIMARY KEY (ownerAddress, ownerBlockchain, cid))",
		"local_posts":            "CREATE TABLE IF NOT EXISTS local_posts (localPostUUID VARCHAR(255) PRIMARY KEY, ownerAddress VARCHAR(255), ownerBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0, payload TEXT)",
		"local_post_files":       "CREATE TABLE IF NOT EXISTS local_post_files (localPostUUID VARCHAR(255), cid VARCHAR(255), PRIMARY KEY (localPostUUID, cid))",
		"login_nonce":            "CREATE TABLE IF NOT EXISTS login_nonce (nonce VARCHAR(512) PRIMARY KEY, domain VARCHAR(255), expiration BIGINT, nonceHash VARCHAR(255))",
		"meta":                   "CREATE TABLE IF NOT EXISTS meta (`key` VARCHAR(255) PRIMARY KEY, value BLOB)",
		"notifications":          "CREATE TABLE IF NOT EXISTS notifications (uid VARCHAR(255) PRIMARY KEY, message TEXT, timestamp BIGINT DEFAULT 0)",
		"user_notification_seen": "CREATE TABLE IF NOT EXISTS user_notification_seen (userAddress VARCHAR(255), userBlockchain VARCHAR(255), lastSeenAt BIGINT DEFAULT 0, PRIMARY KEY (userAddress, userBlockchain))",
		"user_notifications":     "CREATE TABLE IF NOT EXISTS user_notifications (id VARCHAR(255) PRIMARY KEY, userAddress VARCHAR(255), userBlockchain VARCHAR(255), fromAddress VARCHAR(255), fromBlockchain VARCHAR(255), type VARCHAR(255), targetTxHash VARCHAR(255) DEFAULT '', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0, dismissed TINYINT DEFAULT 0, INDEX idx_user_notifications_user (userAddress, userBlockchain), INDEX idx_user_notifications_timestamp (timestamp))",
		"oembed_cache":           "CREATE TABLE IF NOT EXISTS oembed_cache (url VARCHAR(512) PRIMARY KEY, data TEXT, fetchedAt BIGINT DEFAULT 0)",
		"settings":               "CREATE TABLE IF NOT EXISTS settings (`key` VARCHAR(255) PRIMARY KEY, value BLOB)",
		"wallets":                "CREATE TABLE IF NOT EXISTS wallets (publicKey VARCHAR(255), blockchain VARCHAR(255), address VARCHAR(255), encryptedPrivateKey BLOB, isDefault TINYINT DEFAULT 0, PRIMARY KEY (publicKey, blockchain))",
		// Base-specific tables
		"base_indexer_jobs":     "CREATE TABLE IF NOT EXISTS base_indexer_jobs (uuid VARCHAR(255) PRIMARY KEY, headBlock BIGINT, status VARCHAR(255), tailBlock BIGINT, timestamp BIGINT, rps BIGINT DEFAULT 0)",
		"onchain_base_post":     "CREATE TABLE IF NOT EXISTS onchain_base_post (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_base_meta":     "CREATE TABLE IF NOT EXISTS onchain_base_meta (address VARCHAR(255) PRIMARY KEY, avatar TEXT DEFAULT '', banner TEXT DEFAULT '', bot TINYINT DEFAULT 0, colors TEXT DEFAULT '', description TEXT DEFAULT '', ensAvatar TEXT DEFAULT '', ensName VARCHAR(255) DEFAULT '', location VARCHAR(255) DEFAULT '', musicEmbed VARCHAR(255) DEFAULT '', name VARCHAR(255) DEFAULT '', nsfw TINYINT DEFAULT 0, server VARCHAR(255) DEFAULT '', vertical VARCHAR(255) DEFAULT '', website VARCHAR(255) DEFAULT '', addressTimestamp BIGINT DEFAULT 0, avatarTimestamp BIGINT DEFAULT 0, bannerTimestamp BIGINT DEFAULT 0, blockchainTimestamp BIGINT DEFAULT 0, botTimestamp BIGINT DEFAULT 0, colorsTimestamp BIGINT DEFAULT 0, descriptionTimestamp BIGINT DEFAULT 0, ensAvatarTimestamp BIGINT DEFAULT 0, ensNameTimestamp BIGINT DEFAULT 0, locationTimestamp BIGINT DEFAULT 0, musicEmbedTimestamp BIGINT DEFAULT 0, nameTimestamp BIGINT DEFAULT 0, nsfwTimestamp BIGINT DEFAULT 0, serverTimestamp BIGINT DEFAULT 0, verticalTimestamp BIGINT DEFAULT 0, websiteTimestamp BIGINT DEFAULT 0)",
		"onchain_base_block":    "CREATE TABLE IF NOT EXISTS onchain_base_block (txHash VARCHAR(255) PRIMARY KEY, blockerAddress VARCHAR(255), blockerBlockchain VARCHAR(255), blockeeAddress VARCHAR(255), blockeeBlockchain VARCHAR(255), `key` VARCHAR(255), value TEXT, timestamp BIGINT DEFAULT 0)",
		"onchain_base_follow":   "CREATE TABLE IF NOT EXISTS onchain_base_follow (txHash VARCHAR(255) PRIMARY KEY, followerAddress VARCHAR(255), followerBlockchain VARCHAR(255), followeeAddress VARCHAR(255), followeeBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0)",
		"onchain_base_comment":  "CREATE TABLE IF NOT EXISTS onchain_base_comment (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_base_reaction": "CREATE TABLE IF NOT EXISTS onchain_base_reaction (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(255) DEFAULT 'post', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0)",
		"onchain_base_files":    "CREATE TABLE IF NOT EXISTS onchain_base_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
		// Algorand-specific tables
		"algorand_indexer_jobs":     "CREATE TABLE IF NOT EXISTS algorand_indexer_jobs (uuid VARCHAR(255) PRIMARY KEY, headBlock BIGINT, status VARCHAR(255), tailBlock BIGINT, timestamp BIGINT, rps BIGINT DEFAULT 0)",
		"onchain_algorand_post":     "CREATE TABLE IF NOT EXISTS onchain_algorand_post (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_algorand_meta":     "CREATE TABLE IF NOT EXISTS onchain_algorand_meta (address VARCHAR(255) PRIMARY KEY, avatar TEXT DEFAULT '', banner TEXT DEFAULT '', bot TINYINT DEFAULT 0, colors TEXT DEFAULT '', description TEXT DEFAULT '', ensAvatar TEXT DEFAULT '', ensName VARCHAR(255) DEFAULT '', location VARCHAR(255) DEFAULT '', musicEmbed VARCHAR(255) DEFAULT '', name VARCHAR(255) DEFAULT '', nsfw TINYINT DEFAULT 0, server VARCHAR(255) DEFAULT '', vertical VARCHAR(255) DEFAULT '', website VARCHAR(255) DEFAULT '', addressTimestamp BIGINT DEFAULT 0, avatarTimestamp BIGINT DEFAULT 0, bannerTimestamp BIGINT DEFAULT 0, blockchainTimestamp BIGINT DEFAULT 0, botTimestamp BIGINT DEFAULT 0, colorsTimestamp BIGINT DEFAULT 0, descriptionTimestamp BIGINT DEFAULT 0, ensAvatarTimestamp BIGINT DEFAULT 0, ensNameTimestamp BIGINT DEFAULT 0, locationTimestamp BIGINT DEFAULT 0, musicEmbedTimestamp BIGINT DEFAULT 0, nameTimestamp BIGINT DEFAULT 0, nsfwTimestamp BIGINT DEFAULT 0, serverTimestamp BIGINT DEFAULT 0, verticalTimestamp BIGINT DEFAULT 0, websiteTimestamp BIGINT DEFAULT 0)",
		"onchain_algorand_block":    "CREATE TABLE IF NOT EXISTS onchain_algorand_block (txHash VARCHAR(255) PRIMARY KEY, blockerAddress VARCHAR(255), blockerBlockchain VARCHAR(255), blockeeAddress VARCHAR(255), blockeeBlockchain VARCHAR(255), `key` VARCHAR(255), value TEXT, timestamp BIGINT DEFAULT 0)",
		"onchain_algorand_follow":   "CREATE TABLE IF NOT EXISTS onchain_algorand_follow (txHash VARCHAR(255) PRIMARY KEY, followerAddress VARCHAR(255), followerBlockchain VARCHAR(255), followeeAddress VARCHAR(255), followeeBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0)",
		"onchain_algorand_comment":  "CREATE TABLE IF NOT EXISTS onchain_algorand_comment (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_algorand_reaction": "CREATE TABLE IF NOT EXISTS onchain_algorand_reaction (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(255) DEFAULT 'post', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0)",
		"onchain_algorand_files":    "CREATE TABLE IF NOT EXISTS onchain_algorand_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
		// Ethereum-specific tables
		"ethereum_indexer_jobs":     "CREATE TABLE IF NOT EXISTS ethereum_indexer_jobs (uuid VARCHAR(255) PRIMARY KEY, headBlock BIGINT, status VARCHAR(255), tailBlock BIGINT, timestamp BIGINT, rps BIGINT DEFAULT 0)",
		"onchain_ethereum_block":    "CREATE TABLE IF NOT EXISTS onchain_ethereum_block (txHash VARCHAR(255) PRIMARY KEY, blockerAddress VARCHAR(255), blockerBlockchain VARCHAR(255), blockeeAddress VARCHAR(255), blockeeBlockchain VARCHAR(255), `key` VARCHAR(255), value TEXT, timestamp BIGINT DEFAULT 0)",
		"onchain_ethereum_comment":  "CREATE TABLE IF NOT EXISTS onchain_ethereum_comment (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_ethereum_follow":   "CREATE TABLE IF NOT EXISTS onchain_ethereum_follow (txHash VARCHAR(255) PRIMARY KEY, followerAddress VARCHAR(255), followerBlockchain VARCHAR(255), followeeAddress VARCHAR(255), followeeBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0)",
		"onchain_ethereum_meta":     "CREATE TABLE IF NOT EXISTS onchain_ethereum_meta (address VARCHAR(255) PRIMARY KEY, avatar TEXT DEFAULT '', banner TEXT DEFAULT '', bot TINYINT DEFAULT 0, colors TEXT DEFAULT '', description TEXT DEFAULT '', ensAvatar TEXT DEFAULT '', ensName VARCHAR(255) DEFAULT '', location VARCHAR(255) DEFAULT '', musicEmbed VARCHAR(255) DEFAULT '', name VARCHAR(255) DEFAULT '', nsfw TINYINT DEFAULT 0, server VARCHAR(255) DEFAULT '', vertical VARCHAR(255) DEFAULT '', website VARCHAR(255) DEFAULT '', addressTimestamp BIGINT DEFAULT 0, avatarTimestamp BIGINT DEFAULT 0, bannerTimestamp BIGINT DEFAULT 0, blockchainTimestamp BIGINT DEFAULT 0, botTimestamp BIGINT DEFAULT 0, colorsTimestamp BIGINT DEFAULT 0, descriptionTimestamp BIGINT DEFAULT 0, ensAvatarTimestamp BIGINT DEFAULT 0, ensNameTimestamp BIGINT DEFAULT 0, locationTimestamp BIGINT DEFAULT 0, musicEmbedTimestamp BIGINT DEFAULT 0, nameTimestamp BIGINT DEFAULT 0, nsfwTimestamp BIGINT DEFAULT 0, serverTimestamp BIGINT DEFAULT 0, verticalTimestamp BIGINT DEFAULT 0, websiteTimestamp BIGINT DEFAULT 0)",
		"onchain_ethereum_post":     "CREATE TABLE IF NOT EXISTS onchain_ethereum_post (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT)",
		"onchain_ethereum_reaction": "CREATE TABLE IF NOT EXISTS onchain_ethereum_reaction (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(255) DEFAULT 'post', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0)",
		"onchain_ethereum_files":    "CREATE TABLE IF NOT EXISTS onchain_ethereum_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
		"solana_indexer_jobs":       "CREATE TABLE IF NOT EXISTS solana_indexer_jobs (uuid VARCHAR(255) PRIMARY KEY, headBlock BIGINT, status VARCHAR(255), tailBlock BIGINT, timestamp BIGINT, rps BIGINT DEFAULT 0) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_block":      "CREATE TABLE IF NOT EXISTS onchain_solana_block (txHash VARCHAR(255) PRIMARY KEY, blockerAddress VARCHAR(255), blockerBlockchain VARCHAR(255), blockeeAddress VARCHAR(255), blockeeBlockchain VARCHAR(255), `key` VARCHAR(255), value TEXT, timestamp BIGINT DEFAULT 0) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_comment":    "CREATE TABLE IF NOT EXISTS onchain_solana_comment (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_follow":     "CREATE TABLE IF NOT EXISTS onchain_solana_follow (txHash VARCHAR(255) PRIMARY KEY, followerAddress VARCHAR(255), followerBlockchain VARCHAR(255), followeeAddress VARCHAR(255), followeeBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_meta":       "CREATE TABLE IF NOT EXISTS onchain_solana_meta (address VARCHAR(255) PRIMARY KEY, avatar TEXT DEFAULT '', banner TEXT DEFAULT '', bot TINYINT DEFAULT 0, colors TEXT DEFAULT '', description TEXT DEFAULT '', ensAvatar TEXT DEFAULT '', ensName VARCHAR(255) DEFAULT '', location VARCHAR(255) DEFAULT '', musicEmbed VARCHAR(255) DEFAULT '', name VARCHAR(255) DEFAULT '', nsfw TINYINT DEFAULT 0, server VARCHAR(255) DEFAULT '', vertical VARCHAR(255) DEFAULT '', website VARCHAR(255) DEFAULT '', addressTimestamp BIGINT DEFAULT 0, avatarTimestamp BIGINT DEFAULT 0, bannerTimestamp BIGINT DEFAULT 0, blockchainTimestamp BIGINT DEFAULT 0, botTimestamp BIGINT DEFAULT 0, colorsTimestamp BIGINT DEFAULT 0, descriptionTimestamp BIGINT DEFAULT 0, ensAvatarTimestamp BIGINT DEFAULT 0, ensNameTimestamp BIGINT DEFAULT 0, locationTimestamp BIGINT DEFAULT 0, musicEmbedTimestamp BIGINT DEFAULT 0, nameTimestamp BIGINT DEFAULT 0, nsfwTimestamp BIGINT DEFAULT 0, serverTimestamp BIGINT DEFAULT 0, verticalTimestamp BIGINT DEFAULT 0, websiteTimestamp BIGINT DEFAULT 0) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_post":       "CREATE TABLE IF NOT EXISTS onchain_solana_post (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_reaction":   "CREATE TABLE IF NOT EXISTS onchain_solana_reaction (txHash VARCHAR(255) PRIMARY KEY, fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(255) DEFAULT 'post', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
		"onchain_solana_files":      "CREATE TABLE IF NOT EXISTS onchain_solana_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex)) DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin",
	}
	for _, createStatement := range tables {
		err := db.execWithRetry(ctx, createStatement, 3)
		if err != nil {
			return core.LogDebugReturn("Table creation failed: " + err.Error())
		}
	}
	for _, blockchain := range core.ValidNetworks {
		postTable := "onchain_" + blockchain + "_post"
		followTable := "onchain_" + blockchain + "_follow"
		if err := db.migrateCreateIndex("idx_"+postTable+"_timestamp_txhash", postTable, "timestamp, txHash"); err != nil {
			return core.LogDebugReturn("Index creation failed: " + err.Error())
		}
		if err := db.migrateCreateIndex("idx_"+postTable+"_from_timestamp_txhash", postTable, "fromAddress, timestamp, txHash"); err != nil {
			return core.LogDebugReturn("Index creation failed: " + err.Error())
		}
		if err := db.migrateCreateIndex("idx_"+followTable+"_feed", followTable, mysqlFollowFeedIndexColumns); err != nil {
			return core.LogDebugReturn("Index creation failed: " + err.Error())
		}
	}
	return nil
}
func (db *MySQL) getSchemaVersion() int {
	rows, err := db.runParamSQLSelect("SELECT value FROM meta WHERE `key` = ?", "schema_version")
	if err != nil {
		return 0
	}
	defer rows.Close()
	if rows.Next() {
		var versionBytes []byte
		err = rows.Scan(&versionBytes)
		if err != nil {
			return 0
		}
		var version int
		_, err = fmt.Sscanf(string(versionBytes), "%d", &version)
		if err != nil {
			return 0
		}
		return version
	}
	return 0
}
func (db *MySQL) setSchemaVersion(version int) {
	query := "INSERT INTO meta (`key`, value) VALUES (?, ?) ON DUPLICATE KEY UPDATE value = VALUES(value)"
	_, err := db.runParamSQLUpdate(query, "schema_version", fmt.Sprintf("%d", version))
	if err != nil {
		core.LogDebug("Could not set schema version: " + err.Error())
	}
}
func (db *MySQL) RunMigrations() error {
	currentVersion := db.getSchemaVersion()
	targetVersion := SchemaVersion
	if currentVersion == 0 {
		db.setSchemaVersion(targetVersion)
		core.LogDebug(fmt.Sprintf("MySQL: Fresh database initialized at schema version %d", targetVersion))
		return nil
	}
	if currentVersion > targetVersion {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: database schema version (%d) is ahead of binary schema version (%d)", currentVersion, targetVersion))
	}
	if currentVersion == targetVersion {
		core.LogDebug(fmt.Sprintf("MySQL: Database schema is up to date (version %d)", currentVersion))
		return nil
	}
	core.LogDebug(fmt.Sprintf("MySQL: Upgrading database schema from version %d to %d", currentVersion, targetVersion))
	if currentVersion < 2 {
		if err := db.migrateV2MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v2 failed: " + err.Error())
		}
		db.setSchemaVersion(2)
	}
	if currentVersion < 3 {
		if err := db.migrateV3MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v3 failed: " + err.Error())
		}
		db.setSchemaVersion(3)
	}
	if currentVersion < 4 {
		if err := db.migrateV4MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v4 failed: " + err.Error())
		}
		db.setSchemaVersion(4)
	}
	if currentVersion < 5 {
		if err := db.migrateV5MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v5 failed: " + err.Error())
		}
		db.setSchemaVersion(5)
	}
	if currentVersion < 6 {
		if err := db.migrateV6MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v6 failed: " + err.Error())
		}
		db.setSchemaVersion(6)
	}
	if currentVersion < 7 {
		if err := db.migrateV7MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v7 failed: " + err.Error())
		}
		db.setSchemaVersion(7)
	}
	if currentVersion < 8 {
		if err := db.migrateV8MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v8 failed: " + err.Error())
		}
		db.setSchemaVersion(8)
	}
	if currentVersion < 9 {
		if err := db.migrateV9MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v9 failed: " + err.Error())
		}
		db.setSchemaVersion(9)
	}
	if currentVersion < 10 {
		if err := db.migrateV10MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v10 failed: " + err.Error())
		}
		db.setSchemaVersion(10)
	}
	if currentVersion < 11 {
		if err := db.migrateV11MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v11 failed: " + err.Error())
		}
		db.setSchemaVersion(11)
	}
	if currentVersion < 12 {
		if err := db.migrateV12MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v12 failed: " + err.Error())
		}
		db.setSchemaVersion(12)
	}
	if currentVersion < 13 {
		if err := db.migrateV13MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v13 failed: " + err.Error())
		}
		db.setSchemaVersion(13)
	}
	if currentVersion < 14 {
		if err := db.migrateV14MySQL(); err != nil {
			return core.LogDebugReturn("MySQL migration v14 failed: " + err.Error())
		}
		db.setSchemaVersion(14)
	}
	if currentVersion < 15 {
		if err := createNFTTables(db.database, true); err != nil {
			return err
		}
		db.setSchemaVersion(15)
	}
	if currentVersion < 16 {
		if err := db.createTables(context.Background()); err != nil {
			return err
		}
		db.setSchemaVersion(16)
	}
	core.LogDebug(fmt.Sprintf("MySQL: Database schema upgrade completed (now at version %d)", targetVersion))
	return nil
}
func (db *MySQL) migrateV2MySQL() error {
	tables := []string{
		"CREATE TABLE IF NOT EXISTS onchain_comment (txHash VARCHAR(255), blockchain VARCHAR(50), fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT, PRIMARY KEY(txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_algorand_comment (txHash VARCHAR(255), blockchain VARCHAR(50), fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT, PRIMARY KEY(txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_reaction (txHash VARCHAR(255), blockchain VARCHAR(50), fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(50) DEFAULT 'post', reactionType VARCHAR(50) DEFAULT '', timestamp BIGINT DEFAULT 0, PRIMARY KEY(txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_algorand_reaction (txHash VARCHAR(255), blockchain VARCHAR(50), fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(50) DEFAULT 'post', reactionType VARCHAR(50) DEFAULT '', timestamp BIGINT DEFAULT 0, PRIMARY KEY(txHash, blockchain))",
	}
	for _, createStatement := range tables {
		if _, err := db.database.Exec(createStatement); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV3MySQL() error {
	if err := db.migrateAddColumn("onchain_base_meta", "colors", "TEXT"); err != nil {
		return err
	}
	if err := db.migrateAddColumn("onchain_base_meta", "colorsTimestamp", "BIGINT DEFAULT 0"); err != nil {
		return err
	}
	if err := db.migrateAddColumn("onchain_algorand_meta", "colors", "TEXT"); err != nil {
		return err
	}
	if err := db.migrateAddColumn("onchain_algorand_meta", "colorsTimestamp", "BIGINT DEFAULT 0"); err != nil {
		return err
	}
	return nil
}
func (db *MySQL) migrateV4MySQL() error {
	_, err := db.database.Exec("CREATE TABLE IF NOT EXISTS oembed_cache (url VARCHAR(2048) PRIMARY KEY, data TEXT DEFAULT '', fetchedAt BIGINT DEFAULT 0)")
	return err
}
func (db *MySQL) migrateV5MySQL() error {
	columns := []struct {
		table  string
		column string
		def    string
	}{
		{"onchain_algorand_meta", "ensAvatar", "TEXT"},
		{"onchain_algorand_meta", "ensAvatarTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_algorand_meta", "ensName", "TEXT"},
		{"onchain_algorand_meta", "ensNameTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_base_meta", "ensAvatar", "TEXT"},
		{"onchain_base_meta", "ensAvatarTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_base_meta", "ensName", "TEXT"},
		{"onchain_base_meta", "ensNameTimestamp", "BIGINT DEFAULT 0"},
	}
	for _, col := range columns {
		if err := db.migrateAddColumn(col.table, col.column, col.def); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV6MySQL() error {
	tables := []string{
		"CREATE TABLE IF NOT EXISTS ethereum_indexer_jobs (uuid VARCHAR(255) PRIMARY KEY, blockchain VARCHAR(255), headBlock BIGINT, status VARCHAR(255), tailBlock BIGINT, timestamp BIGINT, rps BIGINT DEFAULT 0)",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_block (txHash VARCHAR(255), blockchain VARCHAR(255), blockerAddress VARCHAR(255), blockerBlockchain VARCHAR(255), blockeeAddress VARCHAR(255), blockeeBlockchain VARCHAR(255), `key` VARCHAR(255), value TEXT, timestamp BIGINT DEFAULT 0, PRIMARY KEY (txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_comment (txHash VARCHAR(255), blockchain VARCHAR(255), fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT, PRIMARY KEY(txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_follow (txHash VARCHAR(255), blockchain VARCHAR(255), followerAddress VARCHAR(255), followerBlockchain VARCHAR(255), followeeAddress VARCHAR(255), followeeBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0, PRIMARY KEY (txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_meta (blockchain VARCHAR(255), address VARCHAR(255), avatar TEXT DEFAULT '', banner TEXT DEFAULT '', colors TEXT DEFAULT '', description TEXT DEFAULT '', ensAvatar TEXT DEFAULT '', ensName VARCHAR(255) DEFAULT '', location VARCHAR(255) DEFAULT '', name VARCHAR(255) DEFAULT '', server VARCHAR(255) DEFAULT '', vertical VARCHAR(255) DEFAULT '', website VARCHAR(255) DEFAULT '', addressTimestamp BIGINT DEFAULT 0, avatarTimestamp BIGINT DEFAULT 0, bannerTimestamp BIGINT DEFAULT 0, blockchainTimestamp BIGINT DEFAULT 0, colorsTimestamp BIGINT DEFAULT 0, descriptionTimestamp BIGINT DEFAULT 0, ensAvatarTimestamp BIGINT DEFAULT 0, ensNameTimestamp BIGINT DEFAULT 0, locationTimestamp BIGINT DEFAULT 0, nameTimestamp BIGINT DEFAULT 0, serverTimestamp BIGINT DEFAULT 0, verticalTimestamp BIGINT DEFAULT 0, websiteTimestamp BIGINT DEFAULT 0, PRIMARY KEY(blockchain, address))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_post (txHash VARCHAR(255), blockchain VARCHAR(255), fromAddress VARCHAR(255) DEFAULT '', parentTxHash VARCHAR(255) DEFAULT '', amount DOUBLE DEFAULT 0, timestamp BIGINT DEFAULT 0, data TEXT, PRIMARY KEY(txHash, blockchain))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_reaction (txHash VARCHAR(255), blockchain VARCHAR(255), fromAddress VARCHAR(255) DEFAULT '', targetTxHash VARCHAR(255) DEFAULT '', targetType VARCHAR(255) DEFAULT 'post', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0, PRIMARY KEY(txHash, blockchain))",
	}
	for _, createStatement := range tables {
		if _, err := db.database.Exec(createStatement); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV7MySQL() error {
	columns := []struct {
		table  string
		column string
		def    string
	}{
		{"onchain_algorand_meta", "bot", "TINYINT DEFAULT 0"},
		{"onchain_algorand_meta", "botTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_algorand_meta", "nsfw", "TINYINT DEFAULT 0"},
		{"onchain_algorand_meta", "nsfwTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_base_meta", "bot", "TINYINT DEFAULT 0"},
		{"onchain_base_meta", "botTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_base_meta", "nsfw", "TINYINT DEFAULT 0"},
		{"onchain_base_meta", "nsfwTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_ethereum_meta", "bot", "TINYINT DEFAULT 0"},
		{"onchain_ethereum_meta", "botTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_ethereum_meta", "nsfw", "TINYINT DEFAULT 0"},
		{"onchain_ethereum_meta", "nsfwTimestamp", "BIGINT DEFAULT 0"},
	}
	for _, col := range columns {
		if err := db.migrateAddColumn(col.table, col.column, col.def); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV8MySQL() error {
	tables := []string{
		"CREATE TABLE IF NOT EXISTS user_notifications (id VARCHAR(255) PRIMARY KEY, userAddress VARCHAR(255), userBlockchain VARCHAR(255), fromAddress VARCHAR(255), fromBlockchain VARCHAR(255), type VARCHAR(255), targetTxHash VARCHAR(255) DEFAULT '', reactionType VARCHAR(255) DEFAULT '', timestamp BIGINT DEFAULT 0, dismissed TINYINT DEFAULT 0, INDEX idx_user_notifications_user (userAddress, userBlockchain), INDEX idx_user_notifications_timestamp (timestamp))",
		"CREATE TABLE IF NOT EXISTS user_notification_seen (userAddress VARCHAR(255), userBlockchain VARCHAR(255), lastSeenAt BIGINT DEFAULT 0, PRIMARY KEY (userAddress, userBlockchain))",
	}
	for _, createStatement := range tables {
		if _, err := db.database.Exec(createStatement); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV9MySQL() error {
	columns := []struct {
		table  string
		column string
		def    string
	}{
		{"onchain_algorand_meta", "musicEmbed", "VARCHAR(255) DEFAULT ''"},
		{"onchain_algorand_meta", "musicEmbedTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_base_meta", "musicEmbed", "VARCHAR(255) DEFAULT ''"},
		{"onchain_base_meta", "musicEmbedTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_ethereum_meta", "musicEmbed", "VARCHAR(255) DEFAULT ''"},
		{"onchain_ethereum_meta", "musicEmbedTimestamp", "BIGINT DEFAULT 0"},
	}
	for _, col := range columns {
		if err := db.migrateAddColumn(col.table, col.column, col.def); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV10MySQL() error {
	// Version 10 drops the redundant blockchain column from chain-specific tables.
	// MySQL strategy: ALTER TABLE DROP PRIMARY KEY, DROP COLUMN blockchain, ADD PRIMARY KEY on the remaining column.
	// Data is preserved. Also drops the legacy (unused) generic onchain_comment / onchain_reaction tables.
	// Tables with composite PK (txHash, blockchain) → new PK is (txHash)
	txHashPKTables := []string{
		"onchain_algorand_block",
		"onchain_algorand_comment",
		"onchain_algorand_follow",
		"onchain_algorand_post",
		"onchain_algorand_reaction",
		"onchain_base_block",
		"onchain_base_comment",
		"onchain_base_follow",
		"onchain_base_post",
		"onchain_base_reaction",
		"onchain_ethereum_block",
		"onchain_ethereum_comment",
		"onchain_ethereum_follow",
		"onchain_ethereum_post",
		"onchain_ethereum_reaction",
	}
	for _, table := range txHashPKTables {
		if err := db.migrateRepointPrimaryKey(table, "txHash"); err != nil {
			return err
		}
	}
	// Meta tables with composite PK (blockchain, address) → new PK is (address)
	metaTables := []string{
		"onchain_algorand_meta",
		"onchain_base_meta",
		"onchain_ethereum_meta",
	}
	for _, table := range metaTables {
		if err := db.migrateRepointPrimaryKey(table, "address"); err != nil {
			return err
		}
	}
	// Indexer jobs tables have uuid as PK - just drop the blockchain column
	indexerJobTables := []string{
		"algorand_indexer_jobs",
		"base_indexer_jobs",
		"ethereum_indexer_jobs",
	}
	for _, table := range indexerJobTables {
		if err := db.migrateDropColumn(table, "blockchain"); err != nil {
			return err
		}
	}
	// Drop legacy unused generic tables (never queried in the codebase)
	legacyTables := []string{
		"onchain_comment",
		"onchain_reaction",
	}
	for _, table := range legacyTables {
		if _, err := db.database.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table)); err != nil {
			return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to drop legacy table %s: %s", table, err.Error()))
		}
		core.LogDebug(fmt.Sprintf("MySQL: Dropped legacy table %s", table))
	}
	return nil
}
func (db *MySQL) migrateV11MySQL() error {
	if err := db.createFileTrackingTablesMySQL(); err != nil {
		return err
	}
	return db.backfillLegacyFilesMySQL()
}
func (db *MySQL) migrateV12MySQL() error {
	columns := []struct {
		table  string
		column string
		def    string
	}{
		{"onchain_base_files", "deletedTxHash", "VARCHAR(255) DEFAULT ''"},
		{"onchain_base_files", "deletedTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_algorand_files", "deletedTxHash", "VARCHAR(255) DEFAULT ''"},
		{"onchain_algorand_files", "deletedTimestamp", "BIGINT DEFAULT 0"},
		{"onchain_ethereum_files", "deletedTxHash", "VARCHAR(255) DEFAULT ''"},
		{"onchain_ethereum_files", "deletedTimestamp", "BIGINT DEFAULT 0"},
	}
	for _, col := range columns {
		if err := db.migrateAddColumn(col.table, col.column, col.def); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV13MySQL() error {
	columns := []struct {
		table  string
		column string
	}{
		{"onchain_base_files", "deletedTxHash"},
		{"onchain_base_files", "deletedTimestamp"},
		{"onchain_algorand_files", "deletedTxHash"},
		{"onchain_algorand_files", "deletedTimestamp"},
		{"onchain_ethereum_files", "deletedTxHash"},
		{"onchain_ethereum_files", "deletedTimestamp"},
	}
	for _, col := range columns {
		if err := db.migrateDropColumn(col.table, col.column); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) migrateV14MySQL() error {
	for _, blockchain := range core.ValidNetworks {
		postTable := "onchain_" + blockchain + "_post"
		followTable := "onchain_" + blockchain + "_follow"
		if err := db.migrateCreateIndex("idx_"+postTable+"_timestamp_txhash", postTable, "timestamp, txHash"); err != nil {
			return err
		}
		if err := db.migrateCreateIndex("idx_"+postTable+"_from_timestamp_txhash", postTable, "fromAddress, timestamp, txHash"); err != nil {
			return err
		}
		if err := db.migrateCreateIndex("idx_"+followTable+"_feed", followTable, mysqlFollowFeedIndexColumns); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) createFileTrackingTablesMySQL() error {
	queries := []string{
		"CREATE TABLE IF NOT EXISTS local_files (ownerAddress VARCHAR(255), ownerBlockchain VARCHAR(255), cid VARCHAR(255), fileHash VARCHAR(255), mimeType VARCHAR(255), fileName VARCHAR(1024), size BIGINT, addedDate BIGINT, source VARCHAR(255), state VARCHAR(255), PRIMARY KEY (ownerAddress, ownerBlockchain, cid))",
		"CREATE TABLE IF NOT EXISTS local_posts (localPostUUID VARCHAR(255) PRIMARY KEY, ownerAddress VARCHAR(255), ownerBlockchain VARCHAR(255), timestamp BIGINT DEFAULT 0, payload TEXT)",
		"CREATE TABLE IF NOT EXISTS local_post_files (localPostUUID VARCHAR(255), cid VARCHAR(255), PRIMARY KEY (localPostUUID, cid))",
		"CREATE TABLE IF NOT EXISTS onchain_base_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
		"CREATE TABLE IF NOT EXISTS onchain_algorand_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
		"CREATE TABLE IF NOT EXISTS onchain_ethereum_files (txHash VARCHAR(255), fileIndex BIGINT, fromAddress VARCHAR(255) DEFAULT '', cid VARCHAR(255) DEFAULT '', mimeType VARCHAR(255) DEFAULT '', fileName VARCHAR(1024) DEFAULT '', size BIGINT DEFAULT 0, timestamp BIGINT DEFAULT 0, source VARCHAR(255) DEFAULT '', PRIMARY KEY (txHash, source, fileIndex))",
	}
	for _, query := range queries {
		if _, err := db.database.Exec(query); err != nil {
			return err
		}
	}
	return nil
}
func (db *MySQL) backfillLegacyFilesMySQL() error {
	if !db.mysqlTableExists("files") {
		return nil
	}
	ownerAddress := db.AuthGetServerOwnerAddress()
	ownerBlockchain := db.AuthGetServerOwnerNetwork()
	if ownerAddress != "" && ownerBlockchain != "" {
		rows, err := db.runParamSQLSelect("SELECT fileHash, mimeType, fileName, size, addedDate, COALESCE(cid, ''), COALESCE(fileURL, ''), COALESCE(source, '') FROM files")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var fileHash, mimeType, fileName, cidValue, fileURL, source string
			var size, addedDate int64
			if err = rows.Scan(&fileHash, &mimeType, &fileName, &size, &addedDate, &cidValue, &fileURL, &source); err != nil {
				return err
			}
			cid := legacyCIDFromFields(cidValue, fileURL)
			if cid == "" {
				continue
			}
			state := "staged"
			if cidValue != "" || fileURL != "" {
				state = "publishedLocalCopy"
			}
			if source == "" {
				source = "direct_upload"
			}
			query := `INSERT INTO local_files (ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, addedDate, source, state)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON DUPLICATE KEY UPDATE
					fileHash = VALUES(fileHash),
					mimeType = VALUES(mimeType),
					fileName = VALUES(fileName),
					size = VALUES(size),
					addedDate = VALUES(addedDate),
					source = VALUES(source),
					state = VALUES(state)`
			if _, err = db.runParamSQLUpdate(query, ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, addedDate, source, state); err != nil {
				return err
			}
		}
	}
	if !db.mysqlTableExists("file_txn_hash") {
		return nil
	}
	for _, blockchain := range core.ValidNetworks {
		postTable := "onchain_" + blockchain + "_post"
		commentTable := "onchain_" + blockchain + "_comment"
		if !db.mysqlTableExists(postTable) || !db.mysqlTableExists(commentTable) {
			continue
		}
		query := fmt.Sprintf(`SELECT fth.txHash, f.mimeType, f.fileName, f.size, COALESCE(f.cid, ''), COALESCE(f.fileURL, ''), COALESCE(f.source, ''),
			COALESCE(p.fromAddress, c.fromAddress, ''), COALESCE(p.timestamp, c.timestamp, f.addedDate),
			CASE
				WHEN c.txHash IS NOT NULL THEN 'comment_attachment'
				WHEN p.txHash IS NOT NULL THEN 'post_attachment'
				ELSE 'direct_upload'
			END
			FROM file_txn_hash fth
			INNER JOIN files f ON f.fileUUID = fth.fileUUID
			LEFT JOIN onchain_%s_post p ON p.txHash = fth.txHash
			LEFT JOIN onchain_%s_comment c ON c.txHash = fth.txHash
			WHERE fth.blockchain = ?`, blockchain, blockchain)
		rows, err := db.runParamSQLSelect(query, blockchain)
		if err != nil {
			return err
		}
		fileIndexes := make(map[string]int)
		for rows.Next() {
			var txHash, mimeType, fileName, cidValue, fileURL, storedSource, fromAddress, derivedSource string
			var size, timestamp int64
			if err = rows.Scan(&txHash, &mimeType, &fileName, &size, &cidValue, &fileURL, &storedSource, &fromAddress, &timestamp, &derivedSource); err != nil {
				rows.Close()
				return err
			}
			cid := legacyCIDFromFields(cidValue, fileURL)
			if cid == "" {
				continue
			}
			source := derivedSource
			if source == "" {
				source = storedSource
			}
			if source == "" {
				source = "direct_upload"
			}
			if fromAddress == "" {
				fromAddress = ownerAddress
			}
			key := txHash + ":" + source
			fileIndex := fileIndexes[key]
			fileIndexes[key] = fileIndex + 1
			insertQuery := fmt.Sprintf("INSERT IGNORE INTO onchain_%s_files (txHash, fileIndex, fromAddress, cid, mimeType, fileName, size, timestamp, source) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", blockchain)
			if _, err = db.runParamSQLUpdate(insertQuery, txHash, fileIndex, fromAddress, cid, mimeType, fileName, size, timestamp, source); err != nil {
				rows.Close()
				return err
			}
		}
		rows.Close()
	}
	return nil
}
func (db *MySQL) mysqlTableExists(table string) bool {
	rows, err := db.database.Query("SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?", table)
	if err != nil {
		return false
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err = rows.Scan(&count); err != nil {
			return false
		}
	}
	return count > 0
}
func (db *MySQL) mysqlIndexExists(indexName, table string) bool {
	rows, err := db.database.Query("SELECT COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND INDEX_NAME = ?", table, indexName)
	if err != nil {
		return false
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err = rows.Scan(&count); err != nil {
			return false
		}
	}
	return count > 0
}
func (db *MySQL) migrateCreateIndex(indexName, table, columns string) error {
	if db.mysqlIndexExists(indexName, table) {
		core.LogDebug(fmt.Sprintf("MySQL: Index %s already exists on %s, skipping", indexName, table))
		return nil
	}
	query := fmt.Sprintf("CREATE INDEX %s ON %s (%s)", indexName, table, columns)
	if _, err := db.database.Exec(query); err != nil {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to create index %s on %s: %s", indexName, table, err.Error()))
	}
	core.LogDebug(fmt.Sprintf("MySQL: Created index %s on %s(%s)", indexName, table, columns))
	return nil
}
func (db *MySQL) migrateDropColumn(table, column string) error {
	query := fmt.Sprintf("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '%s' AND COLUMN_NAME = '%s'", table, column)
	rows, err := db.database.Query(query)
	if err != nil {
		return core.LogDebugReturn("MySQL: failed to check column existence: " + err.Error())
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return core.LogDebugReturn("MySQL: failed to scan column count: " + err.Error())
		}
	}
	if count == 0 {
		core.LogDebug(fmt.Sprintf("MySQL: Column %s.%s does not exist, skipping", table, column))
		return nil
	}
	alterQuery := fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s", table, column)
	if _, err := db.database.Exec(alterQuery); err != nil {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to drop column %s from %s: %s", column, table, err.Error()))
	}
	core.LogDebug(fmt.Sprintf("MySQL: Dropped column %s.%s", table, column))
	return nil
}
func (db *MySQL) migrateRepointPrimaryKey(table, newPKColumn string) error {
	// Check if the blockchain column exists (migration already applied if not)
	checkQuery := fmt.Sprintf("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '%s' AND COLUMN_NAME = 'blockchain'", table)
	rows, err := db.database.Query(checkQuery)
	if err != nil {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to check blockchain column on %s: %s", table, err.Error()))
	}
	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			rows.Close()
			return core.LogDebugReturn("MySQL: failed to scan column count: " + err.Error())
		}
	}
	rows.Close()
	if count == 0 {
		core.LogDebug(fmt.Sprintf("MySQL: %s already migrated (no blockchain column), skipping", table))
		return nil
	}
	dropPK := fmt.Sprintf("ALTER TABLE %s DROP PRIMARY KEY, DROP COLUMN blockchain, ADD PRIMARY KEY (%s)", table, newPKColumn)
	if _, err := db.database.Exec(dropPK); err != nil {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to repoint primary key on %s: %s", table, err.Error()))
	}
	core.LogDebug(fmt.Sprintf("MySQL: Repointed primary key on %s to (%s) and dropped blockchain column", table, newPKColumn))
	return nil
}
func (db *MySQL) migrateAddColumn(table, column, definition string) error {
	query := fmt.Sprintf("SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '%s' AND COLUMN_NAME = '%s'", table, column)
	rows, err := db.database.Query(query)
	if err != nil {
		return core.LogDebugReturn("MySQL: failed to check column existence: " + err.Error())
	}
	defer rows.Close()
	var count int
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return core.LogDebugReturn("MySQL: failed to scan column count: " + err.Error())
		}
	}
	if count > 0 {
		core.LogDebug(fmt.Sprintf("MySQL: Column %s.%s already exists, skipping", table, column))
		return nil
	}
	alterQuery := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition)
	if _, err := db.database.Exec(alterQuery); err != nil {
		return core.LogDebugReturn(fmt.Sprintf("MySQL: failed to add column %s to %s: %s", column, table, err.Error()))
	}
	core.LogDebug(fmt.Sprintf("MySQL: Added column %s.%s", table, column))
	return nil
}
func (db *MySQL) ExportSnapshot(exportPath string) error {
	return core.LogDebugReturn("MySQL snapshot export not implemented - use mysqldump instead")
}
func (db *MySQL) ImportSnapshotNoMetadata(importPath string) error {
	return core.LogDebugReturn("MySQL snapshot import not implemented - use mysql import instead")
}
func (db *MySQL) ImportSnapshot(importPath string) error {
	return core.LogDebugReturn("MySQL snapshot import not implemented - use mysql import instead")
}
func (db *MySQL) Ping() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := db.database.PingContext(ctx)
	if err != nil {
		return false
	}
	rows, err := db.runParamSQLSelect("SELECT 1")
	if err != nil {
		return false
	}
	defer rows.Close()
	return true
}
func (db *MySQL) Close() error {
	return db.database.Close()
}

// --- Metadata & Settings --- //
func (db *MySQL) MetaUpdateValue(key string, value string) {
	query := "INSERT INTO meta (`key`, value) VALUES (?, ?) ON DUPLICATE KEY UPDATE value = VALUES(value)"
	_, err := db.runParamSQLUpdate(query, key, value)
	if err != nil {
		core.LogDebug("Meta update failed: " + err.Error())
	}
}
func (db *MySQL) MetaGetValue(key string) string {
	rows, err := db.runParamSQLSelect("SELECT value FROM meta WHERE `key` = ?", key)
	if err != nil {
		core.LogDebug("Could not get meta value, query failed: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value []byte
		err = rows.Scan(&value)
		if err != nil {
			return ""
		}
		return string(value)
	}
	return ""
}
func (db *MySQL) SettingsGetValue(key string) string {
	startupCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	maxRetries := 5
	for i := 0; i < maxRetries; i++ {
		select {
		case <-startupCtx.Done():
			return ""
		default:
			rows, err := db.runParamSQLSelect("SELECT value FROM settings WHERE `key` = ?", key)
			if err != nil {
				if strings.Contains(err.Error(), "context canceled") {
					backoff := time.Duration(1<<uint(i)) * time.Second
					core.LogWarn("Settings query failed, retrying...")
					time.Sleep(backoff)
					continue
				}
				core.LogDebug("Could not get setting value for key: " + key + " - query failed: " + err.Error())
				return ""
			}
			defer rows.Close()
			for rows.Next() {
				var value []byte
				err = rows.Scan(&value)
				if err != nil {
					return ""
				}
				return string(value)
			}
		}
	}
	return ""
}
func (db *MySQL) SettingsUpdateValue(key string, value string) {
	query := "INSERT INTO settings (`key`, value) VALUES (?, ?) ON DUPLICATE KEY UPDATE value = VALUES(value)"
	maxRetries := 5
	for i := 0; i < maxRetries; i++ {
		_, err := db.runParamSQLUpdate(query, key, value)
		if err == nil {
			return
		}
		if strings.Contains(err.Error(), "Lock wait timeout") || strings.Contains(err.Error(), "Deadlock") {
			backoff := time.Duration(100*(1<<uint(i))) * time.Millisecond
			core.LogWarn("Settings update locked, retrying after " + backoff.String() + "...")
			time.Sleep(backoff)
			continue
		}
		core.LogDebug("Settings update failed: " + err.Error())
		return
	}
	core.LogDebug("Settings update failed after " + fmt.Sprint(maxRetries) + " retries")
}
func (db *MySQL) SettingsDeleteValue(key string) error {
	_, err := db.runParamSQLUpdate("DELETE FROM settings WHERE `key` = ?", key)
	if err != nil {
		return core.LogDebugReturn("Could not delete setting: " + err.Error())
	}
	return nil
}

// --- Profile --- //
func (db *MySQL) ProfileGetName(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT name FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile name from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		err = rows.Scan(&name)
		if err != nil {
			core.LogDebug("Could not get profile name from database: " + err.Error())
		}
		return name
	}
	return ""
}
func (db *MySQL) ProfileGetAvatar(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT avatar FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("could not get profile avatar from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var avatar string
		err = rows.Scan(&avatar)
		if err != nil {
			core.LogDebug("could not parse database rows for profile avatar: " + err.Error())
			return ""
		}
		return avatar
	}
	return ""
}
func (db *MySQL) ProfileGetBanner(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT banner FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile banner from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var banner string
		err = rows.Scan(&banner)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile banner")
			return ""
		}
		return banner
	}
	return ""
}
func (db *MySQL) ProfileGetColors(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT COALESCE(colors, '') FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile colors from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var colors string
		err = rows.Scan(&colors)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile colors: " + err.Error())
			return ""
		}
		return colors
	}
	return ""
}
func (db *MySQL) ProfileGetDescription(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT description FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile description from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var description string
		err = rows.Scan(&description)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile description: " + err.Error())
			return ""
		}
		return description
	}
	return ""
}
func (db *MySQL) ProfileGetLocation(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT location FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile location from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var location string
		err = rows.Scan(&location)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile location: " + err.Error())
			return ""
		}
		return location
	}
	return ""
}
func (db *MySQL) ProfileGetMusicEmbed(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT musicEmbed FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile music embed from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var musicEmbed string
		err = rows.Scan(&musicEmbed)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile music embed: " + err.Error())
			return ""
		}
		return musicEmbed
	}
	return ""
}
func (db *MySQL) ProfileGetWebsite(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT website FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile website from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var website string
		err = rows.Scan(&website)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile website: " + err.Error())
			return ""
		}
		return website
	}
	return ""
}
func (db *MySQL) ProfileGetBot(address string, blockchain string) bool {
	query := fmt.Sprintf("SELECT bot FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile bot from database: " + err.Error())
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var bot int
		err = rows.Scan(&bot)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile bot: " + err.Error())
			return false
		}
		return bot == 1
	}
	return false
}
func (db *MySQL) ProfileGetNsfw(address string, blockchain string) bool {
	query := fmt.Sprintf("SELECT nsfw FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile nsfw from database: " + err.Error())
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var nsfw int
		err = rows.Scan(&nsfw)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile nsfw: " + err.Error())
			return false
		}
		return nsfw == 1
	}
	return false
}
func (db *MySQL) ProfileGetVertical(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT vertical FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get profile vertical from database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var vertical string
		err = rows.Scan(&vertical)
		if err != nil {
			core.LogDebug("Could not parse database rows for profile vertical: " + err.Error())
			return ""
		}
		return vertical
	}
	return ""
}
func (db *MySQL) ProfileGetJoinedDate(address string, blockchain string) *int64 {
	var metaAge int64 = 0
	var postAge int64 = 0
	var joinedDate int64 = 0
	query := fmt.Sprintf("SELECT COALESCE(MIN(CASE WHEN blockchainTimestamp > 0 THEN blockchainTimestamp WHEN addressTimestamp > 0 THEN addressTimestamp WHEN nameTimestamp > 0 THEN nameTimestamp WHEN avatarTimestamp > 0 THEN avatarTimestamp WHEN descriptionTimestamp > 0 THEN descriptionTimestamp WHEN locationTimestamp > 0 THEN locationTimestamp WHEN bannerTimestamp > 0 THEN bannerTimestamp WHEN websiteTimestamp > 0 THEN websiteTimestamp WHEN verticalTimestamp > 0 THEN verticalTimestamp WHEN serverTimestamp > 0 THEN serverTimestamp ELSE 0 END), 0) AS min_timestamp FROM onchain_%s_meta WHERE address = ?", blockchain)
	rowsmeta, err := db.runParamSQLSelect(query, address)
	if err == nil {
		if rowsmeta != nil {
			defer rowsmeta.Close()
			for rowsmeta.Next() {
				err = rowsmeta.Scan(&metaAge)
				if err != nil {
					core.LogDebug("Could not parse database rows for profile joined date: " + err.Error())
					return nil
				}
			}
		}
	} else {
		core.LogDebug("Could not parse database rows for profile joined date: " + err.Error())
		return nil
	}
	query2 := fmt.Sprintf("SELECT timestamp FROM onchain_%s_post WHERE fromAddress = ?", blockchain)
	rowsposts, err := db.runParamSQLSelect(query2, address)
	if err == nil {
		if rowsposts != nil {
			defer rowsposts.Close()
			for rowsposts.Next() {
				var newAge int64
				err = rowsposts.Scan(&newAge)
				if err != nil {
					core.LogDebug("Could not get profile joined date from database: " + err.Error())
					return nil
				}
				if newAge < postAge || postAge == 0 {
					postAge = newAge
				}
			}
		}
	} else {
		core.LogDebug("Could not get profile joined date from database: " + err.Error())
		return nil
	}
	if metaAge > 0 && metaAge < postAge {
		joinedDate = metaAge
	} else {
		joinedDate = postAge
	}
	if joinedDate == 0 {
		return nil
	}
	return &joinedDate
}
func (db *MySQL) ProfileGetCommentCount(address string, blockchain string) int64 {
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM onchain_%s_comment WHERE fromAddress = ? AND data IS NOT NULL", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get comment count from database: " + err.Error())
		return 0
	}
	defer rows.Close()
	if rows.Next() {
		err = rows.Scan(&count)
		if err != nil {
			core.LogDebug("Could not scan comment count: " + err.Error())
			return 0
		}
	}
	return count
}
func (db *MySQL) ProfileGetComments(address string, blockchain string, limit int, offset int) []map[string]interface{} {
	var comments []map[string]interface{}
	query := fmt.Sprintf("SELECT txHash, COALESCE(parentTxHash, '') as parentTxHash, timestamp, data FROM onchain_%s_comment WHERE fromAddress = ? AND data IS NOT NULL ORDER BY timestamp DESC LIMIT ? OFFSET ?", blockchain)
	rowsComments, err := db.runParamSQLSelect(query, address, limit, offset)
	if err != nil {
		core.LogDebug("Could not get user comments from database: " + err.Error())
		return nil
	}
	if rowsComments == nil {
		core.LogDebug("No comments found for address: " + address + " on blockchain: " + blockchain)
		return nil
	}
	defer rowsComments.Close()
	for rowsComments.Next() {
		var timestamp uint64
		var txHash, payload, parent string
		err := rowsComments.Scan(&txHash, &parent, &timestamp, &payload)
		if err != nil {
			core.LogDebug("Could not scan database rows for user comments: " + err.Error())
			return nil
		}
		attachments := db.GetPostAttachments(txHash, blockchain)
		commentCount := db.GetCommentCount(txHash, blockchain)
		comment := map[string]interface{}{
			"resultType":   "profile comment",
			"txHash":       txHash,
			"parent":       parent,
			"timestamp":    timestamp,
			"payload":      payload,
			"blockchain":   blockchain,
			"address":      address,
			"commentCount": commentCount,
		}
		if attachments != nil {
			comment["attachments"] = attachments
		}
		comments = append(comments, comment)
	}
	return comments
}
func (db *MySQL) ProfileGetPostCount(address string, blockchain string) int64 {
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM onchain_%s_post WHERE fromAddress = ? AND data IS NOT NULL", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not get post count from database: " + err.Error())
		return 0
	}
	defer rows.Close()
	if rows.Next() {
		err = rows.Scan(&count)
		if err != nil {
			core.LogDebug("Could not scan post count: " + err.Error())
			return 0
		}
	}
	return count
}
func (db *MySQL) ProfileGetPosts(address string, blockchain string, limit int, offset int) []map[string]interface{} {
	var posts []map[string]interface{}
	query := fmt.Sprintf("SELECT txHash, COALESCE(parentTxHash, '') as parentTxHash, timestamp, data FROM onchain_%s_post WHERE fromAddress = ? AND data IS NOT NULL ORDER BY timestamp DESC LIMIT ? OFFSET ?", blockchain)
	rowsPosts, err := db.runParamSQLSelect(query, address, limit, offset)
	if err != nil {
		core.LogDebug("Could not get user posts from database: " + err.Error())
		return nil
	}
	if rowsPosts == nil {
		core.LogDebug("No posts found for address: " + address + " on blockchain: " + blockchain)
		return nil
	}
	defer rowsPosts.Close()
	for rowsPosts.Next() {
		var timestamp uint64
		var txHash, payload, parent string
		err := rowsPosts.Scan(&txHash, &parent, &timestamp, &payload)
		if err != nil {
			core.LogDebug("Could not scan database rows for user posts: " + err.Error())
			return nil
		}
		attachments := db.GetPostAttachments(txHash, blockchain)
		commentCount := db.GetCommentCount(txHash, blockchain)
		post := map[string]interface{}{
			"resultType":   "profile post",
			"txHash":       txHash,
			"parent":       parent,
			"timestamp":    timestamp,
			"payload":      payload,
			"blockchain":   blockchain,
			"address":      address,
			"commentCount": commentCount,
		}
		if attachments != nil {
			post["attachments"] = attachments
		}
		posts = append(posts, post)
	}
	return posts
}
func (db *MySQL) ProfileGetFollowerCount(address string, blockchain string) *int64 {
	var postCount int64 = 0
	query := fmt.Sprintf("SELECT COUNT(*) FROM onchain_%s_follow WHERE followeeAddress = ? AND followeeBlockchain = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address, blockchain)
	if err != nil {
		core.LogDebug("Could not get follower count from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		err = rows.Scan(&postCount)
		if err != nil {
			core.LogDebug("Could not parse database rows for follower count: " + err.Error())
			return nil
		}
	}
	return &postCount
}
func (db *MySQL) ProfileGetFollowingCount(address string, blockchain string) *int64 {
	var postCount int64 = 0
	query := fmt.Sprintf("SELECT COUNT(*) FROM onchain_%s_follow WHERE followerAddress = ? AND followerBlockchain = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address, blockchain)
	if err != nil {
		core.LogDebug("Could not get following count from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		err = rows.Scan(&postCount)
		if err != nil {
			core.LogDebug("Could not parse database rows for following count: " + err.Error())
			return nil
		}
	}
	return &postCount
}
func (db *MySQL) ProfileIsFollower(followeeAddress string, followeeBlockchain string, followerAddress string, followerBlockchain string) bool {
	query := fmt.Sprintf("SELECT COUNT(*) FROM onchain_%s_follow WHERE followeeAddress = ? AND followeeBlockchain = ? AND followerAddress = ? AND followerBlockchain = ?", followeeBlockchain)
	rows, err := db.runParamSQLSelect(query, followeeAddress, followeeBlockchain, followerAddress, followerBlockchain)
	if err != nil {
		core.LogDebug("Could not get follower status from database: " + err.Error())
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var count int
		err = rows.Scan(&count)
		if err != nil {
			core.LogDebug("Could not parse database rows for follower status: " + err.Error())
			return false
		}
		if count > 0 {
			return true
		}
	}
	return false
}
func (db *MySQL) ProfileGetAddressesWithMissingEnsData(blockchain string) []string {
	var addresses []string
	staleThreshold := time.Now().Unix() - (7 * 24 * 60 * 60)
	query := fmt.Sprintf("SELECT address FROM onchain_%s_meta WHERE ensName IS NULL OR ensName = '' OR ensNameTimestamp IS NULL OR ensNameTimestamp < ? OR ensAvatar IS NULL OR ensAvatar = ''", blockchain)
	rows, err := db.runParamSQLSelect(query, staleThreshold)
	if err != nil {
		core.LogDebug("Could not get addresses with missing ENS data: " + err.Error())
		return addresses
	}
	defer rows.Close()
	for rows.Next() {
		var address string
		if err := rows.Scan(&address); err != nil {
			core.LogDebug("Could not scan address: " + err.Error())
			continue
		}
		addresses = append(addresses, address)
	}
	return addresses
}
func (db *MySQL) ProfileIsEnsDataFresh(address string, blockchain string) bool {
	staleThreshold := time.Now().Unix() - (7 * 24 * 60 * 60)
	query := fmt.Sprintf("SELECT ensNameTimestamp FROM onchain_%s_meta WHERE address = ? AND ensNameTimestamp > ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address, staleThreshold)
	if err != nil {
		return false
	}
	defer rows.Close()
	return rows.Next()
}
func (db *MySQL) ProfileUpdateEnsData(address string, blockchain string, name string, avatar string) {
	now := time.Now().Unix()
	query := fmt.Sprintf("INSERT INTO onchain_%s_meta (address, ensName, ensAvatar, ensNameTimestamp, ensAvatarTimestamp) VALUES (?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE ensName = VALUES(ensName), ensAvatar = VALUES(ensAvatar), ensNameTimestamp = VALUES(ensNameTimestamp), ensAvatarTimestamp = VALUES(ensAvatarTimestamp)", blockchain)
	_, err := db.runParamSQLUpdate(query, address, name, avatar, now, now)
	if err != nil {
		core.LogDebug("Could not update ENS data: " + err.Error())
	}
}
func (db *MySQL) ProfileGetEnsName(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT ensName FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return ""
		}
		return name
	}
	return ""
}
func (db *MySQL) ProfileGetEnsAvatar(address string, blockchain string) string {
	query := fmt.Sprintf("SELECT ensAvatar FROM onchain_%s_meta WHERE address = ?", blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var avatar string
		if err := rows.Scan(&avatar); err != nil {
			return ""
		}
		return avatar
	}
	return ""
}

// --- Search --- //
func (db *MySQL) SearchGetPosts(query string, limit int, offset int) []map[string]interface{} {
	var posts []map[string]interface{}
	var unionParts []string
	search := "%" + query + "%"
	var params []interface{}
	for _, _blockchain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT txHash, COALESCE(parentTxHash, '') as parentHash, timestamp, data, fromAddress, '%s' AS blockchain FROM onchain_%s_post WHERE LOWER(data) LIKE LOWER(?)", _blockchain, _blockchain))
		params = append(params, search)
	}
	params = append(params, limit, offset)
	sqlQuery := fmt.Sprintf("SELECT txHash, parentHash, timestamp, data, fromAddress, blockchain FROM (%s) t ORDER BY timestamp DESC LIMIT ? OFFSET ?", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(sqlQuery, params...)
	if err != nil {
		core.LogDebug("Could not get searched posts from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	type postEntry struct {
		index      int
		txHash     string
		blockchain string
	}
	var postEntries []postEntry
	for rows.Next() {
		var timestamp uint64
		var txHash, parentHash, payload, blockchain, address string
		err := rows.Scan(&txHash, &parentHash, &timestamp, &payload, &address, &blockchain)
		if err != nil {
			core.LogDebug("Could not scan database rows: " + err.Error())
			return nil
		}
		post := map[string]interface{}{
			"resultType": "post",
			"blockchain": blockchain,
			"address":    address,
			"txHash":     txHash,
			"timestamp":  timestamp,
			"payload":    payload,
			"parentHash": parentHash,
		}
		postEntries = append(postEntries, postEntry{index: len(posts), txHash: txHash, blockchain: blockchain})
		posts = append(posts, post)
	}
	if len(postEntries) > 0 {
		for _, pe := range postEntries {
			attachments := db.GetPostAttachments(pe.txHash, pe.blockchain)
			if len(attachments) > 0 {
				posts[pe.index]["attachments"] = attachments
			}
		}
	}
	return posts
}
func (db *MySQL) SearchGetProfiles(query string, limit int, offset int) []map[string]interface{} {
	var profiles []map[string]interface{}
	search := "%" + query + "%"
	searchPrefix := query + "%"
	var unionParts []string
	var params []interface{}
	for _, _blockchain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT address, '%s' AS blockchain FROM onchain_%s_meta WHERE address LIKE ? OR ensName LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ?", _blockchain, _blockchain))
		params = append(params, search, search, search, searchPrefix, searchPrefix+".eth", searchPrefix+".base.eth", searchPrefix+".algo", searchPrefix+".sns", searchPrefix+".sol")
	}
	params = append(params, limit, offset)
	sqlQuery := fmt.Sprintf("SELECT address, blockchain FROM (%s) t GROUP BY address, blockchain LIMIT ? OFFSET ?", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(sqlQuery, params...)
	if err != nil {
		core.LogDebug("Could not get searched profiles from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var address, blockchain string
		err = rows.Scan(&address, &blockchain)
		if err != nil {
			core.LogDebug("Could not parse profiles from database rows: " + err.Error())
			return nil
		}
		profile := map[string]interface{}{
			"resultType": "profile",
			"address":    address,
			"blockchain": blockchain,
		}
		profiles = append(profiles, profile)
	}
	return profiles
}
func (db *MySQL) DiscoverGetPosts(limit int, offset int) ([]map[string]interface{}, error) {
	posts := make([]map[string]interface{}, 0)
	var unionParts []string
	for _, blockchain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT txHash, timestamp, data, fromAddress, '%s' AS blockchain FROM onchain_%s_post WHERE COALESCE(parentTxHash, '') = '' AND data IS NOT NULL", blockchain, blockchain))
	}
	query := fmt.Sprintf("SELECT txHash, timestamp, data, fromAddress, blockchain FROM (%s) t ORDER BY timestamp DESC, blockchain DESC, txHash DESC LIMIT ? OFFSET ?", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var timestamp uint64
		var txHash, payload, address, blockchain string
		err = rows.Scan(&txHash, &timestamp, &payload, &address, &blockchain)
		if err != nil {
			return nil, err
		}
		posts = append(posts, map[string]interface{}{
			"address":    address,
			"blockchain": blockchain,
			"parentHash": "",
			"payload":    payload,
			"resultType": "post",
			"timestamp":  timestamp,
			"txHash":     txHash,
		})
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}
	rows.Close()
	for _, post := range posts {
		txHash := post["txHash"].(string)
		blockchain := post["blockchain"].(string)
		attachments := db.GetPostAttachments(txHash, blockchain)
		if len(attachments) > 0 {
			post["attachments"] = attachments
		}
		post["commentCount"] = db.GetCommentCount(txHash, blockchain)
	}
	return posts, nil
}
func (db *MySQL) DiscoverGetRandomProfiles(limit int) []map[string]interface{} {
	var eligibleParts []string
	var profiles []map[string]interface{}
	var unionParts []string
	for _, _blockchain := range core.ValidNetworks {
		eligibleParts = append(eligibleParts, fmt.Sprintf("SELECT address, '%s' AS blockchain FROM onchain_%s_meta WHERE name <> '' OR ensName <> '' OR avatar <> '' OR ensAvatar <> ''", _blockchain, _blockchain))
		unionParts = append(unionParts, fmt.Sprintf("SELECT fromAddress AS address, '%s' AS blockchain FROM onchain_%s_comment", _blockchain, _blockchain))
		unionParts = append(unionParts, fmt.Sprintf("SELECT followeeAddress AS address, followeeBlockchain AS blockchain FROM onchain_%s_follow", _blockchain))
		unionParts = append(unionParts, fmt.Sprintf("SELECT followerAddress AS address, followerBlockchain AS blockchain FROM onchain_%s_follow", _blockchain))
		unionParts = append(unionParts, fmt.Sprintf("SELECT fromAddress AS address, '%s' AS blockchain FROM onchain_%s_post", _blockchain, _blockchain))
		unionParts = append(unionParts, fmt.Sprintf("SELECT fromAddress AS address, '%s' AS blockchain FROM onchain_%s_reaction", _blockchain, _blockchain))
	}
	sqlQuery := fmt.Sprintf("SELECT address, blockchain FROM (%s) candidates WHERE EXISTS (SELECT 1 FROM (%s) eligible WHERE eligible.address = candidates.address AND eligible.blockchain = candidates.blockchain) GROUP BY address, blockchain ORDER BY RAND() LIMIT ?", strings.Join(unionParts, " UNION ALL "), strings.Join(eligibleParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(sqlQuery, limit)
	if err != nil {
		core.LogDebug("Could not get random profiles from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var address, blockchain string
		err = rows.Scan(&address, &blockchain)
		if err != nil {
			core.LogDebug("Could not parse random profiles from database rows: " + err.Error())
			return nil
		}
		profile := map[string]interface{}{
			"address":    address,
			"blockchain": blockchain,
		}
		profiles = append(profiles, profile)
	}
	return profiles
}
func (db *MySQL) DiscoverGetTopByFollowers(limit int) []map[string]interface{} {
	var profiles []map[string]interface{}
	var unionParts []string
	for _, _blockchain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT followeeAddress, followeeBlockchain FROM onchain_%s_follow", _blockchain))
	}
	sqlQuery := fmt.Sprintf("SELECT followeeAddress, followeeBlockchain, COUNT(*) as follower_count FROM (%s) t GROUP BY followeeAddress, followeeBlockchain ORDER BY follower_count DESC LIMIT ?", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(sqlQuery, limit)
	if err != nil {
		core.LogDebug("Could not get top profiles by followers from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var address, blockchain string
		var followerCount int
		err = rows.Scan(&address, &blockchain, &followerCount)
		if err != nil {
			core.LogDebug("Could not parse top follower profiles from database rows: " + err.Error())
			return nil
		}
		profile := map[string]interface{}{
			"address":       address,
			"blockchain":    blockchain,
			"followerCount": followerCount,
		}
		profiles = append(profiles, profile)
	}
	return profiles
}
func (db *MySQL) DiscoverGetTopByPosts(limit int) []map[string]interface{} {
	var profiles []map[string]interface{}
	var unionParts []string
	for _, _blockchain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT fromAddress, '%s' AS blockchain FROM onchain_%s_post", _blockchain, _blockchain))
	}
	sqlQuery := fmt.Sprintf("SELECT fromAddress, blockchain, COUNT(*) as post_count FROM (%s) t GROUP BY fromAddress, blockchain ORDER BY post_count DESC LIMIT ?", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(sqlQuery, limit)
	if err != nil {
		core.LogDebug("Could not get top profiles by posts from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var address, blockchain string
		var postCount int
		err = rows.Scan(&address, &blockchain, &postCount)
		if err != nil {
			core.LogDebug("Could not parse top post profiles from database rows: " + err.Error())
			return nil
		}
		profile := map[string]interface{}{
			"address":    address,
			"blockchain": blockchain,
			"postCount":  postCount,
		}
		profiles = append(profiles, profile)
	}
	return profiles
}

// --- Auth --- //
func (db *MySQL) AuthGetNonceStatus(nonce string) string {
	rows, err := db.runParamSQLSelect("SELECT status FROM auth_nonce WHERE nonce = ?", nonce)
	if err != nil {
		core.LogDebug("Could not get nonce status from the database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		err = rows.Scan(&value)
		if err != nil {
			core.LogDebug("Could not get the rows from getting the nonce status from the database: " + err.Error())
			return ""
		}
		return value
	}
	return ""
}
func (db *MySQL) AuthUpdateNonce(nonce string, status string) {
	_, err := db.runParamSQLUpdate("INSERT INTO auth_nonce (nonce, status) VALUES (?, ?) ON DUPLICATE KEY UPDATE status = VALUES(status)", nonce, status)
	if err != nil {
		core.LogDebug("Could not update auth nonce in database: " + err.Error())
	}
}
func (db *MySQL) AuthDeleteNonce(nonce string) {
	_, err := db.runParamSQLUpdate("DELETE FROM auth_nonce WHERE nonce = ?", nonce)
	if err != nil {
		core.LogDebug("Could not delete the auth nonce from the database: " + err.Error())
	}
}
func (db *MySQL) AuthExpireCookie(uuid string) {
	_, err := db.runParamSQLUpdate("INSERT INTO auth_expired (uuid, status) VALUES (?, 'expired') ON DUPLICATE KEY UPDATE status = 'expired'", uuid)
	if err != nil {
		core.LogDebug("Could not expire the auth cookie from the database: " + err.Error())
	}
}
func (db *MySQL) AuthGetCookieStatus(uuid string) string {
	rows, err := db.runParamSQLSelect("SELECT status FROM auth_expired WHERE uuid = ?", uuid)
	if err != nil {
		core.LogDebug("Could not get the auth cookie status from the database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		err = rows.Scan(&value)
		if err != nil {
			core.LogDebug("Could not get the rows from the auth cookie status from the database: " + err.Error())
			return ""
		}
		return value
	}
	return ""
}
func (db *MySQL) AuthUpdateLoginNonce(nonce string, domain string, expiration uint64, nonceHash string) {
	query := "INSERT INTO login_nonce (nonce, domain, expiration, nonceHash) VALUES (?, ?, ?, ?) ON DUPLICATE KEY UPDATE nonce = nonce"
	_, err := db.runParamSQLUpdate(query, nonce, domain, expiration, nonceHash)
	if err != nil {
		core.LogDebug("Could not update login_nonce: " + err.Error())
	}
}
func (db *MySQL) AuthGetLoginNonceByHash(nonceHash string) string {
	currentTime := core.GetTimestamp()
	rows, err := db.runParamSQLSelect("SELECT nonce FROM login_nonce WHERE nonceHash = ? AND expiration > ?", nonceHash, currentTime)
	if err != nil {
		core.LogDebug("Could not get login nonce by hash: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var nonce string
		err = rows.Scan(&nonce)
		if err != nil {
			core.LogDebug("Could not scan login nonce: " + err.Error())
			return ""
		}
		return nonce
	}
	return ""
}
func (db *MySQL) AuthDeleteLoginNonce(nonce string) {
	_, err := db.runParamSQLUpdate("DELETE FROM login_nonce WHERE nonce = ?", nonce)
	if err != nil {
		core.LogDebug("Could not delete the login nonce from the database: " + err.Error())
	}
}
func (db *MySQL) AuthExpireLoginNonce() {
	_, err := db.runParamSQLUpdate("DELETE FROM login_nonce WHERE expiration < ?", core.GetTimestamp())
	if err != nil {
		core.LogDebug("Could not delete any expired login nonces from the database: " + err.Error())
	}
}
func (db *MySQL) AuthGetServerOwnerAddress() string {
	rows, err := db.runParamSQLSelect("SELECT value FROM meta WHERE `key` = 'accountAddress' LIMIT 1")
	if err != nil {
		core.LogDebug("Could not get the server owner address from the database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		err = rows.Scan(&value)
		if err != nil {
			core.LogDebug("Could not get the rows from the server owner address from the database: " + err.Error())
			return ""
		}
		return value
	}
	core.LogDebug("Could not get the server owner address from the database - no entry found")
	return ""
}
func (db *MySQL) AuthGetServerOwnerNetwork() string {
	rows, err := db.runParamSQLSelect("SELECT value FROM meta WHERE `key` = 'accountNetwork' LIMIT 1")
	if err != nil {
		core.LogDebug("Could not get the server owner network from the database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		err = rows.Scan(&value)
		if err != nil {
			core.LogDebug("Could not get the rows from the server owner network from the database: " + err.Error())
			return ""
		}
		return value
	}
	core.LogDebug("Could not get the server owner network from the database - no entry found")
	return ""
}

// --- File & IPFS --- //
func (db *MySQL) LocalFileUpsert(ownerAddress string, ownerBlockchain string, fileHash string, cid string, mimeType string, fileName string, size int64, source string, state string) {
	query := `INSERT INTO local_files (ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, addedDate, source, state)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			fileHash = VALUES(fileHash),
			mimeType = VALUES(mimeType),
			fileName = VALUES(fileName),
			size = VALUES(size),
			source = VALUES(source),
			state = VALUES(state)`
	_, err := db.runParamSQLUpdate(query, ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, core.GetTimestamp(), source, state)
	if err != nil {
		core.LogDebug("Could not upsert local file: " + err.Error())
	}
}
func (db *MySQL) LocalFileUpdate(ownerAddress string, ownerBlockchain string, cid string, source string, state string) {
	query := "UPDATE local_files SET source = ?, state = ? WHERE ownerAddress = ? AND ownerBlockchain = ? AND cid = ?"
	_, err := db.runParamSQLUpdate(query, source, state, ownerAddress, ownerBlockchain, cid)
	if err != nil {
		core.LogDebug("Could not update local file: " + err.Error())
	}
}
func (db *MySQL) LocalFileGet(ownerAddress string, ownerBlockchain string, cid string) map[string]interface{} {
	query := `SELECT ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, addedDate, source, state
		FROM local_files WHERE ownerAddress = ? AND ownerBlockchain = ? AND cid = ? LIMIT 1`
	rows, err := db.runParamSQLSelect(query, ownerAddress, ownerBlockchain, cid)
	if err != nil {
		core.LogDebug("Could not fetch local file: " + err.Error())
		return nil
	}
	defer rows.Close()
	if rows.Next() {
		var fileHash, mimeType, fileName, source, state string
		var size, addedDate int64
		var rowOwnerAddress, rowOwnerBlockchain, rowCID string
		if err = rows.Scan(&rowOwnerAddress, &rowOwnerBlockchain, &rowCID, &fileHash, &mimeType, &fileName, &size, &addedDate, &source, &state); err != nil {
			core.LogDebug("Could not scan local file: " + err.Error())
			return nil
		}
		return map[string]interface{}{
			"ownerAddress":    rowOwnerAddress,
			"ownerBlockchain": rowOwnerBlockchain,
			"cid":             rowCID,
			"fileHash":        fileHash,
			"mimeType":        mimeType,
			"fileName":        fileName,
			"size":            size,
			"addedDate":       addedDate,
			"source":          source,
			"state":           state,
		}
	}
	return nil
}
func (db *MySQL) LocalFileGetByOwnerAddress(ownerAddress string, cid string) map[string]interface{} {
	query := `SELECT ownerAddress, ownerBlockchain, cid, fileHash, mimeType, fileName, size, addedDate, source, state
		FROM local_files
		WHERE ownerAddress = ? AND cid = ?
		ORDER BY addedDate DESC
		LIMIT 1`
	rows, err := db.runParamSQLSelect(query, ownerAddress, cid)
	if err != nil {
		core.LogDebug("Could not fetch local file by owner address: " + err.Error())
		return nil
	}
	defer rows.Close()
	if rows.Next() {
		var fileHash, mimeType, fileName, source, state string
		var size, addedDate int64
		var rowOwnerAddress, rowOwnerBlockchain, rowCID string
		if err = rows.Scan(&rowOwnerAddress, &rowOwnerBlockchain, &rowCID, &fileHash, &mimeType, &fileName, &size, &addedDate, &source, &state); err != nil {
			core.LogDebug("Could not scan local file by owner address: " + err.Error())
			return nil
		}
		return map[string]interface{}{
			"ownerAddress":    rowOwnerAddress,
			"ownerBlockchain": rowOwnerBlockchain,
			"cid":             rowCID,
			"fileHash":        fileHash,
			"mimeType":        mimeType,
			"fileName":        fileName,
			"size":            size,
			"addedDate":       addedDate,
			"source":          source,
			"state":           state,
		}
	}
	return nil
}
func (db *MySQL) LocalFileDelete(ownerAddress string, ownerBlockchain string, cid string) {
	linkQuery := "DELETE FROM local_post_files WHERE cid = ?"
	if _, err := db.runParamSQLUpdate(linkQuery, cid); err != nil {
		core.LogDebug("Could not unlink local file from local posts: " + err.Error())
	}
	query := "DELETE FROM local_files WHERE ownerAddress = ? AND ownerBlockchain = ? AND cid = ?"
	if _, err := db.runParamSQLUpdate(query, ownerAddress, ownerBlockchain, cid); err != nil {
		core.LogDebug("Could not delete local file: " + err.Error())
	}
}
func (db *MySQL) LocalFilesGetPrivate(ownerAddress string, ownerBlockchain string) []map[string]interface{} {
	files := []map[string]interface{}{}
	query := `SELECT ownerAddress, ownerBlockchain, cid, mimeType, fileName, size, addedDate, source
		FROM local_files
		WHERE ownerAddress = ? AND ownerBlockchain = ? AND state = 'private'
		ORDER BY addedDate DESC`
	rows, err := db.runParamSQLSelect(query, ownerAddress, ownerBlockchain)
	if err != nil {
		core.LogDebug("Could not fetch private local files: " + err.Error())
		return files
	}
	defer rows.Close()
	for rows.Next() {
		var rowOwnerAddress, rowOwnerBlockchain, cid, mimeType, fileName, source string
		var size, addedDate int64
		if err = rows.Scan(&rowOwnerAddress, &rowOwnerBlockchain, &cid, &mimeType, &fileName, &size, &addedDate, &source); err != nil {
			core.LogDebug("Could not scan private local file: " + err.Error())
			continue
		}
		files = append(files, map[string]interface{}{
			"ownerAddress":    rowOwnerAddress,
			"ownerBlockchain": rowOwnerBlockchain,
			"cid":             cid,
			"mimeType":        mimeType,
			"fileName":        fileName,
			"size":            size,
			"addedDate":       addedDate,
			"source":          source,
			"visibility":      "private",
		})
	}
	return files
}
func (db *MySQL) LocalFilesGetPublished(ownerAddress string, ownerBlockchain string) []map[string]interface{} {
	files := []map[string]interface{}{}
	queryFmt := `SELECT lf.ownerAddress, lf.ownerBlockchain, lf.cid, lf.mimeType, lf.fileName, lf.size, lf.addedDate, lf.source,
			COALESCE((
				SELECT of.txHash
				FROM onchain_%s_files of
				WHERE of.fromAddress = lf.ownerAddress AND of.cid = lf.cid AND of.source = lf.source
				ORDER BY of.timestamp DESC, of.txHash DESC
				LIMIT 1
			), '') AS txHash
		FROM local_files lf
		WHERE lf.ownerAddress = ? AND lf.ownerBlockchain = ? AND lf.state = 'publishedLocalCopy'
		ORDER BY lf.addedDate DESC`
	query := fmt.Sprintf(queryFmt, ownerBlockchain)
	rows, err := db.runParamSQLSelect(query, ownerAddress, ownerBlockchain)
	if err != nil {
		core.LogDebug("Could not fetch published local files: " + err.Error())
		return files
	}
	defer rows.Close()
	for rows.Next() {
		var rowOwnerAddress, rowOwnerBlockchain, cid, mimeType, fileName, source, txHash string
		var size, addedDate int64
		if err = rows.Scan(&rowOwnerAddress, &rowOwnerBlockchain, &cid, &mimeType, &fileName, &size, &addedDate, &source, &txHash); err != nil {
			core.LogDebug("Could not scan published local file: " + err.Error())
			continue
		}
		files = append(files, map[string]interface{}{
			"ownerAddress":    rowOwnerAddress,
			"ownerBlockchain": rowOwnerBlockchain,
			"cid":             cid,
			"mimeType":        mimeType,
			"fileName":        fileName,
			"size":            size,
			"addedDate":       addedDate,
			"source":          source,
			"txHash":          txHash,
			"visibility":      "public",
		})
	}
	return files
}
func (db *MySQL) ProfileGetPublicFiles(address string, blockchain string) []map[string]interface{} {
	files := []map[string]interface{}{}
	query := fmt.Sprintf(`SELECT fromAddress, '%s' AS ownerBlockchain, cid, mimeType, fileName, size, timestamp, source, txHash
		FROM onchain_%s_files
		WHERE fromAddress = ?
		ORDER BY timestamp DESC, txHash DESC, fileIndex ASC`, blockchain, blockchain)
	rows, err := db.runParamSQLSelect(query, address)
	if err != nil {
		core.LogDebug("Could not fetch public files: " + err.Error())
		return files
	}
	defer rows.Close()
	for rows.Next() {
		var rowOwnerAddress, rowOwnerBlockchain, cid, mimeType, fileName, source, txHash string
		var size, addedDate int64
		if err = rows.Scan(&rowOwnerAddress, &rowOwnerBlockchain, &cid, &mimeType, &fileName, &size, &addedDate, &source, &txHash); err != nil {
			core.LogDebug("Could not scan public file: " + err.Error())
			continue
		}
		files = append(files, map[string]interface{}{
			"ownerAddress":    rowOwnerAddress,
			"ownerBlockchain": rowOwnerBlockchain,
			"cid":             cid,
			"mimeType":        mimeType,
			"fileName":        fileName,
			"size":            size,
			"addedDate":       addedDate,
			"source":          source,
			"txHash":          txHash,
			"visibility":      "public",
		})
	}
	return files
}
func (db *MySQL) LocalPostCreate(ownerAddress string, ownerBlockchain string, payload string, attachments []string) string {
	localPostUUID := uuid.New().String()
	query := "INSERT INTO local_posts (localPostUUID, ownerAddress, ownerBlockchain, timestamp, payload) VALUES (?, ?, ?, ?, ?)"
	_, err := db.runParamSQLUpdate(query, localPostUUID, ownerAddress, ownerBlockchain, core.GetTimestamp(), payload)
	if err != nil {
		core.LogDebug("Could not create local post: " + err.Error())
		return ""
	}
	for _, cid := range attachments {
		linkQuery := "INSERT IGNORE INTO local_post_files (localPostUUID, cid) VALUES (?, ?)"
		if _, err = db.runParamSQLUpdate(linkQuery, localPostUUID, cid); err != nil {
			core.LogDebug("Could not link local post attachment: " + err.Error())
			continue
		}
		updateQuery := "UPDATE local_files SET source = 'post_attachment', state = 'private' WHERE ownerAddress = ? AND ownerBlockchain = ? AND cid = ?"
		_, _ = db.runParamSQLUpdate(updateQuery, ownerAddress, ownerBlockchain, cid)
	}
	return localPostUUID
}
func (db *MySQL) LocalPostGetCount(ownerAddress string, ownerBlockchain string) int64 {
	rows, err := db.runParamSQLSelect("SELECT COUNT(*) FROM local_posts WHERE ownerAddress = ? AND ownerBlockchain = ?", ownerAddress, ownerBlockchain)
	if err != nil {
		core.LogDebug("Could not count local posts: " + err.Error())
		return 0
	}
	defer rows.Close()
	var count int64
	if rows.Next() {
		if err = rows.Scan(&count); err != nil {
			core.LogDebug("Could not scan local post count: " + err.Error())
			return 0
		}
	}
	return count
}
func (db *MySQL) LocalPostsGet(ownerAddress string, ownerBlockchain string, limit int, offset int) []map[string]interface{} {
	posts := []map[string]interface{}{}
	query := fmt.Sprintf(`SELECT p.localPostUUID, p.ownerAddress, '%s' AS ownerBlockchain, p.timestamp, p.payload
		FROM local_posts p
		WHERE p.ownerAddress = ? AND p.ownerBlockchain = ?
		ORDER BY p.timestamp DESC
		LIMIT ? OFFSET ?`, ownerBlockchain)
	rows, err := db.runParamSQLSelect(query, ownerAddress, ownerBlockchain, limit, offset)
	if err != nil {
		core.LogDebug("Could not fetch local posts: " + err.Error())
		return posts
	}
	defer rows.Close()
	for rows.Next() {
		var localPostUUID, address, blockchain, payload string
		var timestamp uint64
		if err = rows.Scan(&localPostUUID, &address, &blockchain, &timestamp, &payload); err != nil {
			core.LogDebug("Could not scan local post: " + err.Error())
			continue
		}
		post := map[string]interface{}{
			"resultType":   "local post",
			"txHash":       localPostUUID,
			"timestamp":    timestamp,
			"payload":      payload,
			"blockchain":   blockchain,
			"address":      address,
			"commentCount": int64(0),
			"localPost":    true,
		}
		attachments := db.getLocalPostAttachments(ownerAddress, ownerBlockchain, localPostUUID)
		if len(attachments) > 0 {
			post["attachments"] = attachments
		}
		posts = append(posts, post)
	}
	return posts
}
func (db *MySQL) getLocalPostAttachments(ownerAddress string, ownerBlockchain string, localPostUUID string) [][]interface{} {
	attachments := [][]interface{}{}
	query := `SELECT f.cid, f.mimeType, f.size, f.fileName
		FROM local_post_files pf
		INNER JOIN local_files f ON pf.cid = f.cid
		WHERE pf.localPostUUID = ? AND f.ownerAddress = ? AND f.ownerBlockchain = ?
		ORDER BY f.addedDate ASC`
	rows, err := db.runParamSQLSelect(query, localPostUUID, ownerAddress, ownerBlockchain)
	if err != nil {
		core.LogDebug("Could not fetch local post attachments: " + err.Error())
		return attachments
	}
	defer rows.Close()
	for rows.Next() {
		var cid, mimeType, fileName string
		var size int64
		if err = rows.Scan(&cid, &mimeType, &size, &fileName); err != nil {
			core.LogDebug("Could not scan local post attachment: " + err.Error())
			continue
		}
		attachments = append(attachments, []interface{}{cid, mimeType, size, fileName})
	}
	return attachments
}
func (db *MySQL) OnchainFilesUpsert(txHash string, blockchain string, fromAddr string, source string, timestamp uint64, attachments []Attachment) {
	if len(attachments) == 0 {
		return
	}
	queryFmt := "INSERT IGNORE INTO onchain_%s_files (txHash, fileIndex, fromAddress, cid, mimeType, fileName, size, timestamp, source) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	for fileIndex, attachment := range attachments {
		_, err := db.runParamSQLUpdate(query, txHash, fileIndex, fromAddr, attachment.CID, attachment.MimeType, attachment.FileName, attachment.FileSize, timestamp, source)
		if err != nil {
			core.LogDebug("Could not upsert onchain file: " + err.Error())
		}
	}
}

// --- Indexer --- //
func (db *MySQL) IndexerCreateJob(uuid string, blockchain string) {
	core.LogDebug("IndexerCreateJob(): " + uuid + " - " + blockchain)
	timestamp := core.GetTimestamp()
	queryFmt := "INSERT INTO %s_indexer_jobs (uuid, headBlock, status, tailBlock, timestamp, rps) VALUES (?, 0, 'pending', 0, ?, 0) ON DUPLICATE KEY UPDATE status = VALUES(status), tailBlock = VALUES(tailBlock), timestamp = VALUES(timestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	core.LogDebug("IndexerCreateJob(): " + query)
	_, err := db.runParamSQLUpdate(query, uuid, timestamp)
	if err != nil {
		core.LogDebug("Could not create indexer job in the database: " + err.Error())
	}
}
func (db *MySQL) IndexerGetJobUUID(blockchain string) string {
	queryFmt := "SELECT uuid FROM %s_indexer_jobs"
	query := fmt.Sprintf(queryFmt, blockchain)
	rows, err := db.runParamSQLSelect(query)
	if err != nil {
		core.LogDebug("Could not get the indexer job UUID from the database: " + err.Error())
		return ""
	}
	defer rows.Close()
	for rows.Next() {
		var value string
		err = rows.Scan(&value)
		if err != nil {
			core.LogDebug("Could not get the rows for the indexer job UUID from the database: " + err.Error())
			return ""
		}
		return value
	}
	return ""
}
func (db *MySQL) IndexerGetJobStatus(uuid string) string {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "SELECT status FROM %s_indexer_jobs WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		rows, err := db.runParamSQLSelect(query, uuid)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var value string
			err = rows.Scan(&value)
			if err != nil {
				continue
			}
			return value
		}
	}
	return ""
}
func (db *MySQL) IndexerGetHeadBlock(uuid string) uint64 {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "SELECT headBlock FROM %s_indexer_jobs WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		rows, err := db.runParamSQLSelect(query, uuid)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var value uint64
			err = rows.Scan(&value)
			if err != nil {
				continue
			}
			return value
		}
	}
	return 0
}
func (db *MySQL) IndexerGetTailBlock(uuid string) uint64 {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "SELECT tailBlock FROM %s_indexer_jobs WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		rows, err := db.runParamSQLSelect(query, uuid)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var value uint64
			err = rows.Scan(&value)
			if err != nil {
				continue
			}
			return value
		}
	}
	return 0
}
func (db *MySQL) IndexerGetRunningJobsUUIDs() []string {
	var uuids []string
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "SELECT uuid FROM %s_indexer_jobs WHERE status = 'running'"
		query := fmt.Sprintf(queryFmt, blockchain)
		rows, err := db.getRows(query)
		if err != nil {
			continue
		}
		defer rows.Close()
		for rows.Next() {
			var value string
			err = rows.Scan(&value)
			if err != nil {
				continue
			}
			uuids = append(uuids, value)
		}
	}
	return uuids
}
func (db *MySQL) IndexerUpdateJobStatus(uuid string, status string) {
	timestamp := core.GetTimestamp()
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "UPDATE %s_indexer_jobs SET status = ?, timestamp = ? WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		_, err := db.runParamSQLUpdate(query, status, timestamp, uuid)
		if err != nil {
			core.LogDebug("Could not update the indexer job status in the database: " + err.Error())
		}
	}
}
func (db *MySQL) IndexerUpdateHeadBlock(uuid string, headBlock uint64) {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "UPDATE %s_indexer_jobs SET headBlock = ?, timestamp = ? WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		_, err := db.runParamSQLUpdate(query, headBlock, core.GetTimestamp(), uuid)
		if err != nil {
			core.LogDebug("Could not update the indexer head block in the database: " + err.Error())
		}
	}
}
func (db *MySQL) IndexerUpdateTailBlock(uuid string, tailBlock uint64) {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "UPDATE %s_indexer_jobs SET tailBlock = ?, timestamp = ? WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		_, err := db.runParamSQLUpdate(query, tailBlock, core.GetTimestamp(), uuid)
		if err != nil {
			core.LogDebug("Could not update the indexer tail block in the database: " + err.Error())
		}
	}
}
func (db *MySQL) IndexerUpdateJobSpeed(uuid string, speed uint64) {
	for _, blockchain := range core.ValidNetworks {
		queryFmt := "UPDATE %s_indexer_jobs SET rps = ? WHERE uuid = ?"
		query := fmt.Sprintf(queryFmt, blockchain)
		_, err := db.runParamSQLUpdate(query, speed, uuid)
		if err != nil {
			if strings.Contains(err.Error(), "Lock wait timeout") || strings.Contains(err.Error(), "Deadlock") {
				return
			}
			core.LogDebug("Could not update the indexer job speed in the database: " + err.Error())
		}
	}
}
func (db *MySQL) IndexerAddPost(txHash string, blockchain string, fromAddress string, toAddress string, parentTxHash string, amount uint64, timestamp uint64, data string, blockNumber uint64) {
	queryFmt := "INSERT IGNORE INTO onchain_%s_post (txHash, fromAddress, parentTxHash, amount, timestamp, data) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, txHash, fromAddress, parentTxHash, amount, timestamp, data)
	if err != nil {
		core.LogDebug("Could not add a post from the indexer into the database: " + err.Error())
	}
}
func (db *MySQL) IndexerResetJobs(blockchain string) {
	queryFmt := "UPDATE %s_indexer_jobs SET status = 'pending', headBlock = 0, tailBlock = 0, timestamp = ?"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, core.GetTimestamp())
	if err != nil {
		core.LogDebug("Could not reset the indexer in the database: " + err.Error())
	}
	queryFmt = "DELETE FROM onchain_%s_post"
	query = fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query)
	if err != nil {
		core.LogDebug("Could not clear onchain_" + blockchain + "_post for " + blockchain + ": " + err.Error())
	}
	queryFmt = "DELETE FROM onchain_%s_meta"
	query = fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query)
	if err != nil {
		core.LogDebug("Could not clear onchain_" + blockchain + "_meta for " + blockchain + ": " + err.Error())
	}
	queryFmt = "DELETE FROM onchain_%s_follow WHERE followerBlockchain = ? OR followeeBlockchain = ?"
	query = fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query, blockchain, blockchain)
	if err != nil {
		core.LogDebug("Could not clear onchain_" + blockchain + "_follow for " + blockchain + ": " + err.Error())
	}
	queryFmt = "DELETE FROM onchain_%s_block WHERE blockerBlockchain = ? OR blockeeBlockchain = ?"
	query = fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query, blockchain, blockchain)
	if err != nil {
		core.LogDebug("Could not clear onchain_" + blockchain + "_block for " + blockchain + ": " + err.Error())
	}
	core.LogDebug("Cleared all onchain data for " + blockchain)
}

// --- Onchain Tokenized --- //
func (db *MySQL) getPostAuthor(blockchain string, txHash string) (string, string) {
	queryFmt := "SELECT fromAddress FROM onchain_%s_post WHERE txHash = ? LIMIT 1"
	query := fmt.Sprintf(queryFmt, blockchain)
	rows, err := db.runParamSQLSelect(query, txHash)
	if err != nil {
		return "", ""
	}
	defer rows.Close()
	if rows.Next() {
		var fromAddress string
		if err := rows.Scan(&fromAddress); err != nil {
			return "", ""
		}
		return fromAddress, blockchain
	}
	_ = rows.Close()
	fileQueryFmt := "SELECT fromAddress FROM onchain_%s_files WHERE txHash = ? LIMIT 1"
	fileQuery := fmt.Sprintf(fileQueryFmt, blockchain)
	fileRows, err := db.runParamSQLSelect(fileQuery, txHash)
	if err != nil {
		return "", ""
	}
	defer fileRows.Close()
	if fileRows.Next() {
		var fromAddress string
		if err := fileRows.Scan(&fromAddress); err != nil {
			return "", ""
		}
		return fromAddress, blockchain
	}
	return "", ""
}
func (db *MySQL) OnchainC(txHash string, blockchain string, fromAddr string, parentTxHash string, amount uint64, timestamp uint64, data string) {
	queryFmt := "INSERT IGNORE INTO onchain_%s_comment (txHash, fromAddress, parentTxHash, amount, timestamp, data) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, txHash, fromAddr, parentTxHash, amount, timestamp, data)
	if err != nil {
		core.LogDebug("Could not tokenize the comment in the database: " + err.Error())
	}
	if parentTxHash != "" {
		postAuthor, postBlockchain := db.getPostAuthor(blockchain, parentTxHash)
		if postAuthor != "" && postAuthor != fromAddr {
			notifID := "comment_" + txHash + "_" + blockchain
			db.UserNotificationInsert(notifID, postAuthor, postBlockchain, fromAddr, blockchain, "comment", parentTxHash, "", timestamp)
		}
	}
}
func (db *MySQL) OnchainCA(txHash string, blockchain string, fromAddr string, parentTxHash string, amount uint64, timestamp uint64, data string, attachments []Attachment) {
	queryFmt := "INSERT IGNORE INTO onchain_%s_comment (txHash, fromAddress, parentTxHash, amount, timestamp, data) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	result, err := db.runParamSQLUpdate(query, txHash, fromAddr, parentTxHash, amount, timestamp, data)
	if err != nil {
		core.LogDebug("Could not tokenize the comment in the database: " + err.Error())
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		core.LogDebug("Could not count the comment in the database: " + err.Error())
		return
	}
	if rowsAffected == 0 {
		core.LogDebug("Duplicate comment detected, aborting entry")
		return
	}
	if parentTxHash != "" {
		postAuthor, postBlockchain := db.getPostAuthor(blockchain, parentTxHash)
		if postAuthor != "" && postAuthor != fromAddr {
			notifID := "comment_" + txHash + "_" + blockchain
			db.UserNotificationInsert(notifID, postAuthor, postBlockchain, fromAddr, blockchain, "comment", parentTxHash, "", timestamp)
		}
	}
	db.OnchainFilesUpsert(txHash, blockchain, fromAddr, "comment_attachment", timestamp, attachments)
}
func (db *MySQL) OnchainR(txHash string, blockchain string, fromAddr string, targetTxHash string, targetType string, reactionType string, timestamp uint64) {
	if reactionType == "like" {
		deleteQueryFmt := "DELETE FROM onchain_%s_reaction WHERE fromAddress = ? AND targetTxHash = ? AND reactionType = 'dislike'"
		deleteQuery := fmt.Sprintf(deleteQueryFmt, blockchain)
		_, _ = db.runParamSQLUpdate(deleteQuery, fromAddr, targetTxHash)
	} else if reactionType == "dislike" {
		deleteQueryFmt := "DELETE FROM onchain_%s_reaction WHERE fromAddress = ? AND targetTxHash = ? AND reactionType = 'like'"
		deleteQuery := fmt.Sprintf(deleteQueryFmt, blockchain)
		_, _ = db.runParamSQLUpdate(deleteQuery, fromAddr, targetTxHash)
	} else {
		deleteQueryFmt := "DELETE FROM onchain_%s_reaction WHERE fromAddress = ? AND targetTxHash = ? AND reactionType NOT IN ('like', 'dislike')"
		deleteQuery := fmt.Sprintf(deleteQueryFmt, blockchain)
		_, _ = db.runParamSQLUpdate(deleteQuery, fromAddr, targetTxHash)
	}
	queryFmt := "INSERT IGNORE INTO onchain_%s_reaction (txHash, fromAddress, targetTxHash, targetType, reactionType, timestamp) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, txHash, fromAddr, targetTxHash, targetType, reactionType, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the reaction in the database: " + err.Error())
	}
	if targetTxHash != "" {
		postAuthor, postBlockchain := db.getPostAuthor(blockchain, targetTxHash)
		if postAuthor != "" && postAuthor != fromAddr {
			notifID := "reaction_" + txHash + "_" + blockchain
			db.UserNotificationInsert(notifID, postAuthor, postBlockchain, fromAddr, blockchain, "reaction", targetTxHash, reactionType, timestamp)
		}
	}
}
func (db *MySQL) OnchainP(txHash string, blockchain string, fromAddr string, parentTxHash string, amount uint64, timestamp uint64, data string) {
	queryFmt := "INSERT IGNORE INTO onchain_%s_post (txHash, fromAddress, parentTxHash, amount, timestamp, data) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, txHash, fromAddr, parentTxHash, amount, timestamp, data)
	if err != nil {
		core.LogDebug("Could not tokenize the post in the database: " + err.Error())
	}
	if parentTxHash != "" {
		postAuthor, postBlockchain := db.getPostAuthor(blockchain, parentTxHash)
		if postAuthor != "" && postAuthor != fromAddr {
			notifID := "repost_" + txHash + "_" + blockchain
			db.UserNotificationInsert(notifID, postAuthor, postBlockchain, fromAddr, blockchain, "repost", parentTxHash, "", timestamp)
		}
	}
}
func (db *MySQL) OnchainPA(txHash string, blockchain string, fromAddr string, parentTxHash string, amount uint64, timestamp uint64, data string, attachments []Attachment) {
	queryFmt := "INSERT IGNORE INTO onchain_%s_post (txHash, fromAddress, parentTxHash, amount, timestamp, data) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	result, err := db.runParamSQLUpdate(query, txHash, fromAddr, parentTxHash, amount, timestamp, data)
	if err != nil {
		core.LogDebug("Could not tokenize the post in the database: " + err.Error())
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		core.LogDebug("Could not count the post in the database: " + err.Error())
		return
	}
	if rowsAffected == 0 {
		core.LogDebug("Duplicate post detected, aborting entry")
		return
	}
	if parentTxHash != "" {
		postAuthor, postBlockchain := db.getPostAuthor(blockchain, parentTxHash)
		if postAuthor != "" && postAuthor != fromAddr {
			notifID := "repost_" + txHash + "_" + blockchain
			db.UserNotificationInsert(notifID, postAuthor, postBlockchain, fromAddr, blockchain, "repost", parentTxHash, "", timestamp)
		}
	}
	db.OnchainFilesUpsert(txHash, blockchain, fromAddr, "post_attachment", timestamp, attachments)
}
func (db *MySQL) OnchainPF(txHash string, blockchain string, fromAddr string, timestamp uint64, attachments []Attachment) {
	db.OnchainFilesUpsert(txHash, blockchain, fromAddr, "direct_upload", timestamp, attachments)
}
func (db *MySQL) OnchainPFD(txHash string, blockchain string, fromAddr string, timestamp uint64, cids []string) {
	_ = txHash
	_ = timestamp
	queryFmt := "DELETE FROM onchain_%s_files WHERE fromAddress = ? AND cid = ?"
	query := fmt.Sprintf(queryFmt, blockchain)
	for _, cid := range cids {
		_, err := db.runParamSQLUpdate(query, fromAddr, cid)
		if err != nil {
			core.LogDebug("Could not delete onchain file: " + err.Error())
		}
	}
}
func (db *MySQL) OnchainMN(blockchain string, address string, name string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, name, nameTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE name = IF(VALUES(nameTimestamp) > nameTimestamp, VALUES(name), name), nameTimestamp = IF(VALUES(nameTimestamp) > nameTimestamp, VALUES(nameTimestamp), nameTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, name, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMA(blockchain string, address string, avatar string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, avatar, avatarTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE avatar = IF(VALUES(avatarTimestamp) > avatarTimestamp, VALUES(avatar), avatar), avatarTimestamp = IF(VALUES(avatarTimestamp) > avatarTimestamp, VALUES(avatarTimestamp), avatarTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, avatar, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMB(blockchain string, address string, banner string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, banner, bannerTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE banner = IF(VALUES(bannerTimestamp) > bannerTimestamp, VALUES(banner), banner), bannerTimestamp = IF(VALUES(bannerTimestamp) > bannerTimestamp, VALUES(bannerTimestamp), bannerTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, banner, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMBot(blockchain string, address string, bot bool, timestamp uint64) {
	botInt := 0
	if bot {
		botInt = 1
	}
	queryFmt := "INSERT INTO onchain_%s_meta (address, bot, botTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE bot = IF(VALUES(botTimestamp) > botTimestamp, VALUES(bot), bot), botTimestamp = IF(VALUES(botTimestamp) > botTimestamp, VALUES(botTimestamp), botTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, botInt, int64(timestamp))
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMNsfw(blockchain string, address string, nsfw bool, timestamp uint64) {
	nsfwInt := 0
	if nsfw {
		nsfwInt = 1
	}
	queryFmt := "INSERT INTO onchain_%s_meta (address, nsfw, nsfwTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE nsfw = IF(VALUES(nsfwTimestamp) > nsfwTimestamp, VALUES(nsfw), nsfw), nsfwTimestamp = IF(VALUES(nsfwTimestamp) > nsfwTimestamp, VALUES(nsfwTimestamp), nsfwTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, nsfwInt, int64(timestamp))
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMV(blockchain string, address string, vertical string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, vertical, verticalTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE vertical = IF(VALUES(verticalTimestamp) > verticalTimestamp, VALUES(vertical), vertical), verticalTimestamp = IF(VALUES(verticalTimestamp) > verticalTimestamp, VALUES(verticalTimestamp), verticalTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, vertical, int64(timestamp))
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainML(blockchain string, address string, location string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, location, locationTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE location = IF(VALUES(locationTimestamp) > locationTimestamp, VALUES(location), location), locationTimestamp = IF(VALUES(locationTimestamp) > locationTimestamp, VALUES(locationTimestamp), locationTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, location, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMM(blockchain string, address string, music string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, musicEmbed, musicEmbedTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE musicEmbed = IF(VALUES(musicEmbedTimestamp) > musicEmbedTimestamp, VALUES(musicEmbed), musicEmbed), musicEmbedTimestamp = IF(VALUES(musicEmbedTimestamp) > musicEmbedTimestamp, VALUES(musicEmbedTimestamp), musicEmbedTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, music, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMW(blockchain string, address string, website string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, website, websiteTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE website = IF(VALUES(websiteTimestamp) > websiteTimestamp, VALUES(website), website), websiteTimestamp = IF(VALUES(websiteTimestamp) > websiteTimestamp, VALUES(websiteTimestamp), websiteTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, website, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMC(blockchain string, address string, colors string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, colors, colorsTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE colors = IF(VALUES(colorsTimestamp) > colorsTimestamp, VALUES(colors), colors), colorsTimestamp = IF(VALUES(colorsTimestamp) > colorsTimestamp, VALUES(colorsTimestamp), colorsTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, colors, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta colors in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainMD(blockchain string, address string, description string, timestamp uint64) {
	queryFmt := "INSERT INTO onchain_%s_meta (address, description, descriptionTimestamp) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE description = IF(VALUES(descriptionTimestamp) > descriptionTimestamp, VALUES(description), description), descriptionTimestamp = IF(VALUES(descriptionTimestamp) > descriptionTimestamp, VALUES(descriptionTimestamp), descriptionTimestamp)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err := db.runParamSQLUpdate(query, address, description, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the meta in the database: " + err.Error())
	}
}
func (db *MySQL) OnchainF(txHash string, blockchain string, followerAddress string, followerBlockchain string, followeeAddress string, followeeBlockchain string, timestamp uint64) {
	followQueryFmt := "SELECT 1 FROM onchain_%s_follow WHERE followerAddress = ? AND followerBlockchain = ? AND followeeAddress = ? AND followeeBlockchain = ? LIMIT 1"
	followQuery := fmt.Sprintf(followQueryFmt, blockchain)
	rows, err := db.runParamSQLSelect(followQuery, followerAddress, followerBlockchain, followeeAddress, followeeBlockchain)
	if err != nil {
		core.LogDebug("Could not check if the follow already exists in the database: " + err.Error())
		return
	}
	followExists := rows.Next()
	rows.Close()
	if followExists {
		return
	}
	queryFmt := "INSERT IGNORE INTO onchain_%s_follow (txHash, followerAddress, followerBlockchain, followeeAddress, followeeBlockchain, timestamp) VALUES (?, ?, ?, ?, ?, ?)"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query, txHash, followerAddress, followerBlockchain, followeeAddress, followeeBlockchain, timestamp)
	if err != nil {
		core.LogDebug("Could not tokenize the follow in the database: " + err.Error())
	}
	if followeeAddress != "" && followerAddress != followeeAddress {
		notifID := "follow_" + txHash + "_" + blockchain
		db.UserNotificationInsert(notifID, followeeAddress, followeeBlockchain, followerAddress, followerBlockchain, "follow", "", "", timestamp)
	}
}
func (db *MySQL) OnchainFU(txHash string, blockchain string, followerAddress string, followerBlockchain string, followeeAddress string, followeeBlockchain string, timestamp uint64) {
	followQueryFmt := "SELECT 1 FROM onchain_%s_follow WHERE followerAddress = ? AND followerBlockchain = ? AND followeeAddress = ? AND followeeBlockchain = ? LIMIT 1"
	followQuery := fmt.Sprintf(followQueryFmt, blockchain)
	rows, err := db.runParamSQLSelect(followQuery, followerAddress, followerBlockchain, followeeAddress, followeeBlockchain)
	if err != nil {
		core.LogDebug("Could not check if the follow exists in the database: " + err.Error())
		return
	}
	followExists := rows.Next()
	rows.Close()
	if !followExists {
		core.LogDebug("Unfollow transaction dropped: follow relationship does not exist")
		return
	}
	queryFmt := "DELETE FROM onchain_%s_follow WHERE followerAddress = ? AND followerBlockchain = ? AND followeeAddress = ? AND followeeBlockchain = ?"
	query := fmt.Sprintf(queryFmt, blockchain)
	_, err = db.runParamSQLUpdate(query, followerAddress, followerBlockchain, followeeAddress, followeeBlockchain)
	if err != nil {
		core.LogDebug("Could not remove the follow relationship from the database: " + err.Error())
	}
}
func (db *MySQL) OnchainDeleteExpired(blockchain string, cutoffTimestamp uint64) {
	queryFmt := "DELETE FROM onchain_%s_post WHERE timestamp < ?"
	query := fmt.Sprintf(queryFmt, blockchain)
	result, err := db.runParamSQLUpdate(query, cutoffTimestamp)
	if err != nil {
		core.LogDebug("Could not delete expired posts: " + err.Error())
	} else if rows, _ := result.RowsAffected(); rows > 0 {
		core.LogDebug("Deleted " + fmt.Sprintf("%d", rows) + " expired posts from " + blockchain)
	}
	queryFmt = "DELETE FROM onchain_%s_follow WHERE followerBlockchain = ? AND timestamp < ?"
	query = fmt.Sprintf(queryFmt, blockchain)
	result, err = db.runParamSQLUpdate(query, blockchain, cutoffTimestamp)
	if err != nil {
		core.LogDebug("Could not delete expired follows: " + err.Error())
	} else if rows, _ := result.RowsAffected(); rows > 0 {
		core.LogDebug("Deleted " + fmt.Sprintf("%d", rows) + " expired follows from " + blockchain)
	}
	queryFmt = "DELETE FROM onchain_%s_meta WHERE blockchainTimestamp < ? AND blockchainTimestamp > 0"
	query = fmt.Sprintf(queryFmt, blockchain)
	result, err = db.runParamSQLUpdate(query, cutoffTimestamp)
	if err != nil {
		core.LogDebug("Could not delete expired metadata: " + err.Error())
	} else if rows, _ := result.RowsAffected(); rows > 0 {
		core.LogDebug("Deleted " + fmt.Sprintf("%d", rows) + " expired metadata entries from " + blockchain)
	}
}

// --- Comment Functions --- //
func (db *MySQL) GetComments(parentTxHash string, blockchain string, limit int, offset int, sort string) []map[string]interface{} {
	var comments []map[string]interface{}
	var orderBy string
	switch sort {
	case "dislikes":
		orderBy = "dislikeCount DESC, c.timestamp DESC"
	case "reactions":
		orderBy = "(likeCount + dislikeCount) DESC, c.timestamp DESC"
	case "recent":
		orderBy = "c.timestamp DESC"
	default:
		orderBy = "likeCount DESC, c.timestamp DESC"
	}
	queryFmt := `SELECT c.txHash, '%s' AS blockchain, c.fromAddress, c.parentTxHash, c.timestamp, c.data,
		COALESCE(NULLIF(m.name, ''), NULLIF(m.ensName, ''), '') as author, COALESCE(NULLIF(m.avatar, ''), NULLIF(m.ensAvatar, ''), '') as avatarSrc,
		(SELECT COUNT(*) FROM onchain_%s_reaction r WHERE r.targetTxHash = c.txHash AND r.reactionType = 'like') as likeCount,
		(SELECT COUNT(*) FROM onchain_%s_reaction r WHERE r.targetTxHash = c.txHash AND r.reactionType = 'dislike') as dislikeCount,
		(SELECT COUNT(*) FROM onchain_%s_comment c2 WHERE c2.parentTxHash = c.txHash) as replyCount
		FROM onchain_%s_comment c
		LEFT JOIN onchain_%s_meta m ON c.fromAddress = m.address
		WHERE c.parentTxHash = ?
		ORDER BY %s
		LIMIT ? OFFSET ?`
	query := fmt.Sprintf(queryFmt, blockchain, blockchain, blockchain, blockchain, blockchain, blockchain, orderBy)
	rows, err := db.runParamSQLSelect(query, parentTxHash, limit, offset)
	if err != nil {
		core.LogDebug("Could not get comments: " + err.Error())
		return comments
	}
	defer rows.Close()
	for rows.Next() {
		var txHash, bc, fromAddress, pTxHash, data, author, avatarSrc string
		var timestamp, likeCount, dislikeCount, replyCount int64
		err := rows.Scan(&txHash, &bc, &fromAddress, &pTxHash, &timestamp, &data, &author, &avatarSrc, &likeCount, &dislikeCount, &replyCount)
		if err != nil {
			core.LogDebug("Could not scan comment row: " + err.Error())
			continue
		}
		comment := map[string]interface{}{
			"txHash":       txHash,
			"blockchain":   bc,
			"address":      fromAddress,
			"parentTxHash": pTxHash,
			"timestamp":    timestamp,
			"payload":      data,
			"author":       author,
			"avatarSrc":    avatarSrc,
			"likeCount":    likeCount,
			"dislikeCount": dislikeCount,
			"replyCount":   replyCount,
		}
		attachments := db.GetPostAttachments(txHash, bc)
		if len(attachments) > 0 {
			comment["attachments"] = attachments
		}
		comments = append(comments, comment)
	}
	return comments
}
func (db *MySQL) GetCommentCount(targetTxHash string, blockchain string) int64 {
	var unionParts []string
	for _, chain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT txHash, parentTxHash FROM onchain_%s_comment", chain))
	}
	allComments := strings.Join(unionParts, " UNION ALL ")
	query := fmt.Sprintf(`WITH RECURSIVE
		all_comments AS (%s),
		descendants AS (
			SELECT txHash FROM all_comments WHERE parentTxHash = ?
			UNION ALL
			SELECT c.txHash FROM all_comments c
			INNER JOIN descendants d ON c.parentTxHash = d.txHash
		)
		SELECT COUNT(*) FROM descendants`, allComments)
	rows, err := db.runParamSQLSelect(query, targetTxHash)
	if err != nil {
		return 0
	}
	defer rows.Close()
	var count int64
	if rows.Next() {
		rows.Scan(&count)
	}
	return count
}
func (db *MySQL) HasUserCommented(parentTxHash string, blockchain string, address string) bool {
	var unionParts []string
	var params []interface{}
	for _, chain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT 1 FROM onchain_%s_comment WHERE parentTxHash = ? AND fromAddress = ?", chain))
		params = append(params, parentTxHash, address)
	}
	query := fmt.Sprintf("SELECT COUNT(*) FROM (%s) t LIMIT 1", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(query, params...)
	if err != nil {
		return false
	}
	defer rows.Close()
	var count int64
	if rows.Next() {
		rows.Scan(&count)
	}
	return count > 0
}

// --- Reaction Functions --- //
func (db *MySQL) GetReactionCounts(targetTxHash string, blockchain string) map[string]interface{} {
	result := map[string]interface{}{
		"likes":    int64(0),
		"dislikes": int64(0),
		"emoji":    map[string]int64{},
	}
	var unionParts []string
	var params []interface{}
	for _, chain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT fromAddress, reactionType FROM onchain_%s_reaction WHERE targetTxHash = ?", chain))
		params = append(params, targetTxHash)
	}
	query := fmt.Sprintf("SELECT reactionType COLLATE utf8mb4_bin as reactionType, COUNT(DISTINCT fromAddress) as count FROM (%s) t GROUP BY reactionType COLLATE utf8mb4_bin", strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(query, params...)
	if err != nil {
		core.LogDebug("Could not get reaction counts: " + err.Error())
		return result
	}
	defer rows.Close()
	emojiCounts := map[string]int64{}
	for rows.Next() {
		var reactionType string
		var count int64
		if err := rows.Scan(&reactionType, &count); err != nil {
			continue
		}
		switch reactionType {
		case "like":
			result["likes"] = count
		case "dislike":
			result["dislikes"] = count
		default:
			emojiCounts[reactionType] = count
		}
	}
	result["emoji"] = emojiCounts
	return result
}
func (db *MySQL) GetUserReaction(targetTxHash string, blockchain string, fromAddress string) string {
	queryFmt := `SELECT reactionType FROM onchain_%s_reaction
		WHERE targetTxHash = ? AND fromAddress = ?
		ORDER BY timestamp DESC LIMIT 1`
	query := fmt.Sprintf(queryFmt, blockchain)
	rows, err := db.runParamSQLSelect(query, targetTxHash, fromAddress)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var reactionType string
	if rows.Next() {
		rows.Scan(&reactionType)
	}
	return reactionType
}
func (db *MySQL) GetUserReactions(targetTxHash string, blockchain string, fromAddress string) map[string]string {
	result := map[string]string{"likeDislike": "", "emoji": ""}
	var unionParts []string
	var params []interface{}
	for _, chain := range core.ValidNetworks {
		unionParts = append(unionParts, fmt.Sprintf("SELECT reactionType, timestamp FROM onchain_%s_reaction WHERE targetTxHash = ? AND fromAddress = ?", chain))
		params = append(params, targetTxHash, fromAddress)
	}
	query := fmt.Sprintf(`SELECT reactionType FROM (
		SELECT reactionType,
			ROW_NUMBER() OVER (
				PARTITION BY CASE WHEN reactionType IN ('like', 'dislike') THEN 'vote' ELSE 'emoji' END
				ORDER BY timestamp DESC
			) as rn
		FROM (%s) t
	) t2 WHERE rn = 1`, strings.Join(unionParts, " UNION ALL "))
	rows, err := db.runParamSQLSelect(query, params...)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var reactionType string
		rows.Scan(&reactionType)
		if reactionType == "like" || reactionType == "dislike" {
			result["likeDislike"] = reactionType
		} else if reactionType != "" {
			result["emoji"] = reactionType
		}
	}
	return result
}

// --- Post Get Functions --- //
func (db *MySQL) GetPost(txHash string, blockchain string) map[string]interface{} {
	var post map[string]interface{}
	queryFmt := `SELECT p.txHash, '%s' AS blockchain, p.fromAddress, p.parentTxHash, p.timestamp, p.data,
		COALESCE(NULLIF(m.name, ''), NULLIF(m.ensName, ''), '') as author, COALESCE(NULLIF(m.avatar, ''), NULLIF(m.ensAvatar, ''), '') as avatarSrc
		FROM onchain_%s_post p
		LEFT JOIN onchain_%s_meta m ON p.fromAddress = m.address
		WHERE p.txHash = ?`
	query := fmt.Sprintf(queryFmt, blockchain, blockchain, blockchain)
	rows, err := db.runParamSQLSelect(query, txHash)
	if err != nil {
		core.LogDebug("Could not get post: " + err.Error())
		return post
	}
	defer rows.Close()
	if rows.Next() {
		var pTxHash, bc, fromAddress, parentTxHash, data, author, avatarSrc string
		var timestamp int64
		err := rows.Scan(&pTxHash, &bc, &fromAddress, &parentTxHash, &timestamp, &data, &author, &avatarSrc)
		if err != nil {
			core.LogDebug("Could not scan post row: " + err.Error())
			return post
		}
		post = map[string]interface{}{
			"txHash":       pTxHash,
			"blockchain":   bc,
			"address":      fromAddress,
			"parentTxHash": parentTxHash,
			"timestamp":    timestamp,
			"payload":      data,
			"author":       author,
			"avatarSrc":    avatarSrc,
		}
		attachments := db.GetPostAttachments(txHash, blockchain)
		if len(attachments) > 0 {
			post["attachments"] = attachments
		}
		return post
	}
	_ = rows.Close()
	fileQueryFmt := `SELECT f.txHash, '%s' AS blockchain, f.fromAddress, '' as parentTxHash, f.timestamp,
		COALESCE(NULLIF(m.name, ''), NULLIF(m.ensName, ''), '') as author, COALESCE(NULLIF(m.avatar, ''), NULLIF(m.ensAvatar, ''), '') as avatarSrc
		FROM onchain_%s_files f
		LEFT JOIN onchain_%s_meta m ON f.fromAddress = m.address
		WHERE f.txHash = ? AND f.source = 'direct_upload'
		ORDER BY f.fileIndex ASC
		LIMIT 1`
	fileQuery := fmt.Sprintf(fileQueryFmt, blockchain, blockchain, blockchain)
	fileRows, err := db.runParamSQLSelect(fileQuery, txHash)
	if err != nil {
		core.LogDebug("Could not get file publish: " + err.Error())
		return post
	}
	defer fileRows.Close()
	if fileRows.Next() {
		var pTxHash, bc, fromAddress, parentTxHash, author, avatarSrc string
		var timestamp int64
		err := fileRows.Scan(&pTxHash, &bc, &fromAddress, &parentTxHash, &timestamp, &author, &avatarSrc)
		if err != nil {
			core.LogDebug("Could not scan file publish row: " + err.Error())
			return post
		}
		post = map[string]interface{}{
			"resultType":   "file",
			"txHash":       pTxHash,
			"blockchain":   bc,
			"address":      fromAddress,
			"parentTxHash": parentTxHash,
			"timestamp":    timestamp,
			"payload":      "",
			"author":       author,
			"avatarSrc":    avatarSrc,
		}
		attachments := db.GetPostAttachments(txHash, blockchain)
		if len(attachments) > 0 {
			post["attachments"] = attachments
		}
	}
	return post
}
func (db *MySQL) GetPostAttachments(txHash string, blockchain string) [][]interface{} {
	var attachments [][]interface{}
	query := fmt.Sprintf(`SELECT cid, mimeType, size, fileName
		FROM onchain_%s_files
		WHERE txHash = ?
		ORDER BY fileIndex ASC`, blockchain)
	rows, err := db.runParamSQLSelect(query, txHash)
	if err != nil {
		return attachments
	}
	defer rows.Close()
	for rows.Next() {
		var cid, mimeType, fileName string
		var size int64
		if err := rows.Scan(&cid, &mimeType, &size, &fileName); err != nil {
			continue
		}
		attachments = append(attachments, []interface{}{cid, mimeType, size, fileName})
	}
	return attachments
}

// --- Followers Feed --- //
func (db *MySQL) GetFollowersFeed(followerAddress string, followerBlockchain string, limit int, offset int) []map[string]interface{} {
	var posts []map[string]interface{}
	query, args := followersFeedQuery(followerAddress, followerBlockchain, limit, offset, true)
	if query == "" {
		return nil
	}
	rows, err := db.runParamSQLSelect(query, args...)
	if err != nil {
		core.LogDebug("Could not get followers feed from database: " + err.Error())
		return nil
	}
	defer rows.Close()
	for rows.Next() {
		var timestamp uint64
		var txHash, parentTxHash, payload, blockchain, address string
		err := rows.Scan(&txHash, &parentTxHash, &timestamp, &payload, &address, &blockchain)
		if err != nil {
			core.LogDebug("Could not scan database rows for followers feed: " + err.Error())
			return nil
		}
		attachments := db.GetPostAttachments(txHash, blockchain)
		commentCount := db.GetCommentCount(txHash, blockchain)
		post := map[string]interface{}{
			"resultType":   "post",
			"txHash":       txHash,
			"parentHash":   parentTxHash,
			"timestamp":    timestamp,
			"payload":      payload,
			"blockchain":   blockchain,
			"address":      address,
			"commentCount": commentCount,
		}
		if attachments != nil {
			post["attachments"] = attachments
		}
		posts = append(posts, post)
	}
	return posts
}

// --- Notifications --- //
func (db *MySQL) NotificationInsert(uid string, message string) {
	_, err := db.runParamSQLUpdate("INSERT INTO notifications (uid, message, timestamp) VALUES (?, ?, ?)", uid, message, core.GetTimestamp())
	if err != nil {
		core.LogDebug("Could not insert notification: " + err.Error())
	}
}
func (db *MySQL) NotificationDismiss(uid string) {
	_, err := db.runParamSQLUpdate("DELETE FROM notifications WHERE uid = ?", uid)
	if err != nil {
		core.LogDebug("Could not dismiss notification: " + err.Error())
	}
}
func (db *MySQL) NotificationGetActive() []map[string]string {
	rows, err := db.runParamSQLSelect("SELECT uid, message FROM notifications")
	if err != nil {
		core.LogDebug("Could not get active notifications: " + err.Error())
		return nil
	}
	defer rows.Close()
	var notifications []map[string]string
	for rows.Next() {
		var uid, message string
		if err := rows.Scan(&uid, &message); err != nil {
			core.LogDebug("Could not scan notification row: " + err.Error())
			continue
		}
		notifications = append(notifications, map[string]string{"uid": uid, "message": message})
	}
	return notifications
}

// --- User Notifications --- //
func (db *MySQL) UserNotificationInsert(id string, userAddress string, userBlockchain string, fromAddress string, fromBlockchain string, notifType string, targetTxHash string, reactionType string, timestamp uint64) {
	_, err := db.runParamSQLUpdate("INSERT IGNORE INTO user_notifications (id, userAddress, userBlockchain, fromAddress, fromBlockchain, type, targetTxHash, reactionType, timestamp) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)", id, userAddress, userBlockchain, fromAddress, fromBlockchain, notifType, targetTxHash, reactionType, timestamp)
	if err != nil {
		core.LogDebug("Could not insert user notification: " + err.Error())
	}
}
func (db *MySQL) UserNotificationClearAll(userAddress string, userBlockchain string) {
	_, err := db.runParamSQLUpdate("UPDATE user_notifications SET dismissed = 1 WHERE userAddress = ? AND userBlockchain = ? AND dismissed = 0", userAddress, userBlockchain)
	if err != nil {
		core.LogDebug("Could not clear all user notifications: " + err.Error())
	}
}
func (db *MySQL) UserNotificationCleanup() {
	cutoff := core.TimestampMinusDays(core.GetTimestamp(), 30)
	_, err := db.runParamSQLUpdate("DELETE FROM user_notifications WHERE timestamp < ?", cutoff)
	if err != nil {
		core.LogDebug("Could not clean up old user notifications: " + err.Error())
	}
	_, err = db.runParamSQLUpdate("DELETE FROM user_notification_seen WHERE lastSeenAt < ?", cutoff)
	if err != nil {
		core.LogDebug("Could not clean up old user notification seen: " + err.Error())
	}
}
func (db *MySQL) UserNotificationDismiss(id string, userAddress string, userBlockchain string) error {
	_, err := db.runParamSQLUpdate("UPDATE user_notifications SET dismissed = 1 WHERE id = ? AND userAddress = BINARY ? AND userBlockchain = ?", id, userAddress, userBlockchain)
	return err
}
func (db *MySQL) UserNotificationGet(userAddress string, userBlockchain string, limit int, offset int) []map[string]string {
	cutoff := core.TimestampMinusDays(core.GetTimestamp(), 30)
	rows, err := db.runParamSQLSelect("SELECT id, fromAddress, fromBlockchain, type, targetTxHash, reactionType, timestamp FROM user_notifications WHERE userAddress = ? AND userBlockchain = ? AND dismissed = 0 AND timestamp >= ? ORDER BY timestamp DESC LIMIT ? OFFSET ?", userAddress, userBlockchain, cutoff, limit, offset)
	if err != nil {
		core.LogDebug("Could not get user notifications: " + err.Error())
		return nil
	}
	defer rows.Close()
	var notifications []map[string]string
	for rows.Next() {
		var id, fromAddress, fromBlockchain, notifType, targetTxHash, reactionType string
		var timestamp int64
		if err := rows.Scan(&id, &fromAddress, &fromBlockchain, &notifType, &targetTxHash, &reactionType, &timestamp); err != nil {
			core.LogDebug("Could not scan user notification row: " + err.Error())
			continue
		}
		notifications = append(notifications, map[string]string{
			"id": id, "fromAddress": fromAddress, "fromBlockchain": fromBlockchain,
			"type": notifType, "targetTxHash": targetTxHash, "reactionType": reactionType,
			"timestamp": fmt.Sprintf("%d", timestamp),
		})
	}
	return notifications
}
func (db *MySQL) UserNotificationGetCount(userAddress string, userBlockchain string, since uint64) int64 {
	cutoff := core.TimestampMinusDays(core.GetTimestamp(), 30)
	effectiveSince := since
	if cutoff > effectiveSince {
		effectiveSince = cutoff
	}
	rows, err := db.runParamSQLSelect("SELECT COUNT(*) FROM user_notifications WHERE userAddress = ? AND userBlockchain = ? AND dismissed = 0 AND timestamp >= ?", userAddress, userBlockchain, effectiveSince)
	if err != nil {
		core.LogDebug("Could not get user notification count: " + err.Error())
		return 0
	}
	defer rows.Close()
	var count int64
	if rows.Next() {
		if err := rows.Scan(&count); err != nil {
			core.LogDebug("Could not scan user notification count: " + err.Error())
			return 0
		}
	}
	return count
}
func (db *MySQL) UserNotificationGetSeen(userAddress string, userBlockchain string) uint64 {
	rows, err := db.runParamSQLSelect("SELECT lastSeenAt FROM user_notification_seen WHERE userAddress = ? AND userBlockchain = ?", userAddress, userBlockchain)
	if err != nil {
		core.LogDebug("Could not get user notification seen: " + err.Error())
		return 0
	}
	defer rows.Close()
	if rows.Next() {
		var lastSeenAt uint64
		if err := rows.Scan(&lastSeenAt); err != nil {
			core.LogDebug("Could not scan user notification seen: " + err.Error())
			return 0
		}
		return lastSeenAt
	}
	return 0
}
func (db *MySQL) UserNotificationUpdateSeen(userAddress string, userBlockchain string, timestamp uint64) {
	_, err := db.runParamSQLUpdate("INSERT INTO user_notification_seen (userAddress, userBlockchain, lastSeenAt) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE lastSeenAt = VALUES(lastSeenAt)", userAddress, userBlockchain, timestamp)
	if err != nil {
		core.LogDebug("Could not update user notification seen: " + err.Error())
	}
}

// --- oEmbed Cache Functions --- //
func (db *MySQL) OEmbedCacheGet(url string) (string, int64) {
	rows, err := db.runParamSQLSelect("SELECT data, fetchedAt FROM oembed_cache WHERE url = ?", url)
	if err != nil {
		core.LogDebug("Could not get oEmbed cache: " + err.Error())
		return "", 0
	}
	defer rows.Close()
	if rows.Next() {
		var data string
		var fetchedAt int64
		if err := rows.Scan(&data, &fetchedAt); err != nil {
			core.LogDebug("Could not scan oEmbed cache row: " + err.Error())
			return "", 0
		}
		return data, fetchedAt
	}
	return "", 0
}
func (db *MySQL) OEmbedCacheSet(url string, data string) {
	_, err := db.runParamSQLUpdate("INSERT INTO oembed_cache (url, data, fetchedAt) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE data = VALUES(data), fetchedAt = VALUES(fetchedAt)", url, data, core.GetTimestamp())
	if err != nil {
		core.LogDebug("Could not set oEmbed cache: " + err.Error())
	}
}

// --- Snapshot Functions --- //
func (db *MySQL) exportSnapshots(exportDir string, blockchain string) error {
	return core.LogDebugReturn("MySQL snapshot export not implemented - use mysqldump instead")
}

// --- Wallet Functions --- //
func (db *MySQL) WalletStore(publicKey string, blockchain string, address string, encryptedPrivateKey string, isDefault bool) error {
	isDefaultInt := 0
	if isDefault {
		isDefaultInt = 1
		_, err := db.runParamSQLUpdate("UPDATE wallets SET isDefault = 0 WHERE blockchain = ?", blockchain)
		if err != nil {
			return core.LogDebugReturn("Could not unset existing default wallet: " + err.Error())
		}
	}
	query := "INSERT INTO wallets (publicKey, blockchain, address, encryptedPrivateKey, isDefault) VALUES (?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE address = VALUES(address), encryptedPrivateKey = VALUES(encryptedPrivateKey), isDefault = VALUES(isDefault)"
	_, err := db.runParamSQLUpdate(query, publicKey, blockchain, address, encryptedPrivateKey, isDefaultInt)
	if err != nil {
		return core.LogDebugReturn("Could not store wallet: " + err.Error())
	}
	return nil
}
func (db *MySQL) WalletGet(publicKey string, blockchain string) (map[string]interface{}, error) {
	rows, err := db.runParamSQLSelect("SELECT publicKey, blockchain, address, isDefault FROM wallets WHERE publicKey = ? AND blockchain = ?", publicKey, blockchain)
	if err != nil {
		return nil, core.LogDebugReturn("Could not get wallet: " + err.Error())
	}
	defer rows.Close()
	for rows.Next() {
		var pubKey, bc, addr string
		var isDefaultInt int
		err = rows.Scan(&pubKey, &bc, &addr, &isDefaultInt)
		if err != nil {
			return nil, core.LogDebugReturn("Could not scan wallet row: " + err.Error())
		}
		wallet := map[string]interface{}{
			"publicKey":  pubKey,
			"blockchain": bc,
			"address":    addr,
			"isDefault":  isDefaultInt == 1,
		}
		return wallet, nil
	}
	return nil, core.LogDebugReturn("Wallet not found")
}
func (db *MySQL) WalletGetDefault(blockchain string) (map[string]interface{}, error) {
	rows, err := db.runParamSQLSelect("SELECT publicKey, blockchain, address, isDefault FROM wallets WHERE blockchain = ? AND isDefault = 1", blockchain)
	if err != nil {
		return nil, core.LogDebugReturn("Could not get default wallet: " + err.Error())
	}
	defer rows.Close()
	for rows.Next() {
		var pubKey, bc, addr string
		var isDefaultInt int
		err = rows.Scan(&pubKey, &bc, &addr, &isDefaultInt)
		if err != nil {
			return nil, core.LogDebugReturn("Could not scan default wallet row: " + err.Error())
		}
		wallet := map[string]interface{}{
			"publicKey":  pubKey,
			"blockchain": bc,
			"address":    addr,
			"isDefault":  true,
		}
		return wallet, nil
	}
	return nil, core.LogDebugReturn("No default wallet found for blockchain: " + blockchain)
}
func (db *MySQL) WalletGetPrivateKey(publicKey string, blockchain string) (string, error) {
	rows, err := db.runParamSQLSelect("SELECT encryptedPrivateKey FROM wallets WHERE publicKey = ? AND blockchain = ?", publicKey, blockchain)
	if err != nil {
		return "", core.LogDebugReturn("Could not get wallet private key: " + err.Error())
	}
	defer rows.Close()
	for rows.Next() {
		var encPrivKey []byte
		err = rows.Scan(&encPrivKey)
		if err != nil {
			return "", core.LogDebugReturn("Could not scan private key row: " + err.Error())
		}
		return string(encPrivKey), nil
	}
	return "", core.LogDebugReturn("Wallet not found")
}
func (db *MySQL) WalletSetDefault(publicKey string, blockchain string) error {
	_, err := db.runParamSQLUpdate("UPDATE wallets SET isDefault = 0 WHERE blockchain = ?", blockchain)
	if err != nil {
		return core.LogDebugReturn("Could not unset existing default wallet: " + err.Error())
	}
	result, err := db.runParamSQLUpdate("UPDATE wallets SET isDefault = 1 WHERE publicKey = ? AND blockchain = ?", publicKey, blockchain)
	if err != nil {
		return core.LogDebugReturn("Could not set default wallet: " + err.Error())
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return core.LogDebugReturn("Could not get rows affected: " + err.Error())
	}
	if rowsAffected == 0 {
		return core.LogDebugReturn("Wallet not found")
	}
	return nil
}
func (db *MySQL) WalletGetAll() ([]map[string]interface{}, error) {
	var wallets []map[string]interface{}
	rows, err := db.runParamSQLSelect("SELECT publicKey, blockchain, address, isDefault FROM wallets ORDER BY blockchain, isDefault DESC")
	if err != nil {
		return nil, core.LogDebugReturn("Could not get all wallets: " + err.Error())
	}
	defer rows.Close()
	for rows.Next() {
		var pubKey, bc, addr string
		var isDefaultInt int
		err = rows.Scan(&pubKey, &bc, &addr, &isDefaultInt)
		if err != nil {
			return nil, core.LogDebugReturn("Could not scan wallet row: " + err.Error())
		}
		wallet := map[string]interface{}{
			"publicKey":  pubKey,
			"blockchain": bc,
			"address":    addr,
			"isDefault":  isDefaultInt == 1,
		}
		wallets = append(wallets, wallet)
	}
	return wallets, nil
}
