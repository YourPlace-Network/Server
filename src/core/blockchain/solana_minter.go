package blockchain

import (
	"YourPlace/src/core/db"
	"YourPlace/src/core/security"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"filippo.io/edwards25519"
	"github.com/mr-tron/base58"
)

const (
	solanaTokenProgram = "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb"
	solanaATAProgram   = "ATokenGPvbdGVxr1b2hvZbsiqW5xWH25efTNsLJA8knL"
	solanaMintSize     = 234
	solanaAccountSize  = 170
)

type solanaNFT struct{ *Solana }
type solanaAsset struct {
	Mint    string
	URI     string
	Name    string
	Creator string
}
type solanaAccount struct {
	Owner string
	Data  struct {
		Parsed struct {
			Info struct {
				Mint        string
				Owner       string
				TokenAmount struct {
					Amount   string
					Decimals int
				}
				Decimals      int
				Supply        string
				MintAuthority json.RawMessage
				Extensions    []struct {
					Extension string
					State     struct{ Mint, Name, Uri, UpdateAuthority string }
				}
			}
		}
	}
}

func (chain *solanaNFT) Build(ctx context.Context, grant db.NFTGrant, key []byte) (*db.NFTTransaction, error) {
	cfg := grant.Config
	if err := chain.Validate(ctx, cfg); err != nil {
		return nil, err
	}
	if len(key) != ed25519.PrivateKeySize || base58.Encode(key[32:]) != cfg.Sender || !security.IsValidSolanaAddress(grant.Recipient) || grant.TokenID != "" {
		return nil, errors.New("invalid_grant")
	}
	rpc := chain.rpc.Load()
	mint, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	defer clear(secret)
	recipient, _ := base58.Decode(grant.Recipient)
	hash, err := rpc.latest(ctx)
	if err != nil {
		return nil, err
	}
	rent, accountRent, err := rpc.mintRent(ctx, cfg)
	if err != nil {
		return nil, err
	}
	message := solanaMintMessage(key[32:], mint, recipient, hash.Blockhash, cfg, rent)
	fee, err := rpc.messageFee(ctx, message)
	if err != nil {
		return nil, err
	}
	maximum, err := strconv.ParseUint(cfg.MaxCost, 10, 64)
	if err != nil || rent > maximum || accountRent > maximum-rent || fee > maximum-rent-accountRent {
		return nil, errors.New("cost_limit")
	}
	raw := append([]byte{2}, ed25519.Sign(key, message)...)
	raw = append(raw, ed25519.Sign(secret, message)...)
	raw = append(raw, message...)
	if len(raw) > 1232 {
		return nil, errors.New("transaction_too_large")
	}
	return &db.NFTTransaction{Hash: base58.Encode(raw[1:65]), Raw: raw, Operation: "mintAndTransfer", LastRound: hash.LastValidBlockHeight}, nil
}
func (chain *solanaNFT) Broadcast(ctx context.Context, cfg db.NFTChainConfig, tx *db.NFTTransaction) error {
	if err := chain.ValidateRegistration(ctx, cfg); err != nil {
		return err
	}
	if !solanaValidMint(tx, cfg.Sender) {
		return errors.New("invalid_transaction")
	}
	var signature string
	if err := chain.rpc.Load().call(ctx, "sendTransaction", []any{base64.StdEncoding.EncodeToString(tx.Raw), map[string]string{"encoding": "base64", "preflightCommitment": "finalized"}}, &signature); err != nil || signature != tx.Hash {
		return errors.New("broadcast_failed")
	}
	return nil
}
func (chain *solanaNFT) Credential(secret string) ([]byte, string, error) {
	raw, err := base58.Decode(strings.TrimSpace(secret))
	defer clear(raw)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, "", errors.New("invalid_private_key")
	}
	key := ed25519.NewKeyFromSeed(raw[:32])
	if !bytes.Equal(key, raw) {
		clear(key)
		return nil, "", errors.New("invalid_private_key")
	}
	return key, base58.Encode(key[32:]), nil
}
func (chain *solanaNFT) Defaults(_ context.Context, cfg *db.NFTChainConfig) error {
	if cfg.ChainID == "" {
		cfg.ChainID = solanaGenesis
	}
	return nil
}
func (chain *solanaNFT) EstimateMintCost(ctx context.Context, cfg db.NFTChainConfig) (float64, error) {
	if err := chain.Validate(ctx, cfg); err != nil {
		return 0, err
	}
	rent, ata, err := chain.rpc.Load().mintRent(ctx, cfg)
	if err != nil {
		return 0, err
	}
	rpc := chain.rpc.Load()
	hash, err := rpc.latest(ctx)
	if err != nil {
		return 0, err
	}
	sender, _ := base58.Decode(cfg.Sender)
	mint, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return 0, err
	}
	clear(secret)
	fee, err := rpc.messageFee(ctx, solanaMintMessage(sender, mint, sender, hash.Blockhash, cfg, rent))
	if err != nil {
		return 0, err
	}
	return float64(rent+ata+fee) / 1e9, nil
}
func (chain *solanaNFT) Reconcile(ctx context.Context, grant db.NFTGrant) (string, string, error) {
	tx := grant.Transaction
	if !solanaValidMint(tx, grant.Config.Sender) {
		return "attention", "", nil
	}
	rpc := chain.rpc.Load()
	var result struct {
		Value []*struct {
			Err                json.RawMessage
			ConfirmationStatus string
		}
	}
	if err := rpc.call(ctx, "getSignatureStatuses", []any{[]string{tx.Hash}, map[string]bool{"searchTransactionHistory": true}}, &result); err != nil || len(result.Value) != 1 {
		return "", "", errors.New("confirmation_unavailable")
	}
	status := result.Value[0]
	if status == nil {
		var height uint64
		if err := rpc.call(ctx, "getBlockHeight", []any{solanaFinalized}, &height); err != nil {
			return "", "", err
		}
		if height > tx.LastRound {
			return "expired", "", nil
		}
		return "pending", "", nil
	}
	if status.ConfirmationStatus != "finalized" || len(status.Err) == 0 {
		return "confirming", "", nil
	}
	if string(status.Err) != "null" {
		return "reverted", "", nil
	}
	var confirmed solanaTransaction
	if err := rpc.call(ctx, "getTransaction", []any{tx.Hash, map[string]string{"commitment": "finalized", "encoding": "base64"}}, &confirmed); err != nil {
		return "", "", err
	}
	if confirmed.Meta == nil || string(confirmed.Meta.Err) != "null" || len(confirmed.Transaction) != 2 || confirmed.Transaction[0] != base64.StdEncoding.EncodeToString(tx.Raw) {
		return "attention", "", nil
	}
	return "confirmed", base58.Encode(tx.Raw[165:197]), nil
}
func (chain *solanaNFT) Source(ctx context.Context, source db.NFTSource, owner string) (string, error) {
	assets, err := chain.rpc.Load().collectibles(ctx, owner)
	if err != nil {
		return "", err
	}
	for _, asset := range assets {
		if asset.Mint == source.TokenID && (source.Contract == "" || source.Contract == asset.Mint) {
			return asset.URI, nil
		}
	}
	return "", errors.New("source_nft_not_owned")
}
func (chain *solanaNFT) Validate(ctx context.Context, cfg db.NFTChainConfig) error {
	if !strings.HasPrefix(cfg.MetadataURI, "ipfs://") || !security.IsValidCID(cfg.MetadataURI) || len(cfg.MetadataURI) > 200 || len(cfg.Name) > 32 || len(cfg.Unit) > 10 {
		return errors.New("invalid_metadata")
	}
	return chain.ValidateRegistration(ctx, cfg)
}
func (chain *solanaNFT) ValidateRegistration(ctx context.Context, cfg db.NFTChainConfig) error {
	var genesis string
	if cfg.ChainID != solanaGenesis || !security.IsValidSolanaAddress(cfg.Sender) || chain.rpc.Load().call(ctx, "getGenesisHash", []any{}, &genesis) != nil || genesis != solanaGenesis {
		return errors.New("network_mismatch")
	}
	return nil
}
func (rpc *solanaRPC) collectibles(ctx context.Context, address string) ([]solanaAsset, error) {
	var accounts struct {
		Value []struct {
			Pubkey  string
			Account solanaAccount
		}
	}
	options := map[string]string{"encoding": "jsonParsed", "commitment": "finalized"}
	if !security.IsValidSolanaAddress(address) {
		return nil, errors.New("invalid_owner")
	}
	if err := rpc.call(ctx, "getTokenAccountsByOwner", []any{address, map[string]string{"programId": solanaTokenProgram}, options}, &accounts); err != nil {
		return nil, err
	}
	mints := []string{}
	owner, _ := base58.Decode(address)
	for _, entry := range accounts.Value {
		info := entry.Account.Data.Parsed.Info
		if entry.Account.Owner != solanaTokenProgram || info.Owner != address || info.TokenAmount.Amount != "1" || info.TokenAmount.Decimals != 0 || !solanaValidKey(info.Mint) {
			continue
		}
		mint, _ := base58.Decode(info.Mint)
		if entry.Pubkey == base58.Encode(solanaAssociatedAccount(owner, mint)) {
			mints = append(mints, info.Mint)
		}
	}
	assets := []solanaAsset{}
	for len(mints) > 0 {
		batch := mints[:min(100, len(mints))]
		mints = mints[len(batch):]
		var result struct{ Value []*solanaAccount }
		if err := rpc.call(ctx, "getMultipleAccounts", []any{batch, options}, &result); err != nil || len(result.Value) != len(batch) {
			return nil, errors.New("invalid_mint_accounts")
		}
		for i, account := range result.Value {
			if account == nil || account.Owner != solanaTokenProgram {
				continue
			}
			info := account.Data.Parsed.Info
			if info.Supply != "1" || info.Decimals != 0 || string(info.MintAuthority) != "null" {
				continue
			}
			for _, ext := range info.Extensions {
				meta := ext.State
				if ext.Extension == "tokenMetadata" && meta.Mint == batch[i] && len(meta.Name) <= 128 && len(meta.Uri) <= 200 && strings.HasPrefix(meta.Uri, "ipfs://") && security.IsValidCID(meta.Uri) && security.IsValidSolanaAddress(meta.UpdateAuthority) {
					assets = append(assets, solanaAsset{batch[i], meta.Uri, meta.Name, meta.UpdateAuthority})
					break
				}
			}
		}
	}
	return assets, nil
}
func (rpc *solanaRPC) messageFee(ctx context.Context, message []byte) (uint64, error) {
	var fee struct{ Value *uint64 }
	if rpc.call(ctx, "getFeeForMessage", []any{base64.StdEncoding.EncodeToString(message), solanaFinalized}, &fee) != nil || fee.Value == nil || *fee.Value == 0 || *fee.Value > 1e9 {
		return 0, errors.New("fee_unavailable")
	}
	return *fee.Value, nil
}
func (rpc *solanaRPC) mintRent(ctx context.Context, cfg db.NFTChainConfig) (uint64, uint64, error) {
	var rent, ata uint64
	size := solanaMintSize + 4 + 64 + 16 + len(cfg.Name) + len(cfg.Unit) + len(cfg.MetadataURI)
	if rpc.call(ctx, "getMinimumBalanceForRentExemption", []any{size}, &rent) != nil || rpc.call(ctx, "getMinimumBalanceForRentExemption", []any{solanaAccountSize}, &ata) != nil || rent == 0 || ata == 0 || rent > 1e9 || ata > 1e9 {
		return 0, 0, errors.New("invalid_rent")
	}
	return rent, ata, nil
}
func (rpc *solanaRPC) transferFee(ctx context.Context, sender, recipient, mint string) (uint64, error) {
	if !security.IsValidSolanaAddress(sender) || !security.IsValidSolanaAddress(recipient) || !security.IsValidSolanaAddress(mint) {
		return 0, errors.New("invalid_address")
	}
	hash, err := rpc.latest(ctx)
	if err != nil {
		return 0, err
	}
	payer, _ := base58.Decode(sender)
	owner, _ := base58.Decode(recipient)
	token, _ := base58.Decode(mint)
	blockhash, _ := base58.Decode(hash.Blockhash)
	message := append([]byte{1, 0, 0, 1}, payer...)
	message = append(message, blockhash...)
	fee, err := rpc.messageFee(ctx, append(message, 0))
	if err != nil {
		return 0, err
	}
	var result struct{ Value json.RawMessage }
	ata := base58.Encode(solanaAssociatedAccount(owner, token))
	if err := rpc.call(ctx, "getAccountInfo", []any{ata, solanaFinalized}, &result); err != nil || len(result.Value) == 0 {
		return 0, errors.New("account_unavailable")
	}
	if string(result.Value) != "null" {
		return fee, nil
	}
	var rent uint64
	if rpc.call(ctx, "getMinimumBalanceForRentExemption", []any{solanaAccountSize}, &rent) != nil || rent == 0 || rent > 1e9 {
		return 0, errors.New("invalid_rent")
	}
	return fee + rent, nil
}
func solanaAssociatedAccount(owner, mint []byte) []byte {
	token, _ := base58.Decode(solanaTokenProgram)
	program, _ := base58.Decode(solanaATAProgram)
	for bump := 255; bump >= 0; bump-- {
		digest := sha256.Sum256(bytes.Join([][]byte{owner, token, mint, {byte(bump)}, program, []byte("ProgramDerivedAddress")}, nil))
		if _, err := new(edwards25519.Point).SetBytes(digest[:]); err != nil {
			return digest[:]
		}
	}
	return nil
}
func solanaMintMessage(sender, mint, owner []byte, hash string, cfg db.NFTChainConfig, rent uint64) []byte {
	token, _ := base58.Decode(solanaTokenProgram)
	program, _ := base58.Decode(solanaATAProgram)
	blockhash, _ := base58.Decode(hash)
	ata := solanaAssociatedAccount(owner, mint)
	// Writable payer, mint and ATA followed by the read-only recipient and programs.
	keys := [][]byte{sender, mint, ata, owner, make([]byte, 32), token, program}
	recipient := byte(3)
	if bytes.Equal(sender, owner) {
		keys[3] = keys[6]
		keys = keys[:6]
		recipient = 0
	}
	msg := []byte{2, 0, byte(len(keys) - 3), byte(len(keys))}
	msg = append(msg, bytes.Join(keys, nil)...)
	msg = append(msg, blockhash...)
	msg = append(msg, 7)
	add := func(program byte, accounts, data []byte) {
		msg = append(msg, program, byte(len(accounts)))
		msg = append(msg, accounts...)
		msg = binary.AppendUvarint(msg, uint64(len(data)))
		msg = append(msg, data...)
	}
	create := binary.LittleEndian.AppendUint64(make([]byte, 4), rent)
	create = binary.LittleEndian.AppendUint64(create, solanaMintSize)
	add(4, []byte{0, 1}, append(create, token...))
	pointer := append([]byte{39, 0}, make([]byte, 32)...)
	add(5, []byte{1}, append(pointer, mint...))
	add(5, []byte{1}, append(append([]byte{20, 0}, sender...), 0))
	metadata := []byte{210, 225, 30, 162, 88, 184, 77, 141}
	for _, field := range []string{cfg.Name, cfg.Unit, cfg.MetadataURI} {
		metadata = binary.LittleEndian.AppendUint32(metadata, uint32(len(field)))
		metadata = append(metadata, field...)
	}
	add(5, []byte{1, 0, 1, 0}, metadata)
	ataProgram := byte(6)
	if recipient == 0 {
		ataProgram = 3
	}
	add(ataProgram, []byte{0, 2, recipient, 1, 4, 5}, []byte{1})
	add(5, []byte{1, 2, 0}, binary.LittleEndian.AppendUint64([]byte{7}, 1))
	add(5, []byte{1, 0}, []byte{6, 0, 0})
	return msg
}
func solanaValidMint(tx *db.NFTTransaction, sender string) bool {
	if tx == nil || tx.Operation != "mintAndTransfer" || len(tx.Raw) < 197 || len(tx.Raw) > 1232 || tx.Raw[0] != 2 || tx.Hash != base58.Encode(tx.Raw[1:65]) || sender != base58.Encode(tx.Raw[133:165]) {
		return false
	}
	return ed25519.Verify(tx.Raw[133:165], tx.Raw[129:], tx.Raw[1:65]) && ed25519.Verify(tx.Raw[165:197], tx.Raw[129:], tx.Raw[65:129])
}
