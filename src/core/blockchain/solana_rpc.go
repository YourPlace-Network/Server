package blockchain

import (
	"YourPlace/src/core/security"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
	"syscall"

	"github.com/mr-tron/base58"
	"golang.org/x/time/rate"
)

type solanaRPC struct {
	sns      string
	endpoint string
	limiter  *rate.Limiter
	verified atomic.Bool
}
type solanaBlockhash struct {
	Blockhash            string
	LastValidBlockHeight uint64
}

var solanaFinalized = map[string]string{"commitment": "finalized"}
var solanaHTTP = &http.Client{
	Timeout:       blockchainRPCTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{DialContext: (&net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		ip, _, err := net.SplitHostPort(address)
		if err != nil || !security.IsPublicIP(ip) || !net.ParseIP(ip).IsGlobalUnicast() {
			return errors.New("invalid Solana RPC host")
		}
		return nil
	}}).DialContext},
}

func IsValidSolanaRPC(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	return err == nil && len(endpoint) <= 2048 && security.IsValidURL(endpoint) && parsed.Scheme == "https" && parsed.User == nil && parsed.Fragment == "" && parsed.Hostname() != ""
}
func (sol *Solana) HandleWalletRPC(w http.ResponseWriter, r *http.Request) {
	rpc := sol.rpc.Load()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/rpc/solana/blockhash":
		hash, err := rpc.latest(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"blockhash": hash.Blockhash})
	case "/rpc/solana/transferFee":
		params := r.URL.Query()
		fee, err := rpc.transferFee(r.Context(), params.Get("sender"), params.Get("address"), params.Get("mint"))
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(map[string]uint64{"fee": fee})
	case "/rpc/solana/rent":
		size, err := strconv.Atoi(r.URL.Query().Get("size"))
		if err != nil || size < solanaAccountSize || size > 600 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var rent uint64
		if rpc.call(r.Context(), "getMinimumBalanceForRentExemption", []any{size}, &rent) != nil || rent == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(map[string]uint64{"rent": rent})
	case "/rpc/solana/collectibles":
		address := r.URL.Query().Get("address")
		if !security.IsValidSolanaAddress(address) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		assets, err := rpc.collectibles(r.Context(), address)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		json.NewEncoder(w).Encode(assets)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
func (rpc *solanaRPC) call(ctx context.Context, method string, params []any, result any) error {
	if rpc == nil || !IsValidSolanaRPC(rpc.endpoint) {
		return errors.New("Solana RPC unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, blockchainRPCTimeout)
	defer cancel()
	if !rpc.verified.Load() && method != "getGenesisHash" {
		var genesis string
		if rpc.call(ctx, "getGenesisHash", []any{}, &genesis) != nil || genesis != solanaGenesis {
			return errors.New("network_mismatch")
		}
		rpc.verified.Store(true)
	}
	if err := rpc.limiter.Wait(ctx); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rpc.endpoint, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid Solana endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := solanaHTTP.Do(req)
	if err != nil {
		return errors.New("Solana RPC request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("Solana RPC unavailable")
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var reply struct {
		JSONRPC string
		ID      int
		Result  json.RawMessage
		Error   json.RawMessage
	}
	if err != nil || len(data) > limit || json.Unmarshal(data, &reply) != nil || reply.ID != 1 || reply.JSONRPC != "2.0" || (len(reply.Error) > 0 && string(reply.Error) != "null") || len(reply.Result) == 0 || string(reply.Result) == "null" {
		return errors.New("invalid Solana RPC response")
	}
	return json.Unmarshal(reply.Result, result)
}
func (rpc *solanaRPC) latest(ctx context.Context) (solanaBlockhash, error) {
	var result struct{ Value solanaBlockhash }
	if err := rpc.call(ctx, "getLatestBlockhash", []any{solanaFinalized}, &result); err != nil {
		return solanaBlockhash{}, err
	}
	if !solanaValidKey(result.Value.Blockhash) || result.Value.LastValidBlockHeight == 0 {
		return solanaBlockhash{}, errors.New("invalid blockhash")
	}
	return result.Value, nil
}
func (sol *Solana) provision(w http.ResponseWriter, r *http.Request) {
	var payload struct{ URL, Throttle, SNS string }
	current := sol.rpc.Load()
	if current == nil || current.endpoint != "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&payload) != nil || !IsValidSolanaRPC(payload.URL) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if payload.Throttle == "" {
		payload.Throttle = DefaultBlockchainNodes["solana"][1]
	}
	throttle, err := strconv.Atoi(payload.Throttle)
	if err != nil || throttle < 1 || throttle > 1000 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	rpc := &solanaRPC{endpoint: payload.URL, sns: payload.SNS, limiter: rate.NewLimiter(rate.Limit(throttle), 1)}
	if _, err := rpc.latest(r.Context()); err != nil || !sol.rpc.CompareAndSwap(current, rpc) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func solanaValidKey(key string) bool {
	if len(key) < 32 || len(key) > 44 {
		return false
	}
	data, err := base58.Decode(key)
	return err == nil && len(data) == 32 && base58.Encode(data) == key
}
