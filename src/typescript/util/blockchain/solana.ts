import {Keypair, PublicKey, SystemProgram, Transaction, TransactionInstruction} from "@solana/web3.js";
import {Buffer} from "buffer";
import bs58 from "bs58";
import {ShowToast} from "../../components/toast";
import {PersistentCache} from "../cache";
import {getBlockchainUrl} from "../domFactory";
import {CIDToSubdomainURL} from "../ipfs";
import {HttpGetJson, HttpPostJson} from "../network";
import {IsValidIpfsCid, IsValidSolanaAddress, IsValidSolanaTxId, XSSSanitizeValue} from "../security";
import {type CollectibleData, GetAddress} from "./wallet";

interface PhantomProvider {
    isPhantom: boolean;
    isConnected: boolean;
    publicKey: PublicKey | null;
    connect(options?: {onlyIfTrusted: boolean}): Promise<{publicKey: PublicKey}>;
    disconnect(): Promise<void>;
    signMessage(message: Uint8Array, encoding: "utf8"): Promise<{signature: Uint8Array}>;
    signAndSendTransaction(transaction: Transaction): Promise<{signature: string}>;
}
const avatarCache = new PersistentCache("solana_avatar");
const nameCache = new PersistentCache("solana_name");
const associatedProgram = new PublicKey("ATokenGPvbdGVxr1b2hvZbsiqW5xWH25efTNsLJA8knL");
const memoProgram = new PublicKey("MemoSq4gqABAXKb96qnH8TysNcWxMyWCqXgDLGmfcHr");
const reference = new PublicKey("4r4DAYgTKxGkFMrnix5LVgU9N46S2m8PRSEwcb691wnj");
const tokenProgram = new PublicKey("TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb");

export async function phantomSolanaAuthLogin(): Promise<string> {
    const provider = phantomSolanaGetProvider();
    const address = GetAddress();
    const csrf = (document.getElementById("csrfToken") as HTMLInputElement)?.value;
    if (!provider || !address || !csrf || solanaConnectedAddress() !== address) return "";
    const [status, challenge] = await HttpGetJson("/login/nonce");
    if (status !== 200 || challenge?.domain !== window.location.host || !/^[a-f0-9]{128}$/.test(challenge?.nonce)) return "";
    const message = challenge.domain + " wants you to sign in with your Solana account:\n" + address + "\n\nSign in to YourPlace\n\nNonce: " + challenge.nonce;
    try {
        const signed = await provider.signMessage(new TextEncoder().encode(message), "utf8");
        const signature = bs58.encode(signed.signature);
        const [code] = await HttpPostJson("/login/wallet/solana", {address, nonce: challenge.nonce, signature}, csrf);
        return code === 200 ? "success" : "";
    } catch { return ""; }
}
export async function phantomSolanaConnectWallet(silent = false): Promise<string> {
    const provider = phantomSolanaGetProvider();
    if (!provider) {
        if (!silent) window.open("https://phantom.app/", "_blank", "noopener,noreferrer");
        return "";
    }
    try {
        if (provider.isConnected) return solanaConnectedAddress();
        const response = await provider.connect({onlyIfTrusted: silent});
        const address = response.publicKey.toBase58();
        return IsValidSolanaAddress(address) ? address : "";
    } catch { return ""; }
}
export async function phantomSolanaTxn(payload: string, destination?: string): Promise<string> {
    const sender = solanaSender();
    if (!sender || (destination && !IsValidSolanaAddress(destination))) return "";
    const data = Buffer.from(payload, "utf8");
    if (data.length > 900) {
        ShowToast("Solana messages can contain up to 900 bytes including attachments. Shorten the message and try again.");
        return "";
    }
    const tx = new Transaction().add(
        SystemProgram.transfer({fromPubkey: sender, toPubkey: destination ? new PublicKey(destination) : reference, lamports: 0}),
        new TransactionInstruction({programId: memoProgram, keys: [account(sender, false, true)], data})
    );
    return send(tx, sender);
}
export async function solanaBurnCollectible(tokenId: string): Promise<boolean> {
    const sender = solanaSender();
    if (!sender || !IsValidSolanaAddress(tokenId)) return false;
    const mint = new PublicKey(tokenId);
    const tx = new Transaction().add(tokenInstruction([account(associatedAccount(sender, mint), true), account(mint, true), account(sender, false, true)], Buffer.from([8,1,0,0,0,0,0,0,0])));
    return !!await send(tx, sender);
}
export function solanaConnectedAddress(): string {
    const provider = phantomSolanaGetProvider();
    const address = provider?.publicKey?.toBase58() || "";
    return provider?.isConnected && IsValidSolanaAddress(address) ? address : "";
}
export async function solanaDisconnectWallet() {
    await phantomSolanaGetProvider()?.disconnect().catch(() => {});
}
export function solanaExplorerLink(kind: "address" | "tx", value: string): string {
    const site = getBlockchainUrl("solana");
    if (!site || !(kind === "tx" ? IsValidSolanaTxId(value) : IsValidSolanaAddress(value))) return "";
    const url = new URL(site);
    url.hostname = "explorer." + url.hostname;
    url.pathname = "/" + kind + "/" + value;
    return url.href;
}
export async function solanaGetCollectibles(address: string): Promise<CollectibleData[]> {
    if (!IsValidSolanaAddress(address)) return [];
    const [status, assets] = await HttpGetJson("/rpc/solana/collectibles?address=" + address);
    const items: CollectibleData[] = [];
    if (status !== 200 || !Array.isArray(assets)) return items;
    for (const asset of assets) {
        if (!IsValidSolanaAddress(asset?.Mint) || typeof asset.URI !== "string" || !IsValidIpfsCid(asset.URI)) continue;
        const url = CIDToSubdomainURL(asset.URI);
        if (!url) continue;
        const [code, metadata] = await HttpGetJson(url);
        if (code !== 200 || typeof metadata?.image !== "string" || !IsValidIpfsCid(metadata.image)) continue;
        items.push({
            blockchain: "solana", canBurn: true, contractAddress: asset.Mint, creator: IsValidSolanaAddress(asset.Creator) ? asset.Creator : "",
            description: typeof metadata.description === "string" ? XSSSanitizeValue(metadata.description.slice(0, 2048)) : "",
            imageUrl: metadata.image, mimeType: typeof metadata.image_mimetype === "string" && /^video\/(mp4|webm|ogg)$/.test(metadata.image_mimetype) ? metadata.image_mimetype : "image/png", name: XSSSanitizeValue(String(asset.Name).slice(0, 128)), tokenId: asset.Mint,
        });
    }
    return items;
}
export async function solanaGetProfile(address: string, field: "name" | "avatar" | "description"): Promise<string> {
    if (!IsValidSolanaAddress(address)) return "";
    const cache = field === "avatar" ? avatarCache : field === "name" ? nameCache : null;
    const cached = cache?.get<string>(address);
    if (cached) return cached;
    const [code, response] = await HttpGetJson("/profile/" + field + "/solana/" + address);
    const value = response?.[field === "avatar" ? "avatarAddress" : field];
    if (code !== 200 || typeof value !== "string") return "";
    if (value.trim()) cache?.set(address, value.trim());
    return value.trim();
}
export async function solanaGetTransferFeeEstimate(tokenId: string, address: string): Promise<string> {
    const sender = solanaSender();
    if (!sender || !IsValidSolanaAddress(address) || !IsValidSolanaAddress(tokenId)) return "--";
    const path = "/rpc/solana/transferFee?mint=" + tokenId + "&address=" + address + "&sender=" + sender.toBase58();
    const [status, result] = await HttpGetJson(path);
    return status === 200 && Number.isSafeInteger(result?.fee) && result.fee > 0 ? (result.fee / 1e9) + " SOL" : "--";
}
export async function solanaMintCollectible(uri: string, name: string, unit: string): Promise<boolean> {
    const sender = solanaSender();
    if (!sender || !IsValidIpfsCid(uri)) return false;
    const fields = [name, unit, uri.startsWith("ipfs://") ? uri : "ipfs://" + uri].map(value => Buffer.from(value));
    const metadata = Buffer.concat([Buffer.from([210,225,30,162,88,184,77,141]), ...fields.flatMap(field => {
        const length = Buffer.alloc(4);
        length.writeUInt32LE(field.length);
        return [length, field];
    })]);
    if (metadata.length > 300) return false;
    const [status, result] = await HttpGetJson("/rpc/solana/rent?size=" + (234 + 64 + metadata.length));
    if (status !== 200 || !Number.isSafeInteger(result?.rent) || result.rent <= 0 || result.rent > 10000000) return false;
    const mintKey = Keypair.generate();
    const mint = mintKey.publicKey;
    const authority = account(sender, false, true);
    const writableMint = account(mint, true);
    const tx = new Transaction().add(
        SystemProgram.createAccount({fromPubkey: sender, newAccountPubkey: mint, lamports: result.rent, space: 234, programId: tokenProgram}),
        tokenInstruction([writableMint], Buffer.concat([Buffer.from([39,0]), Buffer.alloc(32), mint.toBuffer()])),
        tokenInstruction([writableMint], Buffer.concat([Buffer.from([20,0]), sender.toBuffer(), Buffer.from([0])])),
        tokenInstruction([writableMint, authority, writableMint, authority], metadata),
        createAssociatedAccount(sender, sender, mint),
        tokenInstruction([writableMint, account(associatedAccount(sender, mint), true), authority], Buffer.from([7,1,0,0,0,0,0,0,0])),
        tokenInstruction([writableMint, authority], Buffer.from([6,0,0]))
    );
    try { return !!await send(tx, sender, mintKey); }
    finally { mintKey.secretKey.fill(0); }
}
export async function solanaTransferCollectible(tokenId: string, address: string): Promise<boolean> {
    const sender = solanaSender();
    if (!sender || !IsValidSolanaAddress(address) || !IsValidSolanaAddress(tokenId)) return false;
    const mint = new PublicKey(tokenId);
    const owner = new PublicKey(address);
    const tx = new Transaction().add(
        createAssociatedAccount(sender, owner, mint),
        tokenInstruction([account(associatedAccount(sender, mint), true), account(mint), account(associatedAccount(owner, mint), true), account(sender, false, true)], Buffer.from([12,1,0,0,0,0,0,0,0,0]))
    );
    return !!await send(tx, sender);
}
function account(pubkey: PublicKey, isWritable = false, isSigner = false) {
    return {pubkey, isWritable, isSigner};
}
function associatedAccount(owner: PublicKey, mint: PublicKey) {
    return PublicKey.findProgramAddressSync([owner.toBuffer(), tokenProgram.toBuffer(), mint.toBuffer()], associatedProgram)[0];
}
function createAssociatedAccount(sender: PublicKey, owner: PublicKey, mint: PublicKey) {
    return new TransactionInstruction({
        programId: associatedProgram,
        keys: [account(sender, true, true), account(associatedAccount(owner, mint), true), account(owner), account(mint), account(SystemProgram.programId), account(tokenProgram)],
        data: Buffer.from([1]),
    });
}
function phantomSolanaGetProvider(): PhantomProvider | null {
    const provider = (window as Window & {phantom?: {solana?: PhantomProvider}}).phantom?.solana;
    return provider?.isPhantom ? provider : null;
}
async function send(tx: Transaction, sender: PublicKey, mint?: Keypair): Promise<string> {
    const provider = phantomSolanaGetProvider();
    const [status, result] = await HttpGetJson("/rpc/solana/blockhash");
    if (status !== 200 || typeof result?.blockhash !== "string") {
        ShowToast("Solana RPC unavailable. Check the node in Settings.");
        return "";
    }
    if (!provider || sender.toBase58() !== solanaConnectedAddress()) return "";
    try {
        tx.recentBlockhash = new PublicKey(result.blockhash).toBase58();
        tx.feePayer = sender;
        if (mint) tx.partialSign(mint);
        const {signature} = await provider.signAndSendTransaction(tx);
        return IsValidSolanaTxId(signature) ? signature : "";
    } catch { return ""; }
}
function solanaSender(): PublicKey | null {
    const address = solanaConnectedAddress();
    return address && address === GetAddress() ? new PublicKey(address) : null;
}
function tokenInstruction(keys: ReturnType<typeof account>[], data: Buffer) {
    return new TransactionInstruction({programId: tokenProgram, keys, data});
}
