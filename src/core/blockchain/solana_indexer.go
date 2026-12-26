package blockchain

import (
	"YourPlace/src/core"
	"YourPlace/src/core/db"
	"YourPlace/src/core/security"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mr-tron/base58"
)

type solanaSignature struct {
	Signature string
	Slot      uint64
	BlockTime int64
	Err       json.RawMessage
}
type solanaTransaction struct {
	Slot        uint64
	BlockTime   int64
	Meta        *struct{ Err json.RawMessage }
	Transaction []string
}

var solanaIndexer struct {
	sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}
var solanaTotalRequestsCount int64

func SolanaIndexerFetchData(database *db.Database, chains *Blockchain) bool {
	solanaIndexer.Lock()
	if solanaIndexer.cancel != nil || !chains.Solana.Configured() || database.SettingsGetValue("indexerRunning") != "true" || database.SettingsGetValue("solanaIndexerRunning") == "false" {
		solanaIndexer.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	solanaIndexer.cancel = cancel
	solanaIndexer.done = make(chan struct{})
	solanaIndexer.Unlock()
	defer func() {
		cancel()
		solanaIndexer.Lock()
		close(solanaIndexer.done)
		solanaIndexer.cancel = nil
		solanaIndexer.Unlock()
	}()
	id := database.IndexerGetJobUUID("solana")
	if id == "" {
		id = security.UUID()
		database.IndexerCreateJob(id, "solana")
	}
	database.IndexerUpdateJobStatus(id, "running")
	if err := chains.Solana.rpc.Load().index(ctx, database, id); err != nil {
		database.IndexerUpdateJobStatus(id, "failed")
		core.LogDebug("[Solana] Indexer stopped: " + err.Error())
		return false
	}
	database.IndexerUpdateJobStatus(id, "complete")
	return true
}
func SolanaIndexerReset(database *db.Database) {
	for {
		solanaIndexer.Lock()
		if solanaIndexer.cancel == nil {
			database.IndexerResetJobs("solana")
			solanaIndexer.Unlock()
			return
		}
		solanaIndexer.Unlock()
		SolanaIndexerStop()
	}
}
func SolanaIndexerRestartJobs(database *db.Database) {
	if id := database.IndexerGetJobUUID("solana"); id != "" && database.IndexerGetJobStatus(id) == "running" {
		database.IndexerUpdateJobStatus(id, "failed")
	}
}
func SolanaIndexerStop() {
	solanaIndexer.Lock()
	cancel, done := solanaIndexer.cancel, solanaIndexer.done
	solanaIndexer.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
func (rpc *solanaRPC) index(ctx context.Context, database *db.Database, id string) error {
	var latest uint64
	head := database.IndexerGetHeadBlock(id)
	days, _ := strconv.Atoi(database.SettingsGetValue("historyDays"))
	cutoff := int64(0)
	if days > 0 && days < 36500 {
		cutoff = time.Now().AddDate(0, 0, -days).Unix()
	}
	if err := rpc.call(ctx, "getSlot", []any{solanaFinalized}, &latest); err != nil {
		return err
	}
	if latest == 0 || latest < head || latest > 1<<53 {
		return errors.New("invalid finalized slot")
	}
	if latest == head {
		return nil
	}
	// Discover page boundaries newest first, then apply actions in ledger order.
	cursors := []string{""}
	page, err := rpc.signatures(ctx, "", latest)
	firstPage := page
	for err == nil && len(page) == 1000 {
		last := page[len(page)-1]
		if last.Slot <= head || (last.BlockTime > 0 && last.BlockTime < cutoff) {
			break
		}
		if len(cursors) > 100000 || last.Signature == cursors[len(cursors)-1] {
			return errors.New("invalid history cursor")
		}
		cursors = append(cursors, last.Signature)
		page, err = rpc.signatures(ctx, last.Signature, latest)
	}
	if err != nil {
		return err
	}
	tail := database.IndexerGetTailBlock(id)
	for i := len(cursors) - 1; i >= 0; i-- {
		for j := len(page) - 1; j >= 0; j-- {
			item := page[j]
			if item.Slot <= head || item.Slot > latest || string(item.Err) != "null" || (item.BlockTime > 0 && item.BlockTime < cutoff) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := rpc.indexTransaction(ctx, database, item); err != nil {
				return err
			}
			if tail == 0 {
				tail = item.Slot
				database.IndexerUpdateTailBlock(id, tail)
			}
			if j > 0 && page[j-1].Slot > item.Slot {
				database.IndexerUpdateHeadBlock(id, item.Slot)
			}
		}
		if i == 1 {
			page = firstPage
		} else if i > 1 {
			page, err = rpc.signatures(ctx, cursors[i-1], latest)
			if err != nil {
				return err
			}
		}
	}
	if tail == 0 {
		database.IndexerUpdateTailBlock(id, latest)
	}
	database.IndexerUpdateHeadBlock(id, latest)
	return nil
}
func (rpc *solanaRPC) indexTransaction(ctx context.Context, database *db.Database, item solanaSignature) error {
	var tx solanaTransaction
	atomic.AddInt64(&solanaTotalRequestsCount, 1)
	if err := rpc.call(ctx, "getTransaction", []any{item.Signature, map[string]any{"encoding": "base64", "commitment": "finalized", "maxSupportedTransactionVersion": 0}}, &tx); err != nil {
		return err
	}
	if tx.Slot != item.Slot || tx.BlockTime <= 0 || tx.BlockTime > time.Now().Unix()+300 || tx.Meta == nil || string(tx.Meta.Err) != "null" || len(tx.Transaction) != 2 || tx.Transaction[1] != "base64" || len(tx.Transaction[0]) > 1644 {
		return errors.New("invalid finalized transaction")
	}
	raw, err := base64.StdEncoding.DecodeString(tx.Transaction[0])
	if err != nil || len(raw) > 1232 || len(raw) < 65 || base58.Encode(raw[1:65]) != item.Signature {
		return errors.New("invalid transaction encoding")
	}
	address, payload := solanaSignedMemo(raw)
	if payload != "" {
		tokenizeYourPlacePayload(yourPlaceTransactionContext{database: database, blockchain: "solana", txHash: item.Signature, fromAddress: address, toAddress: address, payload: payload, timestamp: uint64(tx.BlockTime), blockNumber: tx.Slot, targetPolicy: yourPlaceTargetPolicy{allowSelfTarget: true}})
	}
	return nil
}
func (rpc *solanaRPC) signatures(ctx context.Context, before string, slot uint64) ([]solanaSignature, error) {
	var page []solanaSignature
	options := map[string]any{"commitment": "finalized", "limit": 1000, "minContextSlot": slot}
	if before != "" {
		options["before"] = before
	}
	atomic.AddInt64(&solanaTotalRequestsCount, 1)
	if err := rpc.call(ctx, "getSignaturesForAddress", []any{solanaReference, options}, &page); err != nil {
		return nil, err
	}
	if len(page) > 1000 {
		return nil, errors.New("invalid page size")
	}
	for i, item := range page {
		if !security.IsValidTxHash(item.Signature, "solana") || item.Slot == 0 || len(item.Err) == 0 || (i > 0 && page[i-1].Slot < item.Slot) {
			return nil, errors.New("invalid history entry")
		}
	}
	return page, nil
}
func solanaSignedMemo(raw []byte) (string, string) {
	if len(raw) < 65 || len(raw) > 1232 || raw[0] != 1 {
		return "", ""
	}
	message := raw[65:]
	reader := bytes.NewBuffer(message)
	header := reader.Next(3)
	if len(header) != 3 || header[0] != 1 || header[1] != 0 {
		return "", ""
	}
	count, err := reader.ReadByte()
	if err != nil || count < 4 || count > 35 {
		return "", ""
	}
	keys := make([]string, count)
	if reader.Len() < int(count)*32+32 {
		return "", ""
	}
	for i := range keys {
		keys[i] = base58.Encode(reader.Next(32))
	}
	if !security.IsValidSolanaAddress(keys[0]) || !ed25519.Verify(message[4:36], message, raw[1:65]) {
		return "", ""
	}
	reader.Next(32)
	instructions, err := binary.ReadUvarint(reader)
	if err != nil || instructions > 16 {
		return "", ""
	}
	payload := ""
	referenced := false
	for i := uint64(0); i < instructions; i++ {
		program, err := reader.ReadByte()
		if err != nil || program >= count {
			return "", ""
		}
		size, err := binary.ReadUvarint(reader)
		if err != nil || size > uint64(reader.Len()) {
			return "", ""
		}
		accounts := reader.Next(int(size))
		length, err := binary.ReadUvarint(reader)
		if err != nil || length > uint64(reader.Len()) {
			return "", ""
		}
		data := reader.Next(int(length))
		switch keys[program] {
		case "11111111111111111111111111111111":
			if len(accounts) != 2 || accounts[0] != 0 || accounts[1] >= count || keys[accounts[1]] != solanaReference || !bytes.Equal(data, []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) {
				return "", ""
			}
			referenced = true
		case solanaMemo:
			if payload != "" || !bytes.Equal(accounts, []byte{0}) || !utf8.Valid(data) || !strings.HasPrefix(string(data), "yp/1/") {
				return "", ""
			}
			payload = string(data)
		case "ComputeBudget111111111111111111111111111111":
		default:
			return "", ""
		}
	}
	if !referenced || reader.Len() != 0 {
		return "", ""
	}
	return keys[0], payload
}
