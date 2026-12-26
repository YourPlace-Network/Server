window.bootstrap = require("bootstrap/dist/js/bootstrap.bundle");
import "../../scss/components/modalLogin.scss";
import {ShowDialogModal, ShowDialogModalWithCallback} from "./modalDialog";
import {ConnectWallet, ReconnectWallet, SetAddress, SetChain, SetWallet, WalletLogin} from "../util/blockchain/wallet";
import {basePrefetchLoginNonce} from "../util/blockchain/base";
import {localWalletEthereumCreate, localWalletEthereumImport} from "../util/blockchain/localWallet";

let modal: bootstrap.Modal;
let DOM: {
    coinbaseWalletBtn: HTMLButtonElement;
    csrfToken: string;
    localWalletBtn: HTMLButtonElement;
    localWalletDiv: HTMLDivElement;
    metaMaskWalletBtn: HTMLButtonElement;
    noWalletBtn: HTMLButtonElement;
    peraWalletBtn: HTMLButtonElement;
    phantomWalletBtn: HTMLButtonElement;
};

export function ShowModalLogin() {
    modal.show();
}
export function HideModalLogin() {
    modal.hide();
}
export function ConfigureModalLoginForLocalWallet(hasLocalWallet: boolean) {
    DOM.localWalletDiv.style.display = "flex";
    DOM.noWalletBtn.style.display = "none";
}

(function initialize() {
    if (document.readyState === "loading") {document.addEventListener("DOMContentLoaded", main);} else {main();}

    function main() {
        ReconnectWallet().then();
        basePrefetchLoginNonce().then();
        const loginModalEl = document.getElementById("loginModal");
        if (!loginModalEl) return;
        modal = new window.bootstrap.Modal(loginModalEl, window.location.pathname === "/login"
            ? {backdrop: "static", keyboard: false} : {});
        DOM = {
            coinbaseWalletBtn: document.getElementById("coinbaseWalletBtn")! as HTMLButtonElement,
            csrfToken: (document.getElementById("csrfToken")! as HTMLInputElement).value,
            localWalletBtn: document.getElementById("localWalletBtn")! as HTMLButtonElement,
            localWalletDiv: document.getElementById("localWalletDiv")! as HTMLDivElement,
            metaMaskWalletBtn: document.getElementById("metaMaskWalletBtn")! as HTMLButtonElement,
            noWalletBtn: document.getElementById("noWalletBtn")! as HTMLButtonElement,
            peraWalletBtn: document.getElementById("peraWalletBtn")! as HTMLButtonElement,
            phantomWalletBtn: document.getElementById("phantomWalletBtn")! as HTMLButtonElement,
        }

        async function completeLocalWalletLogin() {
            if (window.location.pathname !== "/setup") {
                let loginResult = await WalletLogin();
                if (loginResult !== "success") {
                    ShowModalLogin();
                    ShowDialogModal("Login failed. " + loginResult);
                    return;
                }
            }
            if (typeof window.LoginCallback === "function") {
                window.LoginCallback("success");
            }
        }
        function handleImportWallet() {
            const fileInput = document.createElement("input");
            fileInput.type = "file";
            fileInput.accept = ".json";
            fileInput.addEventListener("change", async () => {
                const file = fileInput.files?.[0];
                if (!file) return;
                try {
                    const walletJson = await file.text();
                    const address = localWalletEthereumImport(walletJson);
                    if (!address) {
                        ShowDialogModal("Invalid wallet backup file");
                        return;
                    }
                    SetWallet("localwalletethereum");
                    SetChain("base");
                    SetAddress(address);
                    HideModalLogin();
                    await completeLocalWalletLogin();
                } catch (e) {
                    ShowDialogModal("Failed to read wallet file");
                }
            });
            fileInput.click();
        }
        async function handleNewWallet() {
            const address = await localWalletEthereumCreate();
            if (!address || address === "") {
                ShowDialogModal("Failed to create wallet");
                return;
            }
            SetWallet("localwalletethereum");
            SetChain("base");
            SetAddress(address);
            HideModalLogin();
            ShowDialogModalWithCallback(
                "Keep the downloaded wallet backup safe. You need it to recover your account if you clear your browser data.",
                window.location.pathname === "/setup" ? "Continue setup" : "Log in",
                async () => { await completeLocalWalletLogin(); }
            );
        }
        function showWalletActions(show: boolean) {
            document.getElementById("walletProviders")!.hidden = show;
            document.getElementById("walletActions")!.hidden = !show;
            document.getElementById("modalLoginTitle")!.textContent = show ? "YourPlace wallet" : "Choose your wallet";
            (show ? document.getElementById("newWalletBtn")! : DOM.localWalletBtn).focus();
        }
        document.getElementById("walletBackBtn")!.addEventListener("click", () => showWalletActions(false));
        document.getElementById("newWalletBtn")!.addEventListener("click", handleNewWallet);
        document.getElementById("importWalletBtn")!.addEventListener("click", handleImportWallet);
        function connectWalletDispatcher(wallet: string) {
            if (wallet === "local") {
                return async function(e: Event) {
                    e.stopImmediatePropagation();
                    e.preventDefault();
                    showWalletActions(true);
                };
            }
            return async function(e: Event) {
                e.stopImmediatePropagation();
                e.preventDefault();
                HideModalLogin();
                let status = await ConnectWallet(wallet);
                if (status !== "success") {
                    if (status.includes("Empty address")) {
                        ShowModalLogin();
                    } else {
                        ShowModalLogin();
                        ShowDialogModal(status);
                    }
                    return;
                }
                if (window.location.pathname !== "/setup") {
                    let loginResult = await WalletLogin();
                    if (loginResult === "wallet_not_deployed" || loginResult === "popup_blocked") {
                        return;
                    }
                    if (loginResult !== "success") {
                        window.location.href = "/login";
                        return;
                    }
                }
                if (typeof window.LoginCallback === "function") {
                    window.LoginCallback(status);
                }
            }
        }

        DOM.coinbaseWalletBtn.addEventListener("click", connectWalletDispatcher("cbwalletbase"));
        DOM.localWalletBtn.addEventListener("click", connectWalletDispatcher("local"));
        DOM.metaMaskWalletBtn.addEventListener("click", connectWalletDispatcher("metamaskethereum"));
        DOM.noWalletBtn.addEventListener("click", connectWalletDispatcher("local"));
        DOM.peraWalletBtn.addEventListener("click", connectWalletDispatcher("pera"));
        DOM.phantomWalletBtn.addEventListener("click", connectWalletDispatcher("phantomsolana"));
    }
})();
