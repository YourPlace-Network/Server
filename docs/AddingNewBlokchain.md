# Adding a blockchain

Start with `rg -in 'algorand|ethereum|\bbase\b|solana' src main.go snapshot gateway .github`. Check wallet names, symbols, address formats and naming suffixes too. Keep protocol details inside the chain modules.

## Integration checklist

- [ ] Register the network in `src/core/var.go` and `blockchain.go`. Define mainnet identity, endpoint configuration, rate limits, units and finality.
- [ ] Implement `<chain>.go`, `<chain>_rpc.go`, `<chain>_indexer.go` and `<chain>_minter.go`. Bound RPC responses, deadlines and retries. Keep provider credentials on the server.
- [ ] Validate canonical addresses and transaction IDs in Go and TypeScript. Preserve case. Verify signed domain-bound, single-use login challenges and session authority.
- [ ] Add wallet dispatch for balance, price, names, avatars and NFTs. Check sender identity, fees, issuance limits, expiry, rebroadcast and finalized delivery.
- [ ] Add chain tables and indexes to SQLite and MySQL. Bump the schema version and both migration paths. Check fresh installs, upgrades, case-sensitive joins, search, feeds and files.
- [ ] Verify successful finalized transactions, signers and targets. Send validated payloads to `tokenizeYourPlacePayload`. Check ordering, pagination, interrupted runs, history limits and resets.
- [ ] Wire startup, scheduling, battery controls, RPS, settings, gateway permissions and snapshot export. Explain what catch-up retrieves.
- [ ] Add the browser wallet module, login button, reconnect, redirect, explorer links, account status and icons. Reuse `YP` for posts, comments, reactions, follows, files and profile edits.
- [ ] Check search, previews, NFT controls and settings at 360, 704 and desktop widths. Use text nodes, sanitized URLs and existing rich-text sanitizers for untrusted content.
- [ ] Update dependency manifests, lockfiles, CI and credential provisioning. Run Go checks, TypeScript checks and the production bundle. Review with a real wallet before enabling minting.

## Solana operator notes

Use Phantom on mainnet. Set a public HTTPS RPC in Settings → Blockchain → Solana, or supply `SOLANA_RPC_URL` through the environment. Use the environment for credentialed endpoints. The server checks the genesis hash. `SOLANA_RPC_THROTTLE` defaults to 5 requests per second.

The client signs a legacy transaction with a zero-lamport transfer to the SHA-256 reference for `YourPlace:solana:v1` and a signer-bound SPL Memo. The 900-byte client limit includes the protocol envelope. Catch Up replays finalized reference history from RPC, subject to provider retention and the configured history window. Reset clears cached Solana data. Snapshot export is optional.

| Gateway setting | Purpose |
| --- | --- |
| `SOLANA_RPC_URL` secret | Mainnet RPC with transaction history |
| `SOLANA_SNS_URL` secret | Optional SNS SDK proxy for names and avatars |
| `SOLANA_RPC_THROTTLE` variable | Request limit from 1 to 1000 |
| `YOURPLACE_MINTER_SOLANA_PRIVATE_KEY` secret | Optional base58-encoded 64-byte keypair matching the registered sender |
| `SOLANA_SNAPSHOT_PUBLIC_RPC_URL` variable | Optional public snapshot RPC without credentials |

The gateway provisioning job uses the existing SSM tunnel. Configure `SSM_PLUGIN_PACKAGE_URL` and `SSM_PLUGIN_PACKAGE_SHA256` if needed. Rerun provisioning after a process restart. Welcome NFTs mint directly to the recipient's associated Token-2022 account. Use IPFS metadata, a funded sender and a cost cap in lamports. The gallery reads single-supply Token-2022 mints with embedded metadata and revoked mint authority.
