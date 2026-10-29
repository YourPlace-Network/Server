# Welcome NFT

One Server binary; the existing cron runs the durable minter every minute, including when indexing is disabled. Configure it under **Settings > Content > NFT** as the server owner or configured NFT operator. Auto-Minting defaults off.

## Settings Setup

The operator defaults to the server owner. Choose the welcome NFT, select networks, set the daily limit, and Save. Each network has one Enabled switch, with separate registration and credential status.

Issuing addresses are derived from provisioned or OS-stored keys. Saving confirms the displayed addresses; saving a key alone does not register wallets or enable minting. Operator Settings has its own Save operator button. Each network's Advanced section contains signing credentials, address overrides, collection approvals, and ETH/ALGO cost limits.

Base/Ethereum mainnet IDs are automatic. Algorand reads and pins its genesis hash on first registration. Existing approved collection/hash pairs are reused. The existing Base collection address is prefilled, but still needs an approved runtime hash. No approved deployment hashes or Ethereum default deployment are bundled, so initial EVM approval remains explicit under Advanced.

Empty cost limits request estimates after registration. Review the suggested values and Save again. Algorand suggestions include the configured recipient funding allowance and group fees. The UI converts ETH/ALGO exactly into integer chain units.

Unchanged registration saves preserve minting and credentials. Changed registration pauses minting until the complete settings save succeeds. Matching keys remain loaded; an operator change clears all keys, and a sender change clears that network's mismatched key. Existing grants retain their original recipient, sender, collection, and metadata.

Registration precedence: **Gateway environment override > saved Settings > server owner**. Leave `YOURPLACE_MINTER_REGISTRATION` unset to configure through Settings. Overrides remain supported and read-only in the UI. A Gateway without a valid owner requires server setup or a trusted deployment registration; visitors cannot claim ownership.

## Install Secrets

1. In the Server GitHub repository: **Settings > Secrets and variables > Actions > New repository secret**.
2. Add one secret per chain used, with the raw value (no JSON):
   - `YOURPLACE_MINTER_BASE_PRIVATE_KEY`: Base private key.
   - `YOURPLACE_MINTER_ETHEREUM_PRIVATE_KEY`: Ethereum private key.
   - `YOURPLACE_MINTER_ALGORAND_RECOVERY_PHRASE`: Algorand account recovery phrase.
3. Run **Actions > Gateway > Run workflow** on `chad`. Use `bootstrap_only=true` if this code is already deployed; otherwise deploy normally.
4. Refresh NFT Settings, confirm the issuing addresses, select the NFT/networks, and Save.

Use the issuing account's key, not its address. EVM keys optionally include `0x`.

Alternatively, open **Settings > Content > NFT > Auto-Minting**, select the network, and open its **Advanced** section. Enter the private key (Base/Ethereum) or recovery phrase (Algorand), then **Save key**. The field clears after submission; saved secrets are never returned to the browser. Storage uses macOS Keychain, Windows Credential Manager, or Linux Secret Service through `secret-tool`. Linux needs an unlocked Secret Service accessible to the Server process; a headless container without one reports a storage error. Use the GitHub/SSM path there.

The same three variable names are supported directly in the Server process environment. A nonempty environment variable takes precedence over OS storage, even if invalid. SSM-provisioned keys also disable Settings key entry for that chain for the current process. OS entries are scoped to the operator identity and chain; startup validates them against registered senders. Changing operator does not give the new operator access to the previous operator's stored keys. A locked/unavailable OS store leaves signing paused.

Credential provisioning runs in the `yourplace` GitHub environment; deployment remains in `production`. Ensure `yourplace` permits the deployment branch. The old combined `YOURPLACE_MINTER_CREDENTIALS` secret is no longer read and can be deleted after migration. If the SSM plugin variables were environment-scoped in `production`, also make them available in `yourplace` or at repository scope.

AWS prerequisites: apply the Gateway IAM change, enable SSM connectivity, and disable host swap. If the runner lacks Session Manager, set `SSM_PLUGIN_PACKAGE_URL` and `SSM_PLUGIN_PACKAGE_SHA256` to the approved package URL/checksum. No new service or AWS access-key secret is required.

After a restart, environment and OS-stored keys load automatically. SSM-only keys require bootstrap again. An operator change clears loaded keys; provision keys for the new operator before resuming. Unchanged saves do not require it.

The picker uses the same collections supported by the profile gallery. Sources must have `ipfs://CID` JSON metadata with `name` and `image`, IPFS file-CID media, no ARC-3 `extra_metadata`, and media no larger than 64 MiB. Algorand sources must be supply-one ARC-3 assets. The uploader produces this metadata format. Selection works while Auto-Minting is off and does not require gateway signing keys. Asset labels are shortened to Algorand's limits; the metadata name and description remain unchanged.

The GitHub workflow sends wallet keys through an IAM-authorized SSM tunnel to a dedicated host-loopback port and holds them in Server memory. That path does not write keys to OS storage, the database, Docker environment, SSM command parameters, or application logs. Settings writes only to OS secret storage. Use HTTPS for remote Settings access. Treat host administrators, the runner, and other containers on that host as trusted. The bootstrap listener is not a public HTTP route.

For **SSM-only credentials**, signing pauses after a process restart until the Gateway workflow is dispatched with `bootstrap_only=true`. Already-submitted transactions can still be confirmed. The usual deployment performs bootstrap automatically. Missing credentials do not disable login. If an OS key was previously saved, it is eligible for fallback at restart when no process environment override exists; the SSM step takes precedence once run.

## Limits and Ownership

- Daily limit `0` means unlimited. A positive limit reserves at most that many new grants per UTC day across all chains. Excess grants wait; retries, confirmations, and delivery do not consume another allowance. This is a quantity cap, not a currency budget or proof of unique humans.
- The daily-limit label estimates USD minting cost using current fees and spot prices, refreshed once per minute while visible. It assumes all allowed mints use the most expensive enabled chain. EVM estimates include the contract mint fee, simulated gas with the minter's safety margin, and Base's L1 fee estimate; Algorand uses its creation transaction fee. Delivery, recipient funding, and locked balances are excluded. Missing templates, RPC failures, or unavailable prices show an unavailable estimate, not zero. Estimates never sign or broadcast transactions.
- Cost ceilings are entered in **ETH/ALGO** and stored as integer wei/microAlgos. They apply separately to mint and delivery. Base includes an L1-fee estimate; later fee movement cannot be strictly capped by a legacy transaction. Algorand delivery includes the top-up and group fees. A completely unfunded recipient requires a top-up allowance of at least 0.2 ALGO. Issuer minimum-balance reserves also require funding.
- Algorand recipients accept through Pera. The gateway pays the required top-up and all group fees. The ASA has no manager, reserve, freeze, or clawback authority from creation. Asset destruction is permanently unavailable. Expired *unsigned* acceptance can be renewed for the same NFT.
- EVM mints go to the gateway, then transfer to the recipient. Successful finalized delivery completes the entitlement permanently, even if the recipient later transfers or burns it.

## Recovery and Backups

- First login is local to this database. Earlier sessions cannot be reconstructed; logins while disabled or on an unconfigured chain are recorded without a retroactive grant.
- Pausing globally or excluding a chain stops its new signatures/submissions, not confirmation checks. Grants keep their original sender, collection, and metadata. Current cost limits apply before new signing; an already-signed transaction cannot be edited. Drain outstanding grants before changing signer registration or removing credentials.
- Retry resumes a grant. It never creates a replacement for an uncertain transaction. Signed bytes and transaction IDs are journaled before submission. An unknown, expired, or externally replaced transaction requires chain reconciliation; do not delete its journal or reset its grant to force a new mint.
- Once the Algorand node advances beyond a journaled transaction's validity window, the grant stays in attention with its journal intact but releases the signer for other grants. Retry only reconciles that transaction; it never rebroadcasts an expired transaction or remints the NFT. Unresolved attention records that still block a signer are rechecked daily.
- Back up the **entire operational database**, including `local_profiles` and all `auto_nft_*` tables. Distributed snapshots intentionally exclude them and cannot restore first-login history. Pause and reconcile on-chain transactions before resuming an old backup. Database deletion loses local entitlement history.

Before enabling production issuance, exercise crash/restart, authorization, duplicate-login, fee-limit, Pera, and ownership scenarios in isolated staging or chain forks. Base/Ethereum signing remains mainnet-ID-only. A passing compile or UI check is not an on-chain acceptance test.

## Operator Access

- **NFT operator not configured:** No valid server owner or saved NFT operator exists. Complete local server setup; Gateway deployments can alternatively supply a public registration override.
- **Sign in:** Complete wallet login, not just wallet connection. After signing in, return to Settings > Content > NFT.
- **Wallet mismatch:** Sign in with the exact registered network and wallet. EVM address casing does not matter, but Base and Ethereum are separate identities.

Operator registration is public configuration, not a signing credential. No private key or recovery phrase is needed to access settings or choose the template. Missing runtime signing keys pause issuance only.

## Security Audit: 2026-09-27

- Algorand users must sign in again after this update. Sessions now retain the verified on-chain authorizer, including through cookie rotation. Each authenticated request rechecks it with a three-second timeout; an authority change invalidates the session. Node outages deny protected requests without revoking otherwise valid sessions. Multisignature and logic-signature login formats are unsupported.
- Settings writes recheck operator authority before committing. Removing a collection or its reviewed code hash prevents further signing/submission for its queued grants. Recipient approval RPC calls no longer hold the whole minter's lock; grant revisions prevent stale updates.
- NFT request bodies are capped before CSRF parsing. Receipt identity, numeric bounds, and opt-in/group/signature checks reject malformed inputs. Browser acceptance also checks the authenticated grant's genesis hash, issuer, asset, and recipient.
- RPC nodes are trusted infrastructure: consistency checks cannot authenticate fabricated chain history from a compromised provider. Use operator-controlled endpoints. A configured runtime hash is not a substitute for manually reviewing the deployed EVM contract's ownership and upgrade powers.
- Host administrators, deployment runners, and containers on the host remain trusted. SSM credentials remain memory-only; the optional Settings path now stores credentials in the OS secret store.
- Isolated checks passed on SQLite and MariaDB (the MySQL engine): rekey/login/session handling, cookie rotation, RPC failure handling, operator handover, CSRF/body limits, and expired-grant signer release without broadcasts. Forty in-memory acceptance cases passed with a stubbed wallet signer. Go build/package checks, selected existing tests, TypeScript, and the frontend build passed; webpack retains two existing dependency warnings.
- Malformed EVM receipts (missing block number, null log, wrong transaction hash) retained the journal without advancement or broadcast. Desktop/mobile settings checks passed at 1440, 704, and 360 pixels. Full `go test ./...` remains blocked by existing integration prerequisites: snapshot CSRF/server access and the macOS helper socket; the helper test panics after its connection failure.
- No new automated test files or real transactions were used. Live wallet, deployed-contract, and full crash/restart acceptance remain release requirements.
