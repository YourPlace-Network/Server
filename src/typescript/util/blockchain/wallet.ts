/* This file contains all the functions related to the wallet.
It acts as a sort of logical "firewall" between individual blockchain implementations and the core business requirements
for the application. This code is stateful using localstorage to keep a few values:
    "walletSelection" = text base name of the wallet selected by the user
    "accountAddress" = wallet address of the user
*/
import {
    algoAcceptWelcomeNFT,
    algoAuthLogin,
    algoBurnCollectible,
    algoConnectAddress,
    algoConnectWallet,
    algoDisconnectWallet,
    algoFollowUser,
    algoGetAvatar,
    algoGetCollectibles,
    algoGetWalletConnectionStatus,
    algoGetName,
    algoGetTransferFeeEstimate,
    algoIsWalletConnected,
    algoMintCollectible,
    algoDeleteFiles,
    algoReconnectSession,
    algoSetBanner,
    algoSetBot,
    algoSetColors,
    algoSetDescription,
    algoSetLocation,
    algoSetMusicEmbed,
    algoSetName,
    algoSetNsfw,
    algoSetVertical,
    algoSetWebsite,
    algoPublishFiles,
    algoSubmitComment,
    algoSubmitCommentAttach,
    algoSubmitCommentAttachTx,
    algoSubmitDislike,
    algoSubmitEmojiReaction,
    algoSubmitLike,
    algoTransferCollectible,
    algoUnfollowUser,
    setAlgoAvatar,
    algoSubmitPost,
    algoSubmitPostAttachTx,
    setAlgoPostAttach,
} from "./algorand";
import {HttpGetJson} from "../network";
import {
    YP_NFT_CONTRACT_ADDRESS,
    baseAuthLogin,
    baseBurnCollectible,
    baseConnectAddress,
    baseConnectWallet,
    baseDisconnectWallet,
    baseFollowUser,
    baseGetAvatar,
    baseGetCollectibles,
    baseGetDescription,
    baseGetWalletConnectionStatus,
    baseIsWalletConnected,
    baseGetName,
    baseReconnectWallet,
    baseGetTransferFeeEstimate,
    baseMintCollectible,
    baseDeleteFiles,
    baseSetAvatar,
    baseSetBanner,
    baseSetBot,
    baseSetColors,
    baseSetDescription,
    baseSetLocation,
    baseSetMusicEmbed,
    baseSetName,
    baseSetNsfw,
    baseSetVertical,
    baseSetWebsite,
    basePublishFiles,
    baseSubmitComment,
    baseSubmitCommentAttach,
    baseSubmitDislike,
    baseSubmitEmojiReaction,
    baseSubmitLike,
    baseSubmitPost,
    baseSubmitPostAttach,
    baseTransferCollectible,
    baseTxn,
    baseUnfollowUser,
    mainnetBase,
} from "./base";
import {
    ethereumAuthLogin,
    ethereumBurnCollectible,
    ethereumConnectAddress,
    ethereumConnectWallet,
    ethereumDisconnectWallet,
    ethereumFollowUser,
    ethereumGetAvatar,
    ethereumGetCollectibles,
    ethereumGetDescription,
    ethereumGetWalletConnectionStatus,
    ethereumIsWalletConnected,
    ethereumGetName,
    ethereumReconnectWallet,
    ethereumGetTransferFeeEstimate,
    ethereumMintCollectible,
    ethereumDeleteFiles,
    ethereumSetAvatar,
    ethereumSetBanner,
    ethereumSetBot,
    ethereumSetColors,
    ethereumSetDescription,
    ethereumSetLocation,
    ethereumSetMusicEmbed,
    ethereumSetName,
    ethereumSetNsfw,
    ethereumSetVertical,
    ethereumSetWebsite,
    ethereumPublishFiles,
    ethereumSubmitComment,
    ethereumSubmitCommentAttach,
    ethereumSubmitDislike,
    ethereumSubmitEmojiReaction,
    ethereumSubmitLike,
    ethereumSubmitPost,
    ethereumSubmitPostAttach,
    ethereumTransferCollectible,
    ethereumTxn,
    ethereumUnfollowUser,
    mainnetEth,
} from "./ethereum";
import {
    hasLocalWalletEthereum,
    localWalletEthereumAuthLogin,
    localWalletEthereumBurnCollectible,
    localWalletEthereumConnect,
    localWalletEthereumDeleteFiles,
    localWalletEthereumDisconnect,
    localWalletEthereumFollowUser,
    localWalletEthereumGetCollectibles,
    localWalletEthereumMintCollectible,
    localWalletEthereumReconnect,
    localWalletEthereumSetAvatar,
    localWalletEthereumSetBanner,
    localWalletEthereumSetBot,
    localWalletEthereumSetColors,
    localWalletEthereumSetDescription,
    localWalletEthereumSetLocation,
    localWalletEthereumSetMusicEmbed,
    localWalletEthereumSetName,
    localWalletEthereumSetNsfw,
    localWalletEthereumSetVertical,
    localWalletEthereumSetWebsite,
    localWalletEthereumPublishFiles,
    localWalletEthereumSubmitComment,
    localWalletEthereumSubmitCommentAttach,
    localWalletEthereumSubmitDislike,
    localWalletEthereumSubmitEmojiReaction,
    localWalletEthereumSubmitLike,
    localWalletEthereumSubmitPost,
    localWalletEthereumSubmitPostAttach,
    localWalletEthereumTransferCollectible,
    localWalletEthereumTxn,
    localWalletEthereumUnfollowUser,
} from "./localWallet";
import {PersistentCache} from "../cache";
import {CIDToSubdomainURL} from "../ipfs";
import {HttpPostJson} from "../network";
import {IsValidAlgoAddress, IsValidBaseAddress, IsValidSolanaAddress, IsValidURL} from "../security";
import {decodeAddress} from "algosdk";
import {formatUnits, parseUnits} from "viem";
import {LogError, LogInfo} from "../log";
import * as solana from "./solana";
import {YP} from "../../services/yourplace";
import {ShowDialogModal, ShowDialogModalHTML} from "../../components/modalDialog";

// ---------- Types ---------- //
export type WalletAddressResult = {status: "success"; address: string} | {status: "cancelled"} | {status: "error"; message: string};
export interface CollectibleData {
    canBurn?: boolean;
    blockchain: string;
    contractAddress: string;
    creator: string;
    description: string;
    imageUrl: string;
    mimeType: string;
    name: string;
    tokenId: string;
}
export interface WalletConnectionStatus {
    address: string;
    blockchain: string;
    connected: boolean;
    name: string;
    wallet: string;
}

// ---------- Request Deduplication ---------- //
const inflight = new Map<string, Promise<any>>();
const supportedWallets = ["cbwalletbase", "localwalletethereum", "metamaskethereum", "pera", "phantomsolana"];
function Dedup<T>(key: string, fn: () => Promise<T>): Promise<T> {
    const existing = inflight.get(key);
    if (existing) {
        return existing as Promise<T>;
    }
    const promise = fn().finally(() => {
        inflight.delete(key);
    });
    inflight.set(key, promise);
    return promise;
}

// ---------- Cached Profile Lookups ---------- //
const cachedAvatars: Record<string, PersistentCache> = {
    "algorand": new PersistentCache("algo_avatar"),
    "base": new PersistentCache("base_avatar"),
    "ethereum": new PersistentCache("ethereum_avatar"),
    "solana": new PersistentCache("solana_avatar"),
};
const cachedNames: Record<string, PersistentCache> = {
    "algorand": new PersistentCache("algo_name"),
    "base": new PersistentCache("base_name"),
    "ethereum": new PersistentCache("ethereum_name"),
    "solana": new PersistentCache("solana_name"),
};
export function WalletGetCachedAvatar(chain: string, address: string): string | null {
    const cachedAvatar = cachedAvatars[chain]?.get<string>(address) ?? null;
    if (!cachedAvatar) {
        return null;
    }
    const normalizedAvatar = CIDToSubdomainURL(cachedAvatar);
    if (normalizedAvatar !== "") {
        if (normalizedAvatar !== cachedAvatar) {
            cachedAvatars[chain]?.set(address, normalizedAvatar);
        }
        return normalizedAvatar;
    }
    if (IsValidURL(cachedAvatar)) {
        return cachedAvatar;
    }
    return null;
}
export function WalletGetCachedName(chain: string, address: string): string | null {
    return cachedNames[chain]?.get<string>(address) ?? null;
}

// ---------- Connection ---------- //
export async function WalletLogin() {
    let wallet = GetWallet();
    let address = GetAddress();
    switch (wallet) {
        case "localwalletethereum":
            let localLoginStatus = await localWalletEthereumAuthLogin();
            if (localLoginStatus !== "success") {
                LogError("Failed to login with local wallet: " + localLoginStatus);
                return "";
            }
            return localLoginStatus;
        case "metamaskethereum":
            let ethLoginStatus = await ethereumAuthLogin();
            if (ethLoginStatus !== "success") {
                LogError("Failed to login to Ethereum wallet: " + ethLoginStatus);
                return "";
            }
            return ethLoginStatus;
        case "pera":
            if (!address) {
                LogError("No address found for Pera wallet login");
                return "";
            }
            return await algoAuthLogin(address);
        case "cbwalletbase":
            let loginStatus = await baseAuthLogin();
            if (loginStatus === "wallet_not_deployed") {
                return "wallet_not_deployed";
            }
            if (loginStatus === "popup_blocked") {
                ShowDialogModal("Your browser blocked the wallet popup. Please allow popups for this site and try again.");
                return "popup_blocked";
            }
            if (loginStatus !== "success") {
                LogError("Failed to login to Base wallet: " + loginStatus);
                return "";
            }
            return loginStatus;
        case "phantomsolana":
            return await solana.phantomSolanaAuthLogin();
        case null:
            LogError("No wallet selected");
            break;
        default:
            LogError("Invalid wallet selection");
            break;
    }
    LogError("Failed to login to wallet");
    return "";
}
export async function DisconnectWallet() {
    let wallet = GetWallet()!;
    const lastWallet = wallet || localStorage.getItem("lastWalletSelection");
    switch (wallet) {
        case "cbwalletbase":
            await baseDisconnectWallet();
            break;
        case "localwalletethereum":
            break;
        case "metamaskethereum":
            await ethereumDisconnectWallet();
            break;
        case "pera":
            await algoDisconnectWallet();
            break;
        case "phantomsolana":
            await solana.solanaDisconnectWallet();
            break;
    }
    SetWallet("");
    SetChain("");
    SetAddress("");
    const localWallets: Record<string, string> = {};
    for (let i = 0; i < localStorage.length; i++) {
        const key = localStorage.key(i);
        if (key?.startsWith("yp_local_wallet_")) {
            localWallets[key] = localStorage.getItem(key)!;
        }
    }
    localStorage.clear();
    for (const [key, value] of Object.entries(localWallets)) {
        localStorage.setItem(key, value);
    }
    if (lastWallet && supportedWallets.includes(lastWallet)) {
        localStorage.setItem("lastWalletSelection", lastWallet);
    }
    window.DisconnectWalletCallback();
}
export async function WalletConnectAddress(network: string): Promise<WalletAddressResult> {
    let address: string;
    try {
        switch (network) {
            case "base": address = await baseConnectAddress(); break;
            case "ethereum": address = await ethereumConnectAddress(); break;
            case "algorand": address = await algoConnectAddress(); break;
            case "solana": address = await solana.phantomSolanaConnectWallet(); break;
            default: return {status: "error", message: "Unsupported wallet network."};
        }
        if (!WalletValidateNFTField(network, "address", address)) return {status: "error", message: "The wallet returned an invalid address for this network."};
        return {status: "success", address};
    } catch (error: unknown) {
        let current = error;
        for (let depth = 0; depth < 5 && current && typeof current === "object"; depth++) {
            const reason = current as {code?: unknown; data?: {type?: unknown}; cause?: unknown};
            if (reason.code === 4001 || ["CONNECT_MODAL_CLOSED", "CONNECT_CANCELLED", "OPERATION_CANCELLED"].includes(String(reason.data?.type))) return {status: "cancelled"};
            current = reason.cause;
        }
        return {status: "error", message: "Unable to connect. Check your wallet and selected network, then try again."};
    }
}
export async function ConnectWallet(wallet: string): Promise<string> {
    switch (wallet) {
        case "cbwalletbase":
            LogInfo("Connecting to Base wallet");
            let addressBase = await baseConnectWallet();
            if (!addressBase || addressBase === "") {
                LogError("Base wallet returned empty address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to Base wallet: Empty address";
            }
            let validAddress = IsValidBaseAddress(addressBase);
            if (!validAddress) {
                LogError("Failed to connect to Base wallet: Connected address invalid");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to Base wallet 1: Connected address invalid";
            }
            SetWallet("cbwalletbase");
            SetChain("base");
            SetAddress(addressBase);
            return "success";
        case "localwalletethereum":
            LogInfo("Connecting to local Ethereum wallet");
            let addressLocal = await localWalletEthereumConnect();
            if (!addressLocal || addressLocal === "") {
                LogError("Local wallet returned empty address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to local wallet: Empty address";
            }
            if (!IsValidBaseAddress(addressLocal)) {
                LogError("Failed to connect to local wallet: Invalid address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to local wallet: Invalid address";
            }
            SetWallet("localwalletethereum");
            SetChain("base");
            SetAddress(addressLocal);
            return "success";
        case "metamaskethereum":
            LogInfo("Connecting to MetaMask Ethereum wallet");
            let addressEth = await ethereumConnectWallet();
            if (!addressEth || addressEth === "") {
                LogError("MetaMask returned empty address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to MetaMask wallet: Empty address";
            }
            if (!IsValidBaseAddress(addressEth)) {
                LogError("Failed to connect to MetaMask wallet: Invalid address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to MetaMask wallet: Invalid address";
            }
            SetWallet("metamaskethereum");
            SetChain("ethereum");
            SetAddress(addressEth);
            return "success";
        case "pera":
            LogInfo("Connecting to Pera wallet");
            let address = await algoConnectWallet("pera");
            if (!address || address === "") {
                LogError("Pera wallet returned empty address");
                SetWallet("");
                SetChain("");
                SetAddress("");
                return "Failed to connect to Pera wallet: Empty address";
            }
            if (IsValidAlgoAddress(address)) {
                SetWallet("pera");
                SetChain("algorand");
                SetAddress(address);
                return "success";
            }
            LogError("Failed to connect to Pera wallet: Invalid address");
            return "Failed to connect to Pera wallet: Invalid address";
        case "phantomsolana":
            let addressSolana = await solana.phantomSolanaConnectWallet();
            if (IsValidSolanaAddress(addressSolana)) {
                SetWallet("phantomsolana");
                SetChain("solana");
                SetAddress(addressSolana);
                return "success";
            } else {
                LogError("Failed to connect to Phantom wallet");
                return "Failed to connect to Phantom wallet on Solana";
            }
        default:
            LogError("Invalid wallet selection");
            break;
    }
    return "Wallet connect failed";
}
export async function EnsureWalletConnected(): Promise<boolean> {
    const wallet = GetWallet() || localStorage.getItem("lastWalletSelection");
    let address = "";
    let chain = "";
    if (!wallet || !supportedWallets.includes(wallet)) {
        return false;
    }
    localStorage.setItem("lastWalletSelection", wallet);
    try {
        switch (wallet) {
            case "cbwalletbase":
                address = await baseReconnectWallet();
                chain = "base";
                break;
            case "localwalletethereum":
                address = await localWalletEthereumConnect();
                chain = "base";
                break;
            case "metamaskethereum":
                address = await ethereumReconnectWallet();
                chain = "ethereum";
                break;
            case "pera":
                await algoReconnectSession();
                const status = await algoGetWalletConnectionStatus();
                address = status.connected ? status.address : "";
                chain = "algorand";
                break;
            case "phantomsolana":
                address = await solana.phantomSolanaConnectWallet(true);
                chain = "solana";
                break;
        }
        if (!address || !IsValidAddress(address, chain)) {
            return false;
        }
        SetWallet(wallet);
        SetChain(chain);
        SetAddress(address);
        return true;
    } catch (_) {
        return false;
    }
}
export async function ReconnectWallet() {
    let wallet = GetWallet();
    let address = GetAddress();
    if (!wallet || !address) {
        // No wallet or address stored - nothing to reconnect (this is normal on first visit)
        return;
    }
    switch (wallet) {
        case "cbwalletbase":
            // Only reconnect if we have stored credentials - don't prompt for new connection
            const wagmiStore = localStorage.getItem("yourplace.store");
            if (wagmiStore) {
                await baseReconnectWallet();
            }
            break;
        case "localwalletethereum":
            await localWalletEthereumReconnect();
            break;
        case "metamaskethereum":
            const ethWagmiStore = localStorage.getItem("yourplace_ethereum.store");
            if (ethWagmiStore) {
                await ethereumReconnectWallet();
            }
            break;
        case "pera":
            await algoReconnectSession();
            break;
        case "phantomsolana":
            await solana.phantomSolanaConnectWallet(true);
            break;
    }
}

// ---------- Getters ---------- //
export function GetAddress() {
    let address = localStorage.getItem("accountAddress");
    if (address !== null) {
        return address;
    }
    return null;
}
export function GetWallet() {
    let wallet = localStorage.getItem("walletSelection");
    if (wallet !== null && supportedWallets.includes(wallet)) {
        return wallet;
    }
    return null
}
export function GetChain() {
    const supportedChains = ["algorand", "base", "ethereum", "solana"];
    let chain = localStorage.getItem("blockchain");
    if (chain !== null && supportedChains.includes(chain)) {
        return chain;
    }
    return null;
}
export async function WalletGetAvatar(chain?: string, address?: string): Promise<string> {
    if (!chain) chain = GetChain()!;
    if (!address) address = GetAddress()!;
    return Dedup(chain + ":avatar:" + address, async () => {
        let avatar;
        switch (chain) {
            case "algorand":
                avatar = await algoGetAvatar(address!);
                break;
            case "base":
                avatar = await baseGetAvatar(address!);
                break;
            case "ethereum":
                avatar = await ethereumGetAvatar(address!);
                break;
            case "solana":
                avatar = await solana.solanaGetProfile(address!, "avatar");
                break;
        }
        if (avatar) {
            if (avatar.startsWith("ipfs://")) {
                return CIDToSubdomainURL(avatar) || "";
            }
            if (IsValidURL(avatar)) {
                return avatar;
            }
        }
        return "";
    });
}
export function WalletGetName(wallet: string): string;
export function WalletGetName(chain: string, address: string): Promise<string|null>;
export function WalletGetName(chainOrWallet: string, address?: string): string | Promise<string|null> {
    if (address === undefined) {
        switch (chainOrWallet) {
            case "cbwalletbase":
                return "Base";
            case "metamaskethereum":
                return "MetaMask";
            case "pera":
                return "Pera";
            case "phantomsolana":
                return "Phantom";
            default:
                return chainOrWallet;
        }
    }
    const chain = chainOrWallet;
    return Dedup(chain + ":name:" + address, async () => {
        let name;
        switch (chain) {
            case "algorand":
                name = await algoGetName(address);
                break;
            case "base":
                name = await baseGetName(address);
                break;
            case "ethereum":
                name = await ethereumGetName(address);
                break;
            case "solana":
                name = await solana.solanaGetProfile(address!, "name");
                break;
        }
        if (name) {
            return name;
        }
        return "";
    });
}
export async function WalletGetDescription(chain?: string, address?: string): Promise<string|null> {
    if (!chain) chain = GetChain()!;
    if (!address) address = GetAddress()!;
    return Dedup(chain + ":description:" + address, async () => {
        let description;
        switch (chain) {
            case "algorand":
                return null;
            case "base":
                description = await baseGetDescription(address!);
                break;
            case "ethereum":
                description = await ethereumGetDescription(address!);
                break;
            case "solana":
                description = await solana.solanaGetProfile(address!, "description");
                break;
        }
        if (description) {
            return description;
        }
        return null;
    });
}
export function WalletGetExplorerAddressLink(address: string, blockchain?: string) {
    let chain = blockchain || GetChain();
    if (chain == "algorand") {
        return `https://allo.info/account/${address}`;
    } else if (chain == "base") {
        return mainnetBase.explorerUrl + "/address/" + address;
    } else if (chain == "ethereum") {
        return mainnetEth.explorerUrl + "/address/" + address;
    } else if (chain == "solana") {
        return solana.solanaExplorerLink("address", address);
    }
    return "";
}
export function WalletGetNFTNetworks() {
    return [
        {network: "base", label: "Base", collection: true, chainIdLabel: "", credentialLabel: "Private key", currency: "ETH", decimals: 18, defaultContract: YP_NFT_CONTRACT_ADDRESS},
        {network: "ethereum", label: "Ethereum", collection: true, chainIdLabel: "", credentialLabel: "Private key", currency: "ETH", decimals: 18, defaultContract: ""},
        {network: "algorand", label: "Algorand", collection: false, chainIdLabel: "Genesis hash (base64)", credentialLabel: "Recovery phrase", currency: "ALGO", decimals: 6, defaultContract: ""},
        {network: "solana", label: "Solana", collection: false, chainIdLabel: "", credentialLabel: "Base58 private key", currency: "SOL", decimals: 9, defaultContract: ""},
    ];
}
export function WalletNFTAmountToUnits(network: string, amount: string): string | null {
    const chain = WalletGetNFTNetworks().find(chain => chain.network === network);
    if (!chain || !/^\d+(\.\d+)?$/.test(amount) || amount.length > 80 || (amount.split(".")[1]?.length || 0) > chain.decimals) return null;
    try {
        const units = parseUnits(amount, chain.decimals);
        return units < (1n << 128n) ? units.toString() : null;
    } catch { return null; }
}
export function WalletNFTUnitsToAmount(network: string, units: string): string {
    const chain = WalletGetNFTNetworks().find(chain => chain.network === network);
    if (!chain || !/^\d+$/.test(units) || units.length > 39) return "";
    try { return formatUnits(BigInt(units), chain.decimals); } catch { return ""; }
}
export function WalletNFTSuggestedCost(network: string, mintCost: number, topUp: string): string | null {
    const chain = WalletGetNFTNetworks().find(chain => chain.network === network);
    const funding = chain?.collection || network === "solana" ? "0" : WalletNFTAmountToUnits(network, topUp);
    if (!chain || funding === null || !Number.isFinite(mintCost) || mintCost <= 0 || mintCost > 1000000) return null;
    const precision = Math.min(chain.decimals, 9);
    const amount = (Math.ceil(mintCost * (chain.collection || network === "solana" ? 2 : 6) * 10 ** precision) / 10 ** precision).toFixed(precision);
    const fee = WalletNFTAmountToUnits(network, amount);
    return fee === null ? null : WalletNFTUnitsToAmount(network, (BigInt(fee) + BigInt(funding)).toString());
}
export function WalletValidateNFTField(network: string, kind: "address" | "codeHash" | "genesis", value: string): boolean {
    if (network === "solana") return kind === "address" && IsValidSolanaAddress(value);
    if (network !== "base" && network !== "ethereum" && network !== "algorand") return false;
    if (kind === "codeHash") return network !== "algorand" && /^0x[0-9a-fA-F]{64}$/.test(value) && !/^0x0{64}$/.test(value);
    if (kind === "genesis") {
        if (network !== "algorand" || !/^[A-Za-z0-9+/]{43}=$/.test(value)) return false;
        try {
            const bytes = atob(value);
            return bytes.length === 32 && btoa(bytes) === value && [...bytes].some(byte => byte.charCodeAt(0) !== 0);
        } catch { return false; }
    }
    if (network === "algorand") {
        if (!/^[A-Z2-7]{58}$/.test(value) || !IsValidAlgoAddress(value)) return false;
        try { return decodeAddress(value).publicKey.some(byte => byte !== 0); } catch { return false; }
    }
    return /^0x[0-9a-fA-F]{40}$/.test(value) && !/^0x0{40}$/.test(value) && IsValidBaseAddress(value);
}
export function WalletGetExplorerTxLink(tx: string, blockchain?: string) {
    if (tx == "") {
        return "";
    }
    let chain = blockchain || GetChain();
    if (chain == "algorand") {
        return `https://allo.info/tx/${tx}`;
    } else if (chain == "base") {
        return mainnetBase.explorerUrl + "/tx/" + tx;
    } else if (chain == "ethereum") {
        return mainnetEth.explorerUrl + "/tx/" + tx;
    } else if (chain == "solana") {
        return solana.solanaExplorerLink("tx", tx);
    }
    return "";
}
export function WalletGetYourPlaceAddressLink(address: string, blockchain?: string) {
    let chain = blockchain || GetChain();
    if (chain == "algorand") {
        return `/p/algorand/${address}`;
    } else if (chain == "base") {
        return `/p/base/${address}`;
    } else if (chain == "ethereum") {
        return `/p/ethereum/${address}`;
    } else if (chain == "solana") {
        return `/p/solana/${address}`;
    } else {
        return `/p/${address}`;
    }
}

// ---------- Setters ---------- //
export function SetWallet(wallet: string) {
    if (wallet === "") {
        localStorage.removeItem("walletSelection");
    } else {
        localStorage.setItem("walletSelection", wallet);
        localStorage.setItem("lastWalletSelection", wallet);
    }
}
export function SetAddress(address: string) {
    if (address === "") {
        localStorage.removeItem("accountAddress");
    } else {
        localStorage.setItem("accountAddress", address);
    }
}
export function SetChain(chain: string) {
    if (chain === "") {
        localStorage.removeItem("blockchain");
    } else {
        localStorage.setItem("blockchain", chain);
    }
}
export async function WalletSetAvatar(avatarURL: string): Promise<boolean> {
    if (!IsValidURL(avatarURL)) {
        return false;
    }
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetAvatar(avatarURL);
        case "localwalletethereum":
            return !!await localWalletEthereumSetAvatar(avatarURL);
        case "metamaskethereum":
            return !!await ethereumSetAvatar(avatarURL);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataAvatar(avatarURL));
        case "pera":
            await setAlgoAvatar(avatarURL);
            return true;
    }
    return false;
}
export async function WalletSetBanner(bannerURL: string): Promise<boolean> {
    if (!IsValidURL(bannerURL)) {
        return false;
    }
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetBanner(bannerURL);
        case "localwalletethereum":
            return !!await localWalletEthereumSetBanner(bannerURL);
        case "metamaskethereum":
            return !!await ethereumSetBanner(bannerURL);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataBanner(bannerURL));
        case "pera":
            return await algoSetBanner(bannerURL);
    }
    return false;
}
export async function WalletSetColors(colors: Record<string, string>): Promise<boolean> {
    if (!colors || Object.keys(colors).length === 0) {
        return false;
    }
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetColors(colors);
        case "localwalletethereum":
            return !!await localWalletEthereumSetColors(colors);
        case "metamaskethereum":
            return !!await ethereumSetColors(colors);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataColors(colors));
        case "pera":
            return await algoSetColors(colors);
    }
    return false;
}
export async function WalletSetDescription(description: string): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetDescription(description);
        case "localwalletethereum":
            return !!await localWalletEthereumSetDescription(description);
        case "metamaskethereum":
            return !!await ethereumSetDescription(description);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataDescription(description));
        case "pera":
            return await algoSetDescription(description);
    }
    return false;
}
export async function WalletSetLocation(location: string): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetLocation(location);
        case "localwalletethereum":
            return !!await localWalletEthereumSetLocation(location);
        case "metamaskethereum":
            return !!await ethereumSetLocation(location);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataLocation(location));
        case "pera":
            return await algoSetLocation(location);
    }
    return false;
}
export async function WalletSetBot(bot: boolean): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetBot(bot);
        case "localwalletethereum":
            return !!await localWalletEthereumSetBot(bot);
        case "metamaskethereum":
            return !!await ethereumSetBot(bot);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataBot(bot));
        case "pera":
            return await algoSetBot(bot);
    }
    return false;
}
export async function WalletSetNsfw(nsfw: boolean): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetNsfw(nsfw);
        case "localwalletethereum":
            return !!await localWalletEthereumSetNsfw(nsfw);
        case "metamaskethereum":
            return !!await ethereumSetNsfw(nsfw);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataNsfw(nsfw));
        case "pera":
            return await algoSetNsfw(nsfw);
    }
    return false;
}
export async function WalletSetVertical(vertical: string): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetVertical(vertical);
        case "localwalletethereum":
            return !!await localWalletEthereumSetVertical(vertical);
        case "metamaskethereum":
            return !!await ethereumSetVertical(vertical);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataVertical(vertical));
        case "pera":
            return await algoSetVertical(vertical);
    }
    return false;
}
export async function WalletSetMusicEmbed(music: string): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetMusicEmbed(music);
        case "localwalletethereum":
            return !!await localWalletEthereumSetMusicEmbed(music);
        case "metamaskethereum":
            return !!await ethereumSetMusicEmbed(music);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataMusic(music));
        case "pera":
            return await algoSetMusicEmbed(music);
    }
    return false;
}
export async function WalletSetWebsite(website: string): Promise<boolean> {
    let walletSelection = GetWallet()!;
    switch (walletSelection) {
        case "cbwalletbase":
            return !!await baseSetWebsite(website);
        case "localwalletethereum":
            return !!await localWalletEthereumSetWebsite(website);
        case "metamaskethereum":
            return !!await ethereumSetWebsite(website);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataWebsite(website));
        case "pera":
            return await algoSetWebsite(website);
    }
    return false;
}
export async function WalletSetName(name: string): Promise<boolean> {
    let wallet = GetWallet()!;
    switch (wallet) {
        case "cbwalletbase":
            return !!await baseSetName(name);
        case "localwalletethereum":
            return !!await localWalletEthereumSetName(name);
        case "metamaskethereum":
            return !!await ethereumSetName(name);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.metadataName(name));
        case "pera":
            return await algoSetName(name);
        default:
            return false;
    }
}
export async function WalletSubmitPost(payload: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit post");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            return !!await baseSubmitPost(payload);
        case "localwalletethereum":
            return !!await localWalletEthereumSubmitPost(payload);
        case "metamaskethereum":
            return !!await ethereumSubmitPost(payload);
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.post(payload));
        case "pera":
            return !!await algoSubmitPost(payload);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitPostAttach(payload: string, attach: string[][]): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit post with attachments");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitPostAttach(payload, attach);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitPostAttach(payload, attach);
            return true;
        case "metamaskethereum":
            await ethereumSubmitPostAttach(payload, attach);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.postAttach(payload, attach));
        case "pera":
            return await setAlgoPostAttach(payload, attach);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitPostAttachTx(payload: string, attach: string[][]): Promise<string | null> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit post with attachments");
        return null;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            return await baseSubmitPostAttach(payload, attach) || null;
        case "localwalletethereum":
            return await localWalletEthereumSubmitPostAttach(payload, attach) || null;
        case "metamaskethereum":
            return await ethereumSubmitPostAttach(payload, attach) || null;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.postAttach(payload, attach)) || null;
        case "pera": {
            const txHash = await algoSubmitPostAttachTx(payload, attach);
            return txHash || null;
        }
        default:
            LogError("Invalid wallet selection: " + wallet);
            return null;
    }
}
export async function WalletSubmitComment(parentTxHash: string, payload: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit comment");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitComment(parentTxHash, payload);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitComment(parentTxHash, payload);
            return true;
        case "metamaskethereum":
            await ethereumSubmitComment(parentTxHash, payload);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.comment(parentTxHash, payload));
        case "pera":
            return await algoSubmitComment(parentTxHash, payload);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitCommentAttach(parentTxHash: string, payload: string, attach: string[][]): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit comment with attachments");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitCommentAttach(parentTxHash, payload, attach);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitCommentAttach(parentTxHash, payload, attach);
            return true;
        case "metamaskethereum":
            await ethereumSubmitCommentAttach(parentTxHash, payload, attach);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.commentAttach(parentTxHash, payload, attach));
        case "pera":
            return await algoSubmitCommentAttach(parentTxHash, payload, attach);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitCommentAttachTx(parentTxHash: string, payload: string, attach: string[][]): Promise<string | null> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit comment with attachments");
        return null;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            return await baseSubmitCommentAttach(parentTxHash, payload, attach) || null;
        case "localwalletethereum":
            return await localWalletEthereumSubmitCommentAttach(parentTxHash, payload, attach) || null;
        case "metamaskethereum":
            return await ethereumSubmitCommentAttach(parentTxHash, payload, attach) || null;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.commentAttach(parentTxHash, payload, attach)) || null;
        case "pera": {
            const txHash = await algoSubmitCommentAttachTx(parentTxHash, payload, attach);
            return txHash || null;
        }
        default:
            LogError("Invalid wallet selection: " + wallet);
            return null;
    }
}
export async function WalletPublishFiles(attach: string[][]): Promise<string | null> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot publish files");
        return null;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            return await basePublishFiles(attach) || null;
        case "localwalletethereum":
            return await localWalletEthereumPublishFiles(attach) || null;
        case "metamaskethereum":
            return await ethereumPublishFiles(attach) || null;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.filePublish(attach)) || null;
        case "pera": {
            const txHash = await algoPublishFiles(attach);
            return txHash || null;
        }
        default:
            LogError("Invalid wallet selection: " + wallet);
            return null;
    }
}
export async function WalletDeleteFiles(cids: string[]): Promise<string | null> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot delete files");
        return null;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            return await baseDeleteFiles(cids) || null;
        case "localwalletethereum":
            return await localWalletEthereumDeleteFiles(cids) || null;
        case "metamaskethereum":
            return await ethereumDeleteFiles(cids) || null;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.fileDelete(cids)) || null;
        case "pera": {
            const txHash = await algoDeleteFiles(cids);
            return txHash || null;
        }
        default:
            LogError("Invalid wallet selection: " + wallet);
            return null;
    }
}
export async function WalletSubmitLike(targetTxHash: string, targetType: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit like");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitLike(targetTxHash, targetType);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitLike(targetTxHash, targetType);
            return true;
        case "metamaskethereum":
            await ethereumSubmitLike(targetTxHash, targetType);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.like(targetTxHash, targetType));
        case "pera":
            return await algoSubmitLike(targetTxHash, targetType);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitDislike(targetTxHash: string, targetType: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit dislike");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitDislike(targetTxHash, targetType);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitDislike(targetTxHash, targetType);
            return true;
        case "metamaskethereum":
            await ethereumSubmitDislike(targetTxHash, targetType);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.dislike(targetTxHash, targetType));
        case "pera":
            return await algoSubmitDislike(targetTxHash, targetType);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSubmitEmojiReaction(targetTxHash: string, targetType: string, emoji: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) {
        LogError("No wallet connected - cannot submit emoji reaction");
        return false;
    }
    const isConnected = await WalletIsConnected();
    if (!isConnected) {
        LogInfo("Wallet session expired - attempting to reconnect");
        await ReconnectWallet();
    }
    switch (wallet) {
        case "cbwalletbase":
            await baseSubmitEmojiReaction(targetTxHash, targetType, emoji);
            return true;
        case "localwalletethereum":
            await localWalletEthereumSubmitEmojiReaction(targetTxHash, targetType, emoji);
            return true;
        case "metamaskethereum":
            await ethereumSubmitEmojiReaction(targetTxHash, targetType, emoji);
            return true;
        case "phantomsolana":
            return !!await solana.phantomSolanaTxn(YP.emojiReact(targetTxHash, targetType, emoji));
        case "pera":
            return await algoSubmitEmojiReaction(targetTxHash, targetType, emoji);
        default:
            LogError("Invalid wallet selection: " + wallet);
            return false;
    }
}
export async function WalletSendPostNudge(address: string) {
    let wallet = GetWallet()!;
    let nudge = "👋 Your friends sent you this invitation to join https://yourplace.network - Your profile is awaiting!";
    switch (wallet) {
        case "cbwalletbase":
            const txnIdBase = await baseTxn(address, nudge);
            if (!txnIdBase) {
                ShowDialogModal("Failed to send nudge - try again later");
                break;
            }
            ShowDialogModalHTML("We'll send them a note! Thanks<br><br><a href=\"" + WalletGetExplorerTxLink(txnIdBase) + "\" rel=\"noopener noreferrer\" target=\"_blank\">View Transaction</a>");
            break;
        case "localwalletethereum":
            const txnIdLocal = await localWalletEthereumTxn(address, nudge);
            if (!txnIdLocal) {
                ShowDialogModal("Failed to send nudge - try again later");
                break;
            }
            ShowDialogModalHTML("We'll send them a note! Thanks<br><br><a href=\"" + WalletGetExplorerTxLink(txnIdLocal) + "\" rel=\"noopener noreferrer\" target=\"_blank\">View Transaction</a>");
            break;
        case "metamaskethereum":
            const txnIdEth = await ethereumTxn(address, nudge);
            if (!txnIdEth) {
                ShowDialogModal("Failed to send nudge - try again later");
                break;
            }
            ShowDialogModalHTML("We'll send them a note! Thanks<br><br><a href=\"" + WalletGetExplorerTxLink(txnIdEth) + "\" rel=\"noopener noreferrer\" target=\"_blank\">View Transaction</a>");
            break;
        case "phantomsolana":
            if (!await solana.phantomSolanaTxn(nudge, address)) ShowDialogModal("Could not send the invitation.");
            break;
        case "pera":
            break;
        default:
            LogError("Invalid wallet selection");
            break;
    }
}
export async function WalletFollowUser(toAddress: string, toBlockchain: string): Promise<string> {
    let wallet = GetWallet()!;
    let loggedInAddress = GetAddress()!;
    if (toAddress === loggedInAddress) {
        ShowDialogModal("You can't follow yourself, silly :D How did you even do that??");
        return "";
    }
    switch (wallet) {
        case "cbwalletbase":
            let txIDBase = await baseFollowUser(toAddress, toBlockchain);
            if (txIDBase) {
                return txIDBase.toString();
            }
            break;
        case "localwalletethereum":
            let txIDLocal = await localWalletEthereumFollowUser(toAddress, toBlockchain);
            if (txIDLocal) {
                return txIDLocal.toString();
            }
            break;
        case "metamaskethereum":
            let txIDEth = await ethereumFollowUser(toAddress, toBlockchain);
            if (txIDEth) {
                return txIDEth.toString();
            }
            break;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.follow(toAddress, toBlockchain));
        case "pera":
            return await algoFollowUser(toAddress, toBlockchain);
    }
    return "";
}
export async function WalletUnfollowUser(toAddress: string, toBlockchain: string): Promise<string> {
    let wallet = GetWallet()!;
    let loggedInAddress = GetAddress()!;
    if (toAddress === loggedInAddress) {
        ShowDialogModal("You can't unfollow yourself, silly :D How did you even do that??");
        return "";
    }
    switch (wallet) {
        case "cbwalletbase":
            let txIDBase = await baseUnfollowUser(toAddress, toBlockchain);
            if (txIDBase) {
                return txIDBase.toString();
            }
            break;
        case "localwalletethereum":
            let txIDLocal = await localWalletEthereumUnfollowUser(toAddress, toBlockchain);
            if (txIDLocal) {
                return txIDLocal.toString();
            }
            break;
        case "metamaskethereum":
            let txIDEth = await ethereumUnfollowUser(toAddress, toBlockchain);
            if (txIDEth) {
                return txIDEth.toString();
            }
            break;
        case "phantomsolana":
            return await solana.phantomSolanaTxn(YP.unfollow(toAddress, toBlockchain));
        case "pera":
            return await algoUnfollowUser(toAddress, toBlockchain);
    }
    return "";
}

// ---------- Collectible Functions ---------- //
export async function WalletBurnCollectible(tokenId: string, blockchain: string, contractAddress?: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet || GetChain() !== blockchain) return false;
    switch (wallet) {
        case "cbwalletbase":
            return await baseBurnCollectible(BigInt(tokenId), contractAddress);
        case "localwalletethereum":
            return await localWalletEthereumBurnCollectible(BigInt(tokenId), contractAddress);
        case "metamaskethereum":
            return await ethereumBurnCollectible(BigInt(tokenId), contractAddress);
        case "phantomsolana":
            return await solana.solanaBurnCollectible(tokenId);
        case "pera":
            return await algoBurnCollectible(Number(tokenId));
    }
    return false;
}
export async function WalletGetCollectibles(address: string, blockchain: string): Promise<CollectibleData[]> {
    const results: CollectibleData[] = [];
    const [status, response] = await HttpGetJson("/profile/nft/collections");
    const collections: string[] = status === 200 ? (response?.collections || []).filter((item: any) => item.network === blockchain).map((item: any) => item.contract) : [];
    switch (blockchain) {
        case "base":
            let wallet = GetWallet();
            if (wallet === "localwalletethereum") {
                results.push(...await localWalletEthereumGetCollectibles(address));
                for (const contract of collections) results.push(...await localWalletEthereumGetCollectibles(address, contract));
            } else {
                results.push(...await baseGetCollectibles(address));
                for (const contract of collections) results.push(...await baseGetCollectibles(address, contract));
            }
            break;
        case "solana":
            return await solana.solanaGetCollectibles(address);
        case "algorand":
            return await algoGetCollectibles(address);
        case "ethereum":
            for (const contract of collections) results.push(...await ethereumGetCollectibles(address, contract));
            break;
    }
    return [...new Map(results.map(item => [item.contractAddress.toLowerCase() + ":" + item.tokenId, item])).values()];
}
export async function WalletGetTransferFeeEstimate(toAddress: string, tokenId: string, blockchain: string, contractAddress?: string): Promise<string> {
    switch (blockchain) {
        case "base":
            return await baseGetTransferFeeEstimate(toAddress, BigInt(tokenId), contractAddress);
        case "solana":
            return await solana.solanaGetTransferFeeEstimate(tokenId, toAddress);
        case "algorand":
            return await algoGetTransferFeeEstimate();
        case "ethereum":
            return await ethereumGetTransferFeeEstimate(toAddress, BigInt(tokenId), contractAddress);
    }
    return "--";
}
export async function WalletMintCollectible(metadataUri: string, name?: string, unitName?: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet) return false;
    switch (wallet) {
        case "cbwalletbase":
            return !!await baseMintCollectible(metadataUri);
        case "localwalletethereum":
            return !!await localWalletEthereumMintCollectible(metadataUri);
        case "metamaskethereum":
            return !!await ethereumMintCollectible(metadataUri);
        case "phantomsolana":
            return await solana.solanaMintCollectible(metadataUri, name || "", unitName || "");
        case "pera":
            return await algoMintCollectible(name || "", unitName || "", metadataUri.replace("ipfs://", ""));
    }
    return false;
}
export async function WalletTransferCollectible(tokenId: string, toAddress: string, blockchain: string, contractAddress?: string): Promise<boolean> {
    let wallet = GetWallet();
    if (!wallet || GetChain() !== blockchain) return false;
    switch (wallet) {
        case "cbwalletbase":
            return await baseTransferCollectible(BigInt(tokenId), toAddress, contractAddress);
        case "localwalletethereum":
            return await localWalletEthereumTransferCollectible(BigInt(tokenId), toAddress, contractAddress);
        case "metamaskethereum":
            return await ethereumTransferCollectible(BigInt(tokenId), toAddress, contractAddress);
        case "phantomsolana":
            return await solana.solanaTransferCollectible(tokenId, toAddress);
        case "pera":
            return await algoTransferCollectible(Number(tokenId), toAddress);
    }
    return false;
}
export async function WalletAcceptWelcomeNFT(csrfToken: string): Promise<boolean> {
    if (GetWallet() !== "pera") return false;
    return algoAcceptWelcomeNFT(csrfToken);
}

// ---------- On-Ramp ---------- //
export function IsInsufficientFundsError(error: any): boolean {
    if (error?.code === "INSUFFICIENT_FUNDS") return true;
    const msg = String(error).toLowerCase();
    return msg.includes("insufficient funds") || msg.includes("overspend");
}
const coinbaseOnrampChains: Record<string, {network: string; asset: string}> = {
    "base": {network: "base", asset: "ETH"},
    "ethereum": {network: "ethereum", asset: "ETH"},
    "solana": {network: "solana", asset: "SOL"},
};
export function OnRampFiat(address: string, blockchain: string) {
    document.querySelectorAll(".modal.show").forEach(el => {
        const instance = window.bootstrap.Modal.getInstance(el);
        if (instance) instance.hide();
    });
    document.querySelectorAll(".modal-backdrop").forEach(el => el.remove());
    const chainConfig = coinbaseOnrampChains[blockchain];
    if (!chainConfig) {
        showOnRampFallback(address);
        return;
    }
    ShowDialogModalHTML(
        "<div>" +
            "<p>Your wallet has insufficient funds to complete this transaction</p>" +
            "<div class='onramp-buy-btn-wrap'>" +
                "<div class='onramp-arrow onramp-arrow-right'></div>" +
                "<button class='onramp-buy-btn' id='onRampBuyBtn'>Buy Crypto</button>" +
                "<div class='onramp-arrow onramp-arrow-left'></div>" +
            "</div>" +
            "<div>Address:</div>" +
            "<div class='onRampAddressRow'><span id='onRampAddress' class='onRampAddress'>" + address + "</span><i class='bi bi-copy clickable onRampAddressCopy' id='onRampAddressCopy'></i></div>" +
        "</div>"
    );
    bindOnRampAddressCopy(address);
    const buyBtn = document.getElementById("onRampBuyBtn");
    if (buyBtn) {
        buyBtn.addEventListener("click", async () => {
            buyBtn.textContent = "Loading...";
            (buyBtn as HTMLButtonElement).disabled = true;
            const csrfEl = document.getElementById("csrfToken") as HTMLInputElement | null;
            const csrfToken = csrfEl?.value || "";
            const [status, data] = await HttpPostJson("/services/coinbase/onramp/token", {blockchain}, csrfToken);
            if (status === 200 && data?.token) {
                const url = "https://pay.coinbase.com/buy/select-asset?sessionToken=" + encodeURIComponent(data.token) +
                    "&defaultNetwork=" + encodeURIComponent(chainConfig.network) +
                    "&defaultAsset=" + encodeURIComponent(chainConfig.asset);
                window.open(url, "_blank", "noopener,noreferrer");
                buyBtn.textContent = "Buy Crypto";
                (buyBtn as HTMLButtonElement).disabled = false;
            } else if (status === 401) {
                window.location.href = "/login";
            } else {
                showOnRampFallback(address);
            }
        });
    }
}
function bindOnRampAddressCopy(address: string) {
    const addrEl = document.getElementById("onRampAddress");
    if (addrEl) {
        addrEl.addEventListener("click", () => {
            navigator.clipboard.writeText(address);
            addrEl.textContent = "Copied!";
            setTimeout(() => { addrEl.textContent = address; }, 1500);
        });
    }
    const copyEl = document.getElementById("onRampAddressCopy");
    if (copyEl) {
        const copyTooltip = new window.bootstrap.Tooltip(copyEl, {title: "Copy", trigger: "hover", placement: "right"});
        copyEl.addEventListener("click", () => {
            navigator.clipboard.writeText(address).then();
            copyTooltip.setContent({".tooltip-inner": "Copied"});
            copyTooltip.show();
            setTimeout(() => {
                copyTooltip.hide();
                copyTooltip.setContent({".tooltip-inner": "Copy"});
            }, 1500);
        });
    }
}
function showOnRampFallback(address: string) {
    ShowDialogModalHTML(
        "<div>" +
            "<p>Your wallet has insufficient funds to complete this transaction.</p>" +
            "<p>Please visit <a href='https://coinbase.com' target='_blank' rel='noopener noreferrer'>Coinbase.com</a> and fund your wallet address:</p>" +
            "<div class='onRampAddressRow'><span id='onRampAddress' class='onRampAddress'>" + address + "</span><i class='bi bi-copy clickable onRampAddressCopy' id='onRampAddressCopy'></i></div>" +
        "</div>"
    );
    bindOnRampAddressCopy(address);
}

// ---------- Utility ---------- //
export async function WalletGetConnectionStatuses(): Promise<WalletConnectionStatus[]> {
    const [baseStatus, algoStatus, ethereumStatus] = await Promise.all([
        baseGetWalletConnectionStatus(),
        algoGetWalletConnectionStatus(),
        ethereumGetWalletConnectionStatus(),
    ]);
    const solanaAddress = solana.solanaConnectedAddress();
    return [
        {
            address: baseStatus.address,
            blockchain: "base",
            connected: baseStatus.connected,
            name: WalletGetName("cbwalletbase"),
            wallet: "cbwalletbase",
        },
        {
            address: algoStatus.address,
            blockchain: "algorand",
            connected: algoStatus.connected,
            name: WalletGetName("pera"),
            wallet: "pera",
        },
        {
            address: ethereumStatus.address,
            blockchain: "ethereum",
            connected: ethereumStatus.connected,
            name: WalletGetName("metamaskethereum"),
            wallet: "metamaskethereum",
        },
        {
            address: solanaAddress,
            blockchain: "solana",
            connected: !!solanaAddress,
            name: WalletGetName("phantomsolana"),
            wallet: "phantomsolana",
        },
    ];
}
export async function WalletIsConnected(): Promise<boolean> {
    let wallet = GetWallet();
    switch (wallet) {
        case "cbwalletbase":
            return await baseIsWalletConnected();
        case "localwalletethereum":
            return hasLocalWalletEthereum();
        case "metamaskethereum":
            return await ethereumIsWalletConnected();
        case "phantomsolana":
            return !!GetAddress() && solana.solanaConnectedAddress() === GetAddress();
        case "pera":
            return await algoIsWalletConnected();
    }
    return false;
}
export function IsValidAddress(address: string, chain?: string): boolean {
    let wallet: string | null = null;
    if (chain) {
        switch (chain) {
            case "algorand":
                wallet = "pera";
                break;
            case "base":
                wallet = "cbwalletbase";
                break;
            case "ethereum":
                wallet = "metamaskethereum";
                break;
            case "solana":
                wallet = "phantomsolana";
                break;
        }
    } else {
        wallet = GetWallet();
        if (wallet === null) {
            console.log("Wallet not selected - IsValidAddress()");
            return false;
        }
    }
    switch (wallet) {
        case "cbwalletbase":
        case "localwalletethereum":
        case "metamaskethereum":
            return IsValidBaseAddress(address);
        case "pera":
            return IsValidAlgoAddress(address);
        case "phantomsolana":
            return IsValidSolanaAddress(address);
    }
    return false;
}
export function TruncateAddress(address: string) {
    let wallet = GetWallet()!;
    if (wallet === "phantomsolana") return address.slice(0, 6) + "..." + address.slice(-6);
    if (wallet == "pera") {
        let first = address.slice(0, 6);
        let middle = "...";
        let end = address.slice(52, 58);
        return first + middle + end;
    } else if (wallet == "cbwalletbase" || wallet == "localwalletethereum" || wallet == "metamaskethereum") {
        let first = address.slice(0, 6);
        let middle = "...";
        let end = address.slice(35, 41);
        return first + middle + end;
    }
}
