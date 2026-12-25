package blockchain

import (
	"YourPlace/src/core/db"
	"YourPlace/src/core/security"
	"YourPlace/src/core/services"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mr-tron/base58"
	"golang.org/x/time/rate"
)

const (
	solanaGenesis   = "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
	solanaMemo      = "MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr"
	solanaReference = "4r4DAYgTKxGkFMrnix5LVgU9N46S2m8PRSEwcb691wnj"
)

type Solana struct {
	rpc atomic.Pointer[solanaRPC]
}

func SolanaResolveIdentities(sol *Solana, database *db.Database) {
	if sol.rpc.Load().sns == "" {
		return
	}
	for _, address := range database.ProfileGetAddressesWithMissingEnsData("solana") {
		name, avatar := sol.ResolveENS(address)
		if name != "" {
			database.ProfileUpdateEnsData(address, "solana", name, avatar)
		}
	}
}
func SolanaVerifyLogin(domain, address, nonce, signature string) bool {
	if !security.IsValidSolanaAddress(address) || !security.IsValidTxHash(signature, "solana") || len(nonce) != 128 {
		return false
	}
	if _, err := hex.DecodeString(nonce); err != nil {
		return false
	}
	key, _ := base58.Decode(address)
	sig, _ := base58.Decode(signature)
	message := domain + " wants you to sign in with your Solana account:\n" + address + "\n\nSign in to YourPlace\n\nNonce: " + nonce
	return ed25519.Verify(key, []byte(message), sig)
}
func (sol *Solana) Configure(database *db.Database) {
	endpoint := os.Getenv("SOLANA_RPC_URL")
	if endpoint == "" {
		endpoint = database.SettingsGetValue("solanaURL")
	}
	throttle := os.Getenv("SOLANA_RPC_THROTTLE")
	if throttle == "" {
		throttle = database.SettingsGetValue("solanaThrottle")
	}
	rps, err := strconv.Atoi(throttle)
	if err != nil || rps < 1 || rps > 1000 {
		rps, _ = strconv.Atoi(DefaultBlockchainNodes["solana"][1])
	}
	sol.rpc.Store(&solanaRPC{endpoint: endpoint, sns: os.Getenv("SOLANA_SNS_URL"), limiter: rate.NewLimiter(rate.Limit(rps), 1)})
}
func (sol *Solana) Configured() bool {
	rpc := sol.rpc.Load()
	return rpc != nil && rpc.endpoint != ""
}
func (sol *Solana) GetBalance(address string) (uint64, error) {
	if !security.IsValidSolanaAddress(address) {
		return 0, errors.New("invalid Solana address")
	}
	var result struct{ Value uint64 }
	err := sol.rpc.Load().call(context.Background(), "getBalance", []any{address, solanaFinalized}, &result)
	return result.Value, err
}
func (sol *Solana) GetBlockNumber() (*big.Int, error) {
	var slot uint64
	err := sol.rpc.Load().call(context.Background(), "getSlot", []any{solanaFinalized}, &slot)
	return new(big.Int).SetUint64(slot), err
}
func (sol *Solana) GetPriceUSD() float64 {
	price, _ := services.CoinbaseGetPriceUSD("SOL")
	return price
}
func (sol *Solana) ResolveENS(address string) (string, string) {
	if !security.IsValidSolanaAddress(address) {
		return "", ""
	}
	var primary struct {
		Reverse string
		Stale   *bool
	}
	if !sol.snsLookup("primary-domain/"+address, &primary) || primary.Stale == nil || *primary.Stale || primary.Reverse == "" {
		return "", ""
	}
	label := strings.TrimSuffix(primary.Reverse, ".sns")
	name := label + ".sns"
	if sol.ResolveENSAddress(name) != address {
		return "", ""
	}
	var pic struct {
		Deserialized string
		Stale        *bool
	}
	if sol.snsLookup("record-v2/"+label+"/pic", &pic) && pic.Stale != nil && !*pic.Stale && len(pic.Deserialized) <= 2048 && security.IsValidURL(pic.Deserialized) && (strings.HasPrefix(pic.Deserialized, "https://") || strings.HasPrefix(pic.Deserialized, "ipfs://")) {
		return name, pic.Deserialized
	}
	return name, ""
}
func (sol *Solana) ResolveENSAddress(name string) string {
	valid, chain := security.IsValidENSName(name)
	var address string
	if !valid || chain != "solana" || len(name) > 68 || !sol.snsLookup("safe-resolve/"+name, &address) || !security.IsValidSolanaAddress(address) {
		return ""
	}
	return address
}
func (sol *Solana) Throttle() int {
	return int(sol.rpc.Load().limiter.Limit())
}
func (sol *Solana) snsLookup(path string, target any) bool {
	rpc := sol.rpc.Load()
	if !IsValidSolanaRPC(rpc.sns) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(rpc.sns, "/")+"/"+path, nil)
	if err != nil || rpc.limiter.Wait(ctx) != nil {
		return false
	}
	resp, err := solanaHTTP.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var response struct {
		S      string
		Result json.RawMessage
	}
	return resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&response) == nil && response.S == "ok" && json.Unmarshal(response.Result, target) == nil
}
