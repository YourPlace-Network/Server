window.bootstrap = require("bootstrap/dist/js/bootstrap.bundle");
import "../../scss/global.scss";
import "../../scss/pages/settings.scss";
import "../components/menu";
import DOMPurify from "dompurify";
import {HttpGetJson, HttpPostJson} from "../util/network";
import {LogError, LogInfo} from "../util/log";
import {createPopper, type Instance} from "@popperjs/core";
import {DisableDialogModalOkBtn, EnableDialogModalOkBtn, ShowDialogModal, ShowDialogModalHTML} from "../components/modalDialog";
import {ShowModalYesNoHTML} from "../components/modalYesNo";
import {AIIsEnabled, AIIsModelEnabled} from "../services/ai";
import {GetSpotifyRedirectUri} from "../services/spotify";
import {ShowSavedToast, ShowToast} from "../components/toast";
import {ExpandAccordionByHash, InitTooltips} from "../util/bootstrap";
import {GetBootstrappedIpfsGateway, GetConfiguredIpfsGateway} from "../util/ipfs";
import {IsGatewayMode} from "../util/miscellaneous";
import {ShowNotifications} from "../util/notifications";
import {Sleep} from "../util/time";
import {XSSSanitizeValue} from "../util/security";
import {ConnectWallet, WalletGetConnectionStatuses, type WalletConnectionStatus} from "../util/blockchain/wallet";
import {InitNFTSettings} from "../components/nftSettings";

(function initialize() {
    if (document.readyState === "loading") {document.addEventListener("DOMContentLoaded", main);} else {main();}

    function main() {
        let DOM = {
            baseDataDirectory: document.getElementById("baseDataDirectory")! as HTMLInputElement,
            baseDefaultDataDirectoryBtn: document.getElementById("baseDefaultDataDirectoryBtn")! as HTMLButtonElement,
            baseFullNodeDataDirectoryDiv: document.getElementById("baseFullNodeDataDirectoryDiv")! as HTMLDivElement,
            baseFullNodeCheckbox: document.getElementById("baseFullNodeCheckbox")! as HTMLInputElement,
            baseSaveDataDirectoryBtn: document.getElementById("baseSaveDataDirectoryBtn")! as HTMLButtonElement,
            baseIndexerBlocksIndexed: document.getElementById("baseIndexerBlocksIndexed")! as HTMLSpanElement,
            baseIndexerBlocksTotal: document.getElementById("baseIndexerBlocksTotal")! as HTMLSpanElement,
            baseIndexerCachedPercent: document.getElementById("baseIndexerCachedPercent")! as HTMLSpanElement,
            baseIndexerProgressCached: document.getElementById("baseIndexerProgressCached")! as HTMLDivElement,
            baseIndexerProgressUncachedHead: document.getElementById("baseIndexerProgressUncachedHead")! as HTMLDivElement,
            baseIndexerProgressUncachedTail: document.getElementById("baseIndexerProgressUncachedTail")! as HTMLDivElement,
            baseThrottle: document.getElementById("baseThrottle")! as HTMLInputElement,
            baseThrottleTooltip: document.getElementById("baseThrottleTooltip")! as HTMLElement,
            baseThrottleNumber: document.getElementById("baseThrottleNumber")! as HTMLDivElement,
            baseURL: document.getElementById("baseURL")! as HTMLInputElement,
            baseIndexerResetBtn: document.getElementById("baseIndexerResetBtn")! as HTMLButtonElement,
            baseIndexerCatchUpBtn: document.getElementById("baseIndexerCatchUpBtn")! as HTMLButtonElement,
            baseCatchUpFullBtn: document.getElementById("baseCatchUpFullBtn")! as HTMLButtonElement,
            baseCatchUpHelpBtn: document.getElementById("baseCatchUpHelpBtn")! as HTMLButtonElement,
            csrfToken: document.getElementById("csrfToken")! as HTMLInputElement,
            defaultBaseURLBtn: document.getElementById("defaultBaseURLBtn")! as HTMLButtonElement,
            defaultUploadDirectoryBtn: document.getElementById("defaultUploadDirectoryBtn")! as HTMLButtonElement,
            helperVersionText: document.getElementById("helperVersionText")! as HTMLSpanElement,
            indexerOnBatteryCheckbox: document.getElementById("indexerOnBatteryCheckbox")! as HTMLInputElement,
            indexerRunCheckbox: document.getElementById("indexerRunCheckbox")! as HTMLInputElement,
            indexerStatusText: document.getElementById("indexerStatusText")! as HTMLSpanElement,
            ollamaTrafficLight: document.getElementById("ollamaTrafficLight")! as HTMLDivElement,
            ollamaModelTrafficLight: document.getElementById("ollamaModelTrafficLight")! as HTMLDivElement,
            saveBaseURLBtn: document.getElementById("saveBaseURLBtn")! as HTMLButtonElement,
            saveUploadDirectoryBtn: document.getElementById("saveUploadDirectoryBtn")! as HTMLButtonElement,
            spiceometerCheck: document.getElementById("spiceometerCheck")! as HTMLInputElement,
            uploadDirectory: document.getElementById("uploadDirectory")! as HTMLInputElement,
            yourplaceTrafficLight: document.getElementById("yourplaceTrafficLight")! as HTMLDivElement,
            ipfsTrafficLight: document.getElementById("ipfsTrafficLight")! as HTMLDivElement,
            retestPortsBtn: document.getElementById("retestPortsBtn")! as HTMLButtonElement,
            ipfsPinningURL: document.getElementById("ipfsPinningURL")! as HTMLInputElement,
            ipfsPinningKey: document.getElementById("ipfsPinningKey")! as HTMLInputElement,
            saveIpfsPinningBtn: document.getElementById("saveIpfsPinningBtn")! as HTMLButtonElement,
            removeIpfsPinningBtn: document.getElementById("removeIpfsPinningBtn")! as HTMLButtonElement,
            ipfsGatewayURL: document.getElementById("ipfsGatewayURL")! as HTMLInputElement,
            defaultIpfsGatewayBtn: document.getElementById("defaultIpfsGatewayBtn")! as HTMLButtonElement,
            saveIpfsGatewayBtn: document.getElementById("saveIpfsGatewayBtn")! as HTMLButtonElement,
            contentAccordion: document.getElementById("contentAccordion")! as HTMLDivElement,
            privacyAccordion: document.getElementById("privacyAccordion")! as HTMLDivElement,
            networkingAccordion: document.getElementById("networkingAccordion")! as HTMLDivElement,
            blockchainAccordion: document.getElementById("blockchainAccordion")! as HTMLDivElement,
            serverDebugModeCheckbox: document.getElementById("serverDebugModeCheckbox")! as HTMLInputElement,
            serverUpdateBtn: document.getElementById("serverUpdateBtn")! as HTMLButtonElement,
            serverUninstallBtn: document.getElementById("serverUninstallBtn")! as HTMLButtonElement,
            serverVersionText: document.getElementById("serverVersionText")! as HTMLSpanElement,
            settingsAccordion: document.getElementById("settingsAccordion")! as HTMLDivElement,
            serverLogsViewBtn: document.getElementById("serverLogsViewBtn")! as HTMLButtonElement,
            helperLogsViewBtn: document.getElementById("helperLogsViewBtn")! as HTMLButtonElement,
            logsView: document.getElementById("logsView")! as HTMLDivElement,
            runtimeEnvVarsText: document.getElementById("runtimeEnvVarsText")! as HTMLDivElement,
            runtimeFlagsText: document.getElementById("runtimeFlagsText")! as HTMLSpanElement,
            torHiddenServiceCheck: document.getElementById("torHiddenServiceCheck")! as HTMLInputElement,
            collapseWallet: document.getElementById("collapseWallet")! as HTMLDivElement,
            collapseContent: document.getElementById("collapseContent")! as HTMLDivElement,
            collapseBlockchain: document.getElementById("collapseBlockchain")! as HTMLDivElement,
            collapseBase: document.getElementById("collapseBase")! as HTMLDivElement,
            collapseServerInfo: document.getElementById("collapseServerInfo")! as HTMLDivElement,
            collapseNetworking: document.getElementById("collapseNetworking")! as HTMLDivElement,
            walletAddressText: document.getElementById("walletAddressText")! as HTMLSpanElement,
            walletAuthLevelText: document.getElementById("walletAuthLevelText")! as HTMLSpanElement,
            walletBlockchainText: document.getElementById("walletBlockchainText")! as HTMLSpanElement,
            walletConnectionsList: document.getElementById("walletConnectionsList")! as HTMLDivElement,
            walletEnsNameText: document.getElementById("walletEnsNameText")! as HTMLSpanElement,
            walletNameText: document.getElementById("walletNameText")! as HTMLSpanElement,
            walletProfileLink: document.getElementById("walletProfileLink")! as HTMLAnchorElement,
            walletSessionExpirationText: document.getElementById("walletSessionExpirationText")! as HTMLSpanElement,
            walletSessionLastSeenText: document.getElementById("walletSessionLastSeenText")! as HTMLSpanElement,
            walletStatusText: document.getElementById("walletStatusText")! as HTMLSpanElement,
            // Algorand DOM elements
            algoURL: document.getElementById("algoURL")! as HTMLInputElement,
            algoThrottle: document.getElementById("algoThrottle")! as HTMLInputElement,
            algoThrottleTooltip: document.getElementById("algoThrottleTooltip")! as HTMLElement,
            algoThrottleNumber: document.getElementById("algoThrottleNumber")! as HTMLDivElement,
            algoIndexerBlocksIndexed: document.getElementById("algoIndexerBlocksIndexed")! as HTMLSpanElement,
            algoIndexerBlocksTotal: document.getElementById("algoIndexerBlocksTotal")! as HTMLSpanElement,
            algoIndexerCachedPercent: document.getElementById("algoIndexerCachedPercent")! as HTMLSpanElement,
            algoIndexerProgressCached: document.getElementById("algoIndexerProgressCached")! as HTMLDivElement,
            algoIndexerProgressUncachedHead: document.getElementById("algoIndexerProgressUncachedHead")! as HTMLDivElement,
            algoIndexerProgressUncachedTail: document.getElementById("algoIndexerProgressUncachedTail")! as HTMLDivElement,
            algoIndexerResetBtn: document.getElementById("algoIndexerResetBtn")! as HTMLButtonElement,
            algoIndexerCatchUpBtn: document.getElementById("algoIndexerCatchUpBtn")! as HTMLButtonElement,
            algoCatchUpFullBtn: document.getElementById("algoCatchUpFullBtn")! as HTMLButtonElement,
            algoCatchUpHelpBtn: document.getElementById("algoCatchUpHelpBtn")! as HTMLButtonElement,
            defaultAlgoURLBtn: document.getElementById("defaultAlgoURLBtn")! as HTMLButtonElement,
            saveAlgoURLBtn: document.getElementById("saveAlgoURLBtn")! as HTMLButtonElement,
            collapseAlgo: document.getElementById("collapseAlgo")! as HTMLDivElement,
            baseIndexerRunCheckbox: document.getElementById("baseIndexerRunCheckbox")! as HTMLInputElement,
            algoIndexerRunCheckbox: document.getElementById("algoIndexerRunCheckbox")! as HTMLInputElement,
            baseIndexerStatusLight: document.getElementById("baseIndexerStatusLight")! as HTMLDivElement,
            algoIndexerStatusLight: document.getElementById("algoIndexerStatusLight")! as HTMLDivElement,
            // Ethereum DOM elements
            collapseEthereum: document.getElementById("collapseEthereum")! as HTMLDivElement,
            defaultEthereumURLBtn: document.getElementById("defaultEthereumURLBtn")! as HTMLButtonElement,
            ethereumCatchUpFullBtn: document.getElementById("ethereumCatchUpFullBtn")! as HTMLButtonElement,
            ethereumCatchUpHelpBtn: document.getElementById("ethereumCatchUpHelpBtn")! as HTMLButtonElement,
            ethereumIndexerBlocksIndexed: document.getElementById("ethereumIndexerBlocksIndexed")! as HTMLSpanElement,
            ethereumIndexerBlocksTotal: document.getElementById("ethereumIndexerBlocksTotal")! as HTMLSpanElement,
            ethereumIndexerCachedPercent: document.getElementById("ethereumIndexerCachedPercent")! as HTMLSpanElement,
            ethereumIndexerCatchUpBtn: document.getElementById("ethereumIndexerCatchUpBtn")! as HTMLButtonElement,
            ethereumIndexerProgressCached: document.getElementById("ethereumIndexerProgressCached")! as HTMLDivElement,
            ethereumIndexerProgressUncachedHead: document.getElementById("ethereumIndexerProgressUncachedHead")! as HTMLDivElement,
            ethereumIndexerProgressUncachedTail: document.getElementById("ethereumIndexerProgressUncachedTail")! as HTMLDivElement,
            ethereumIndexerResetBtn: document.getElementById("ethereumIndexerResetBtn")! as HTMLButtonElement,
            ethereumIndexerRunCheckbox: document.getElementById("ethereumIndexerRunCheckbox")! as HTMLInputElement,
            ethereumIndexerStatusLight: document.getElementById("ethereumIndexerStatusLight")! as HTMLDivElement,
            ethereumThrottle: document.getElementById("ethereumThrottle")! as HTMLInputElement,
            ethereumThrottleNumber: document.getElementById("ethereumThrottleNumber")! as HTMLSpanElement,
            ethereumThrottleTooltip: document.getElementById("ethereumThrottleTooltip")! as HTMLElement,
            ethereumURL: document.getElementById("ethereumURL")! as HTMLInputElement,
            saveEthereumURLBtn: document.getElementById("saveEthereumURLBtn")! as HTMLButtonElement,
            collapseSolana: document.getElementById("collapseSolana")! as HTMLDivElement,
            defaultSolanaURLBtn: document.getElementById("defaultSolanaURLBtn")! as HTMLButtonElement,
            saveSolanaThrottleBtn: document.getElementById("saveSolanaThrottleBtn")! as HTMLButtonElement,
            saveSolanaURLBtn: document.getElementById("saveSolanaURLBtn")! as HTMLButtonElement,
            solanaIndexerCatchUpBtn: document.getElementById("solanaIndexerCatchUpBtn")! as HTMLButtonElement,
            solanaIndexerResetBtn: document.getElementById("solanaIndexerResetBtn")! as HTMLButtonElement,
            solanaIndexerRunCheckbox: document.getElementById("solanaIndexerRunCheckbox")! as HTMLInputElement,
            solanaIndexerStats: document.getElementById("solanaIndexerStats")! as HTMLDivElement,
            solanaThrottle: document.getElementById("solanaThrottle")! as HTMLInputElement,
            solanaURL: document.getElementById("solanaURL")! as HTMLInputElement,
            collapseServices: document.getElementById("collapseServices")! as HTMLDivElement,
            collapseSpotify: document.getElementById("collapseSpotify")! as HTMLDivElement,
            collapseXcom: document.getElementById("collapseXcom")! as HTMLDivElement,
            helpSpotifyClientIdBtn: document.getElementById("helpSpotifyClientIdBtn")! as HTMLElement,
            removeSpotifyClientIdBtn: document.getElementById("removeSpotifyClientIdBtn")! as HTMLButtonElement,
            saveSpotifyClientIdBtn: document.getElementById("saveSpotifyClientIdBtn")! as HTMLButtonElement,
            spotifyClientId: document.getElementById("spotifyClientId")! as HTMLInputElement,
            spotifyRedirectUri: document.getElementById("spotifyRedirectUri")! as HTMLInputElement,
            spotifyStatusLight: document.getElementById("spotifyStatusLight")! as HTMLDivElement,
            removeXcomCredentialsBtn: document.getElementById("removeXcomCredentialsBtn")! as HTMLButtonElement,
            saveXcomCredentialsBtn: document.getElementById("saveXcomCredentialsBtn")! as HTMLButtonElement,
            testXcomCredentialsBtn: document.getElementById("testXcomCredentialsBtn")! as HTMLButtonElement,
            xcomAccessToken: document.getElementById("xcomAccessToken")! as HTMLInputElement,
            xcomAccessTokenSecret: document.getElementById("xcomAccessTokenSecret")! as HTMLInputElement,
            xcomApiKey: document.getElementById("xcomApiKey")! as HTMLInputElement,
            xcomApiSecret: document.getElementById("xcomApiSecret")! as HTMLInputElement,
            xcomCrossPostCheckbox: document.getElementById("xcomCrossPostCheckbox")! as HTMLInputElement,
            xcomFeedAggregationCheckbox: document.getElementById("xcomFeedAggregationCheckbox")! as HTMLInputElement,
            xcomStatusLight: document.getElementById("xcomStatusLight")! as HTMLDivElement,
            xcomScrapeCredentialsDiv: document.getElementById("xcomScrapeCredentialsDiv")! as HTMLDivElement,
            xcomScrapeEmail: document.getElementById("xcomScrapeEmail")! as HTMLInputElement,
            xcomScrapeUsername: document.getElementById("xcomScrapeUsername")! as HTMLInputElement,
            xcomScrapePassword: document.getElementById("xcomScrapePassword")! as HTMLInputElement,
            saveXcomScrapeCredentialsBtn: document.getElementById("saveXcomScrapeCredentialsBtn")! as HTMLButtonElement,
            removeXcomScrapeCredentialsBtn: document.getElementById("removeXcomScrapeCredentialsBtn")! as HTMLButtonElement,
            testXcomScrapeCredentialsBtn: document.getElementById("testXcomScrapeCredentialsBtn")! as HTMLButtonElement,
            xcomScrapeStatusLight: document.getElementById("xcomScrapeStatusLight")! as HTMLDivElement,
        }
        const DEFAULT_ALGO_THROTTLE = "60";
        const DEFAULT_BASE_THROTTLE = "5";
        const DEFAULT_ETHEREUM_THROTTLE = "5";
        let algoPopperInstance: Instance | null = null;
        let ethereumPopperInstance: Instance | null = null;
        let popperInstance: Instance | null = null;
        const gatewayMode = IsGatewayMode();

        async function init() {
            if (gatewayMode) {
                disableSettingsControls();
            }
            InitNFTSettings();
            InitTooltips();
            ExpandAccordionByHash();
            ShowNotifications().then();

            setInterval(getAlgoIndexerProgress, 300000);
            setInterval(getBaseIndexerProgress, 300000);
            setInterval(getEthereumIndexerProgress, 300000);
            setInterval(getAlgoIndexerStatus, 6000);
            setInterval(getBaseIndexerStatus, 6000);
            setInterval(getEthereumIndexerStatus, 6000);
            setInterval(getSolanaIndexerStatus, 15000);
            setInterval(getIndexerRunning, 6000);
            setInterval(getIndexerStatus, 6000);
        }

        function disableSettingsControls() {
            DOM.settingsAccordion.querySelectorAll<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement | HTMLButtonElement>("input, textarea, select, button").forEach((element) => {
                if (element instanceof HTMLButtonElement && element.dataset.bsToggle === "collapse") {
                    return;
                }
                element.disabled = true;
            });
            DOM.settingsAccordion.querySelectorAll<HTMLAnchorElement>(".dropdown-item").forEach((element) => {
                element.classList.add("disabled");
                element.setAttribute("aria-disabled", "true");
                element.tabIndex = -1;
            });
        }

        /* Getting Current Settings Values */
        async function getWalletInfo() {
            let response = await HttpGetJson("/settings/wallet");
            if (response[0] !== 200 || response[1] == null) {
                DOM.walletStatusText.textContent = "Unavailable";
                DOM.walletAuthLevelText.textContent = "Unknown";
                DOM.walletNameText.textContent = "Unknown";
                DOM.walletEnsNameText.textContent = "Unknown";
                DOM.walletBlockchainText.textContent = "Unknown";
                DOM.walletAddressText.textContent = "Unknown";
                DOM.walletSessionExpirationText.textContent = "Unknown";
                DOM.walletSessionLastSeenText.textContent = "Unknown";
                DOM.walletProfileLink.classList.add("hidden");
                return;
            }
            if (!response[1].authenticated) {
                DOM.walletStatusText.textContent = "Not connected";
                DOM.walletAuthLevelText.textContent = DOMPurify.sanitize(response[1].authLevel || "none");
                DOM.walletNameText.textContent = "None";
                DOM.walletEnsNameText.textContent = "None";
                DOM.walletBlockchainText.textContent = "None";
                DOM.walletAddressText.textContent = "None";
                DOM.walletSessionExpirationText.textContent = "None";
                DOM.walletSessionLastSeenText.textContent = "None";
                DOM.walletProfileLink.classList.add("hidden");
                return;
            }
            DOM.walletStatusText.textContent = "Connected";
            DOM.walletAuthLevelText.textContent = formatAuthLevel(response[1].authLevel);
            DOM.walletNameText.textContent = DOMPurify.sanitize(response[1].displayName || response[1].name || "Unnamed");
            DOM.walletEnsNameText.textContent = DOMPurify.sanitize(response[1].ensName || "None");
            DOM.walletBlockchainText.textContent = DOMPurify.sanitize(response[1].blockchain || "Unknown");
            DOM.walletAddressText.textContent = DOMPurify.sanitize(response[1].address || "Unknown");
            DOM.walletSessionExpirationText.textContent = formatUnixTimestamp(response[1].sessionExpiration);
            DOM.walletSessionLastSeenText.textContent = formatUnixTimestamp(response[1].sessionLastSeen);
            if (response[1].profilePath) {
                DOM.walletProfileLink.href = DOMPurify.sanitize(response[1].profilePath);
                DOM.walletProfileLink.classList.remove("hidden");
            } else {
                DOM.walletProfileLink.classList.add("hidden");
            }
        }
        async function getWalletConnectionStatuses() {
            DOM.walletConnectionsList.textContent = "Loading...";
            try {
                renderWalletConnectionStatuses(await WalletGetConnectionStatuses());
            } catch (error) {
                DOM.walletConnectionsList.textContent = "Unavailable";
                LogError("Failed to get wallet connection statuses: " + error);
            }
        }
        function renderWalletConnectionStatuses(statuses: WalletConnectionStatus[]) {
            DOM.walletConnectionsList.replaceChildren();
            for (const status of statuses) {
                const row = document.createElement("div");
                row.className = "walletConnectionRow";
                const name = document.createElement("span");
                name.className = "walletConnectionName";
                name.textContent = status.name;
                let state: HTMLElement;
                if (status.connected) {
                    state = document.createElement("span");
                    state.className = "walletConnectionStatus connected";
                    state.textContent = "Connected";
                } else {
                    const stateBtn = document.createElement("button");
                    stateBtn.className = "walletConnectionStatus walletConnectionStatusBtn disconnected";
                    stateBtn.textContent = "Not Connected";
                    stateBtn.type = "button";
                    stateBtn.addEventListener("click", () => {
                        connectWalletFromSettings(status.wallet, stateBtn).then();
                    });
                    state = stateBtn;
                }
                const address = document.createElement("span");
                address.className = "walletConnectionAddress";
                address.textContent = status.connected && status.address !== "" ? status.address : "";
                row.append(name, state, address);
                DOM.walletConnectionsList.appendChild(row);
            }
        }
        async function connectWalletFromSettings(wallet: string, button: HTMLButtonElement) {
            button.disabled = true;
            const previousText = button.textContent || "Not Connected";
            button.textContent = "Connecting...";
            const result = await ConnectWallet(wallet);
            if (result === "success") {
                window.location.assign("/settings#wallet");
                return;
            }
            button.disabled = false;
            button.textContent = previousText;
            ShowDialogModal(result || "Failed to connect wallet");
        }
        function formatAuthLevel(authLevel: string): string {
            if (authLevel === "wallet_cookie") {
                return "Wallet Cookie";
            }
            return DOMPurify.sanitize(authLevel || "none");
        }
        function formatUnixTimestamp(timestamp: number): string {
            if (!timestamp) {
                return "Unknown";
            }
            return new Date(timestamp * 1000).toLocaleString();
        }
        async function getBaseDataDirectory() {
            let response = await HttpGetJson("/settings/base/dataDirectory");
            if (response[0] === 200) {
                DOM.baseDataDirectory.value = DOMPurify.sanitize(response[1].dataDirectory);
            }
        }
        async function getBaseFullNode() {
            let response = await HttpGetJson("/settings/base/fullNode");
            if (response[0] === 200) {
                DOM.baseFullNodeCheckbox.checked = response[1].baseFullNode;
                DOM.baseFullNodeDataDirectoryDiv.style.display = response[1].baseFullNode ? "block" : "none";
            }
        }
        async function getBaseURL() {
            let response = await HttpGetJson("/settings/base/url");
            if (response[0] === 200) {
                DOM.baseURL.value = DOMPurify.sanitize(response[1].baseURL);
            }
        }
        async function getBaseIndexerProgress() {
            let response = await HttpGetJson("/settings/base/indexerProgress");
            if (response[0] === 200) {
                let earliestBlock = response[1].earliestBlock;
                let tailBlock = response[1].tailBlock;
                let headBlock = response[1].headBlock;
                let latestBlock = response[1].latestBlock;
                LogInfo("Base Indexer Progress: " + earliestBlock + " " + tailBlock + " " + headBlock + " " + latestBlock);
                // Handle invalid data
                if (isNaN(earliestBlock) || isNaN(tailBlock) || isNaN(headBlock) || isNaN(latestBlock)) {
                    console.error("Invalid Base indexer data received from server");
                    return;
                }
                // Calculate the ranges
                const totalRange = latestBlock - earliestBlock;
                // Prevent division by zero
                if (totalRange <= 0) {
                    console.error("Invalid Base indexer block range: ", {earliestBlock, latestBlock});
                    return;
                }
                const earliestToTailRange = tailBlock - earliestBlock;
                const tailToHeadRange = headBlock - tailBlock;
                const headToLatestRange = latestBlock - headBlock;
                // Calculate percentages and round to nearest integer
                const tailPercentage = Math.max(0, Math.min(100, Math.round((earliestToTailRange / totalRange) * 100)));
                const latestPercentage = Math.max(0, Math.min(100, Math.round((headToLatestRange / totalRange) * 100)));
                const cachedPercentage = Math.max(0, Math.min(100, 100 - (tailPercentage + latestPercentage)));
                // Update DOM elements with the calculated values
                DOM.baseIndexerProgressUncachedTail.style.width = tailPercentage + "%";
                DOM.baseIndexerProgressUncachedTail.setAttribute("aria-valuenow", tailPercentage.toString());
                DOM.baseIndexerProgressCached.style.width = cachedPercentage + "%";
                DOM.baseIndexerProgressCached.setAttribute("aria-valuenow", cachedPercentage.toString());
                DOM.baseIndexerProgressUncachedHead.style.width = latestPercentage + "%";
                DOM.baseIndexerProgressUncachedHead.setAttribute("aria-valuenow", latestPercentage.toString());
                DOM.baseIndexerCachedPercent.textContent = cachedPercentage.toString() + "%";
                DOM.baseIndexerBlocksIndexed.textContent = tailToHeadRange.toLocaleString();
                DOM.baseIndexerBlocksTotal.textContent = totalRange.toLocaleString();
                if (cachedPercentage === 100) {
                    DOM.baseIndexerProgressCached.classList.remove("progress-bar-striped", "progress-bar-animated");
                    DOM.baseIndexerProgressCached.classList.add("bg-success");
                    DOM.baseIndexerCachedPercent.classList.add("indexerComplete");
                } else {
                    DOM.baseIndexerProgressCached.classList.add("progress-bar-striped", "progress-bar-animated");
                    DOM.baseIndexerProgressCached.classList.remove("bg-success");
                    DOM.baseIndexerCachedPercent.classList.remove("indexerComplete");
                }
            } else {
                console.error("Failed to get Base indexer progress");
            }
        }
        async function getBaseThrottle() {
            let response = await HttpGetJson("/settings/base/throttle");
            if (response[0] === 200) {
                const cleanThrottle = DOMPurify.sanitize(response[1].throttle);
                DOM.baseThrottle.value = cleanThrottle;
                DOM.baseThrottleNumber.textContent = cleanThrottle;
                DOM.baseThrottle.disabled = response[1].isDefault;
            } else {
                DOM.baseThrottle.value = DEFAULT_BASE_THROTTLE;
                DOM.baseThrottleNumber.textContent = DEFAULT_BASE_THROTTLE;
                DOM.baseThrottle.disabled = true;
            }
        }
        // Algorand Getters
        async function getAlgoURL() {
            let response = await HttpGetJson("/settings/algorand/url");
            if (response[0] === 200) {
                DOM.algoURL.value = DOMPurify.sanitize(response[1].algoURL);
            }
        }
        async function getAlgoThrottle() {
            let response = await HttpGetJson("/settings/algorand/throttle");
            if (response[0] === 200) {
                const cleanThrottle = DOMPurify.sanitize(response[1].throttle);
                DOM.algoThrottle.value = cleanThrottle;
                DOM.algoThrottleNumber.textContent = cleanThrottle;
                DOM.algoThrottle.disabled = response[1].isDefault;
            } else {
                DOM.algoThrottle.value = DEFAULT_ALGO_THROTTLE;
                DOM.algoThrottleNumber.textContent = DEFAULT_ALGO_THROTTLE;
                DOM.algoThrottle.disabled = true;
            }
        }
        async function getAlgoIndexerProgress() {
            let response = await HttpGetJson("/settings/algorand/indexerProgress");
            if (response[0] === 200) {
                let earliestBlock = response[1].earliestBlock;
                let tailBlock = response[1].tailBlock;
                let headBlock = response[1].headBlock;
                let latestBlock = response[1].latestBlock;
                LogInfo("Algorand Indexer Progress: " + earliestBlock + " " + tailBlock + " " + headBlock + " " + latestBlock);
                if (isNaN(earliestBlock) || isNaN(tailBlock) || isNaN(headBlock) || isNaN(latestBlock)) {
                    console.error("Invalid Algorand indexer data received from server");
                    return;
                }
                const totalRange = latestBlock - earliestBlock;
                if (totalRange <= 0) {
                    console.error("Invalid Algorand indexer block range: ", {earliestBlock, latestBlock});
                    return;
                }
                const earliestToTailRange = tailBlock - earliestBlock;
                const tailToHeadRange = headBlock - tailBlock;
                const headToLatestRange = latestBlock - headBlock;
                const tailPercentage = Math.max(0, Math.min(100, Math.round((earliestToTailRange / totalRange) * 100)));
                const latestPercentage = Math.max(0, Math.min(100, Math.round((headToLatestRange / totalRange) * 100)));
                const cachedPercentage = Math.max(0, Math.min(100, 100 - (tailPercentage + latestPercentage)));
                DOM.algoIndexerProgressUncachedTail.style.width = tailPercentage + "%";
                DOM.algoIndexerProgressUncachedTail.setAttribute("aria-valuenow", tailPercentage.toString());
                DOM.algoIndexerProgressCached.style.width = cachedPercentage + "%";
                DOM.algoIndexerProgressCached.setAttribute("aria-valuenow", cachedPercentage.toString());
                DOM.algoIndexerProgressUncachedHead.style.width = latestPercentage + "%";
                DOM.algoIndexerProgressUncachedHead.setAttribute("aria-valuenow", latestPercentage.toString());
                DOM.algoIndexerCachedPercent.textContent = cachedPercentage.toString() + "%";
                DOM.algoIndexerBlocksIndexed.textContent = tailToHeadRange.toLocaleString();
                DOM.algoIndexerBlocksTotal.textContent = totalRange.toLocaleString();
                if (cachedPercentage === 100) {
                    DOM.algoIndexerProgressCached.classList.remove("progress-bar-striped", "progress-bar-animated");
                    DOM.algoIndexerProgressCached.classList.add("bg-success");
                    DOM.algoIndexerCachedPercent.classList.add("indexerComplete");
                } else {
                    DOM.algoIndexerProgressCached.classList.add("progress-bar-striped", "progress-bar-animated");
                    DOM.algoIndexerProgressCached.classList.remove("bg-success");
                    DOM.algoIndexerCachedPercent.classList.remove("indexerComplete");
                }
            } else {
                console.error("Failed to get Algorand indexer progress");
            }
        }
        // Ethereum Getters
        async function getEthereumURL() {
            let response = await HttpGetJson("/settings/ethereum/url");
            if (response[0] === 200) {
                DOM.ethereumURL.value = DOMPurify.sanitize(response[1].ethereumURL);
            }
        }
        async function getEthereumThrottle() {
            let response = await HttpGetJson("/settings/ethereum/throttle");
            if (response[0] === 200) {
                const cleanThrottle = DOMPurify.sanitize(response[1].throttle);
                DOM.ethereumThrottle.value = cleanThrottle;
                DOM.ethereumThrottleNumber.textContent = cleanThrottle;
                DOM.ethereumThrottle.disabled = response[1].isDefault;
            } else {
                DOM.ethereumThrottle.value = DEFAULT_ETHEREUM_THROTTLE;
                DOM.ethereumThrottleNumber.textContent = DEFAULT_ETHEREUM_THROTTLE;
                DOM.ethereumThrottle.disabled = true;
            }
        }
        async function getEthereumIndexerProgress() {
            let response = await HttpGetJson("/settings/ethereum/indexerProgress");
            if (response[0] === 200) {
                let earliestBlock = response[1].earliestBlock;
                let tailBlock = response[1].tailBlock;
                let headBlock = response[1].headBlock;
                let latestBlock = response[1].latestBlock;
                LogInfo("Ethereum Indexer Progress: " + earliestBlock + " " + tailBlock + " " + headBlock + " " + latestBlock);
                if (isNaN(earliestBlock) || isNaN(tailBlock) || isNaN(headBlock) || isNaN(latestBlock)) {
                    console.error("Invalid Ethereum indexer data received from server");
                    return;
                }
                const totalRange = latestBlock - earliestBlock;
                if (totalRange <= 0) {
                    console.error("Invalid Ethereum indexer block range: ", {earliestBlock, latestBlock});
                    return;
                }
                const earliestToTailRange = tailBlock - earliestBlock;
                const tailToHeadRange = headBlock - tailBlock;
                const headToLatestRange = latestBlock - headBlock;
                const tailPercentage = Math.max(0, Math.min(100, Math.round((earliestToTailRange / totalRange) * 100)));
                const latestPercentage = Math.max(0, Math.min(100, Math.round((headToLatestRange / totalRange) * 100)));
                const cachedPercentage = Math.max(0, Math.min(100, 100 - (tailPercentage + latestPercentage)));
                DOM.ethereumIndexerProgressUncachedTail.style.width = tailPercentage + "%";
                DOM.ethereumIndexerProgressUncachedTail.setAttribute("aria-valuenow", tailPercentage.toString());
                DOM.ethereumIndexerProgressCached.style.width = cachedPercentage + "%";
                DOM.ethereumIndexerProgressCached.setAttribute("aria-valuenow", cachedPercentage.toString());
                DOM.ethereumIndexerProgressUncachedHead.style.width = latestPercentage + "%";
                DOM.ethereumIndexerProgressUncachedHead.setAttribute("aria-valuenow", latestPercentage.toString());
                DOM.ethereumIndexerCachedPercent.textContent = cachedPercentage.toString() + "%";
                DOM.ethereumIndexerBlocksIndexed.textContent = tailToHeadRange.toLocaleString();
                DOM.ethereumIndexerBlocksTotal.textContent = totalRange.toLocaleString();
                if (cachedPercentage === 100) {
                    DOM.ethereumIndexerProgressCached.classList.remove("progress-bar-striped", "progress-bar-animated");
                    DOM.ethereumIndexerProgressCached.classList.add("bg-success");
                    DOM.ethereumIndexerCachedPercent.classList.add("indexerComplete");
                } else {
                    DOM.ethereumIndexerProgressCached.classList.add("progress-bar-striped", "progress-bar-animated");
                    DOM.ethereumIndexerProgressCached.classList.remove("bg-success");
                    DOM.ethereumIndexerCachedPercent.classList.remove("indexerComplete");
                }
            } else {
                console.error("Failed to get Ethereum indexer progress");
            }
        }
        async function getEthereumIndexerRunning() {
            let response = await HttpGetJson("/settings/ethereum/indexer/running");
            if (response[0] === 200) {
                DOM.ethereumIndexerRunCheckbox.checked = response[1].indexerRunning;
            }
        }
        async function getEthereumIndexerStatus() {
            let response = await HttpGetJson("/settings/ethereum/indexer/status");
            if (response[0] === 200) {
                let status = DOMPurify.sanitize(response[1].status);
                updateIndexerStatusLight(DOM.ethereumIndexerStatusLight, status, "Ethereum");
            }
        }
        async function getUploadDirectory() {
            let response = await HttpGetJson("/settings/uploadDirectory");
            if (response[0] === 200) {
                DOM.uploadDirectory.value = DOMPurify.sanitize(response[1].uploadDirectory);
            }
        }
        async function getSpiceometer() {
            let ollamaEnabled = await AIIsEnabled();
            DOM.spiceometerCheck.checked = ollamaEnabled;
        }
        async function getOllamaEnabled() {
            let ollamaEnabled = await AIIsEnabled();
            if (ollamaEnabled) {
                DOM.ollamaTrafficLight.classList.remove("redLight");
                DOM.ollamaTrafficLight.classList.add("greenLight");
            } else {
                DOM.ollamaTrafficLight.classList.remove("greenLight");
                DOM.ollamaTrafficLight.classList.add("redLight");
            }
        }
        async function getOllamaModelEnabled() {
            let ollamaModelEnabled = await AIIsModelEnabled();
            if (ollamaModelEnabled) {
                DOM.ollamaModelTrafficLight.classList.remove("redLight");
                DOM.ollamaModelTrafficLight.classList.add("greenLight");
            } else {
                DOM.ollamaModelTrafficLight.classList.remove("greenLight");
                DOM.ollamaModelTrafficLight.classList.add("redLight");
            }
        }
        async function getIndexerOnBattery() {
            let response = await HttpGetJson("/settings/indexer/onBattery");
            if (response[0] === 200) {
                DOM.indexerOnBatteryCheckbox.checked = response[1].indexerOnBattery;
            } else {
                DOM.indexerOnBatteryCheckbox.checked = false;
            }
        }
        async function getIndexerRunning() {
            let response = await HttpGetJson("/settings/indexer/running");
            if (response[0] === 200) {
                DOM.indexerRunCheckbox.checked = response[1].indexerRunning;
            }
        }
        async function getBaseIndexerRunning() {
            let response = await HttpGetJson("/settings/base/indexer/running");
            if (response[0] === 200) {
                DOM.baseIndexerRunCheckbox.checked = response[1].indexerRunning;
            }
        }
        async function getAlgoIndexerRunning() {
            let response = await HttpGetJson("/settings/algorand/indexer/running");
            if (response[0] === 200) {
                DOM.algoIndexerRunCheckbox.checked = response[1].indexerRunning;
            }
        }
        async function getIndexerStatus() {
            let response = await HttpGetJson("/settings/indexer/status");
            if (response[0] === 200) {
                let status = DOMPurify.sanitize(response[1].status);
                let newText = "";
                let newColor = "";
                if (status == "running") {
                    newText = "Running";
                    newColor = "green";
                } else if (status == "complete") {
                    newText = "Complete";
                    newColor = "green";
                } else if (status == "stopped") {
                    newText = "Stopped";
                    newColor = "#D3D3D3";
                } else if (status == "failed") {
                    newText = "Failed";
                    newColor = "red";
                } else {
                    newText = status;
                    newColor = "yellow";
                }
                if (DOM.indexerStatusText.textContent !== newText) {
                    DOM.indexerStatusText.textContent = newText;
                }
                if (DOM.indexerStatusText.style.color !== newColor) {
                    DOM.indexerStatusText.style.color = newColor;
                }
            } else {
                LogError("Indexer Status Error");
            }
        }
        async function getBaseIndexerStatus() {
            let response = await HttpGetJson("/settings/base/indexer/status");
            if (response[0] === 200) {
                let status = DOMPurify.sanitize(response[1].status);
                updateIndexerStatusLight(DOM.baseIndexerStatusLight, status, "Base");
            }
        }
        async function getAlgoIndexerStatus() {
            let response = await HttpGetJson("/settings/algorand/indexer/status");
            if (response[0] === 200) {
                let status = DOMPurify.sanitize(response[1].status);
                updateIndexerStatusLight(DOM.algoIndexerStatusLight, status, "Algorand");
            }
        }
        function updateIndexerStatusLight(element: HTMLDivElement, status: string, blockchain: string) {
            let isActive = (status === "running" || status === "complete" || status === "pending");
            let tooltip = element.getAttribute("data-bs-original-title") || element.getAttribute("data-bs-title");
            let newTooltip = blockchain + " indexer " + (isActive ? "running" : "stopped");
            if (isActive) {
                element.classList.remove("redLight");
                element.classList.add("greenLight");
            } else {
                element.classList.remove("greenLight");
                element.classList.add("redLight");
            }
            if (tooltip !== newTooltip) {
                let bsTooltip = window.bootstrap.Tooltip.getInstance(element);
                if (bsTooltip) {
                    bsTooltip.setContent({".tooltip-inner": newTooltip});
                }
                element.setAttribute("data-bs-title", newTooltip);
                element.setAttribute("data-bs-original-title", newTooltip);
            }
        }
        async function getNetworkPorts() {
            DOM.retestPortsBtn.textContent = "";
            DOM.retestPortsBtn.classList.add("spinner-border");
            DOM.ipfsTrafficLight.classList.remove("greenLight");
            DOM.ipfsTrafficLight.classList.remove("redLight");
            DOM.yourplaceTrafficLight.classList.remove("greenLight");
            DOM.yourplaceTrafficLight.classList.remove("redLight");
            let response = await HttpGetJson("https://yourplace.network/ports");
            if (response[0] === 200) {
                if (response[1].port_4001) {
                    DOM.ipfsTrafficLight.classList.remove("redLight");
                    DOM.ipfsTrafficLight.classList.add("greenLight");
                } else {
                    DOM.ipfsTrafficLight.classList.remove("greenLight");
                    DOM.ipfsTrafficLight.classList.add("redLight");
                }

                if (response[1].port_42424) {
                    DOM.yourplaceTrafficLight.classList.remove("redLight");
                    DOM.yourplaceTrafficLight.classList.add("greenLight");
                } else {
                    DOM.yourplaceTrafficLight.classList.remove("greenLight");
                    DOM.yourplaceTrafficLight.classList.add("redLight");
                }
            } else {
                DOM.yourplaceTrafficLight.classList.remove("greenLight");
                DOM.yourplaceTrafficLight.classList.add("redLight");
                DOM.ipfsTrafficLight.classList.remove("greenLight");
                DOM.ipfsTrafficLight.classList.add("redLight");
                LogError("Failed to check network ports");
            }
            DOM.retestPortsBtn.classList.remove("spinner-border");
            DOM.retestPortsBtn.textContent = "Retest Ports";
        }
        async function getIpfsPinning() {
            let response = await HttpGetJson("/settings/content/ipfsPinning");
            if (response[0] === 200) {
                DOM.ipfsPinningURL.value = response[1].pinningURL || "";
                if (response[1].pinningURL && response[1].pinningURL !== "" && response[1].pinningKey && response[1].pinningKey !== "") {
                    DOM.ipfsPinningKey.value = "**********";
                } else {
                    DOM.ipfsPinningKey.value = "";
                }
            } else {
                ShowDialogModal("Failed to get IPFS Pinning settings");
            }
        }
        async function getIpfsGateway() {
            const gateway = await GetConfiguredIpfsGateway();
            if (gateway !== "") {
                DOM.ipfsGatewayURL.value = gateway;
            }
        }
        async function getDebugMode() {
            let response = await HttpGetJson("/settings/server/debug");
            DOM.serverDebugModeCheckbox.checked = false;
            if (response[0] === 200) {
                if (response[1].debug) {
                    DOM.serverDebugModeCheckbox.checked = true;
                }
            } else {
                ShowDialogModal("Failed to get server debug mode");
            }
        }
        async function getServerUpdates() {
            let serverVersion = await getServerVersion();
            let response = await HttpGetJson("https://yourplace.network/version");
            if (response[0] === 200) {
                let latestVersion = response[1].version;
                LogInfo("Latest YourPlace version: " + latestVersion);
                LogInfo("Current YourPlace version: " + serverVersion);
                if (serverVersion !== latestVersion) {
                    DisableDialogModalOkBtn();
                    ShowDialogModalHTML("A newer YourPlace version is available. Click <a href='https://yourplace.network/download' target='_blank'>here to update</a>");
                    EnableDialogModalOkBtn();
                } else {
                    ShowDialogModal("Your server is up to date!");
                }
            } else {
                ShowDialogModal("Failed to get server version");
            }
        }
        async function getServerVersion(): Promise<string> {
            let response = await HttpGetJson("/settings/server/version");
            if (response[0] === 200) {
                DOM.serverVersionText.textContent = response[1].version;
                DOM.helperVersionText.textContent = response[1].helperVersion;
                return response[1].version;
            } else {
                ShowDialogModal("Failed to get server version");
                return "";
            }
        }
        async function getServerLogs() {
            DOM.logsView.textContent = "";
            let response = await HttpGetJson("/settings/server/logs/view");
            if (response[0] === 200) {
                //ShowDialogModalHTML(response[1].logs);
                DOM.logsView.textContent = response[1].logs;
                DOM.logsView.classList.remove("hidden");
            } else {
                ShowDialogModal("Failed to get server logs");
            }
        }
        async function getHelperLogs() {
            DOM.logsView.textContent = "";
            let response = await HttpGetJson("/settings/helper/logs/view");
            if (response[0] === 200) {
                //ShowDialogModalHTML(response[1].logs);
                DOM.logsView.textContent = response[1].logs;
                DOM.logsView.classList.remove("hidden");
            } else {
                ShowDialogModal("Failed to get server logs");
            }
        }
        async function getServerRuntime() {
            let response = await HttpGetJson("/settings/server/runtime");
            if (response[0] === 200) {
                let flags: string[] = [];
                if (response[1].flags) {
                    if (response[1].flags.debug) flags.push("-d (debug)");
                    if (response[1].flags.gateway) flags.push("-g (gateway)");
                }
                DOM.runtimeFlagsText.textContent = flags.length > 0 ? flags.join(", ") : "None";
                let envVarsHTML: string[] = [];
                if (response[1].envVars && Object.keys(response[1].envVars).length > 0) {
                    for (const [key, value] of Object.entries(response[1].envVars)) {
                        envVarsHTML.push(`<div><code>${DOMPurify.sanitize(key)}</code>: ${DOMPurify.sanitize(value as string)}</div>`);
                    }
                    DOM.runtimeEnvVarsText.innerHTML = envVarsHTML.join("");
                } else {
                    DOM.runtimeEnvVarsText.textContent = "None";
                }
            }
        }

        /* State Changing Settings Functions */
        async function setBaseDataDirectory() {
            const data = {
                dataDirectory: DOM.baseDataDirectory.value,
            }
            let response = await HttpPostJson("/settings/base/dataDirectory", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Base Data Directory Saved");
                ShowSavedToast();
            } else {
                DOM.baseDataDirectory.value = DOMPurify.sanitize(response[1].status);
            }
        }
        async function setBaseFullNode() {
            let baseFullNodeChecked = DOM.baseFullNodeCheckbox.checked;
            if (baseFullNodeChecked) {
                DOM.baseFullNodeDataDirectoryDiv.style.display = "block";
            } else {
                DOM.baseFullNodeDataDirectoryDiv.style.display = "none";
            }
            const data = {
                baseFullNode: baseFullNodeChecked
            }
            let response = await HttpPostJson("/settings/base/fullNode", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.baseFullNodeCheckbox.checked = response[1].baseFullNode;
                ShowSavedToast();
            }
        }
        async function setBaseURL() {
            const data = {
                baseURL: DOM.baseURL.value,
            }
            let response = await HttpPostJson("/settings/base/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Base URL Saved");
                ShowSavedToast();
                await getBaseThrottle();
            } else {
                DOM.baseURL.value = DOMPurify.sanitize(response[1].status);
            }
        }
        async function setBaseThrottle() {
            const data = {
                throttle: DOM.baseThrottle.valueAsNumber,
            }
            let response = await HttpPostJson("/settings/base/throttle", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Base Throttle Saved");
                DOM.baseThrottleNumber.textContent = DOM.baseThrottle.value;
                ShowSavedToast();
            }
        }
        async function setUploadDirectory() {
            const data = {
                uploadDirectory: DOM.uploadDirectory.value,
            }
            let response = await HttpPostJson("/settings/uploadDirectory", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Upload Directory Saved");
                ShowSavedToast();
            } else {
                DOM.uploadDirectory.value = response[1].status;
            }
        }
        async function setDefaultBaseURL() {
            const data = {
                baseURL: "default",
            }
            let response = await HttpPostJson("/settings/base/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.baseURL.value = response[1].defaultBaseURL;
                DOM.baseThrottle.value = response[1].defaultBaseThrottle;
                DOM.baseThrottleNumber.textContent = response[1].defaultBaseThrottle;
                DOM.baseThrottle.disabled = true;
                ShowSavedToast();
            }
        }
        async function setDefaultBaseDataDirectory() {
            const data = {
                dataDirectory: "default",
            }
            let response = await HttpPostJson("/settings/base/dataDirectory", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.baseDataDirectory.value = response[1].baseDataDirectory;
                ShowSavedToast();
            }
        }
        async function setDefaultUploadDirectory() {
            const data = {
                uploadDirectory: "default",
            }
            let response = await HttpPostJson("/settings/uploadDirectory", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.uploadDirectory.value = response[1].defaultUploadDirectory;
                ShowSavedToast();
            }
        }
        async function setBaseIndexerReset() {
            const confirmed = await ShowModalYesNoHTML("⚠️ Are you sure you want to reset the indexer? ⚠️<br><br>This will delete cached YourPlace data and re-index everything<br><br>It will take a long time and download a lot of data<br><br>Your personal data, posts, and profile <u>will not</u> be deleted");
            if (confirmed) {
                let response = await HttpPostJson("/settings/base/indexerReset",
                    {indexerReset: true}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    LogInfo("Base Indexer Reset");
                    ShowSavedToast();
                } else {
                    LogInfo("Base Indexer Reset Error");
                }
            }
        }
        async function setBaseIndexerCatchUp(variable: string) {
            switch (variable) {
                case "full":
                    let response = await HttpPostJson("/settings/base/indexerCatchUp",
                        {indexerCatchUp: "full"}, DOM.csrfToken.value);
                    if (response[0] === 200) {
                        LogInfo("Base Indexer Full Catch-Up Started");
                        ShowSavedToast();
                    } else {
                        ShowDialogModal(response[1].status);
                    }
                    break;
                case "h":
                    ShowDialogModalHTML("<div class='modalBodyLeft'>This Indexer Catch-Up feature will download a fully cached copy of YourPlace data that we've already downloaded from the blockchain. This prevents you from needing to traverse the whole chain, and allows Servers to quickly catch up to the latest data.<br><br>This will save you bandwidth and time, but can only be run once every 24 hours.<br><br>To stream YourPlace data in real-time, you will still need your own blockchain RPC server.</div>");
                    break;
            }
        }
        // Algorand Setters
        async function setAlgoURL() {
            const data = {
                algoURL: DOM.algoURL.value,
            }
            let response = await HttpPostJson("/settings/algorand/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Algorand URL Saved");
                ShowSavedToast();
                await getAlgoThrottle();
            } else {
                DOM.algoURL.value = DOMPurify.sanitize(response[1].status);
            }
        }
        async function setAlgoThrottle() {
            const data = {
                throttle: DOM.algoThrottle.valueAsNumber,
            }
            let response = await HttpPostJson("/settings/algorand/throttle", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Algorand Throttle Saved");
                DOM.algoThrottleNumber.textContent = DOM.algoThrottle.value;
                ShowSavedToast();
            }
        }
        async function setDefaultAlgoURL() {
            const data = {
                algoURL: "default",
            }
            let response = await HttpPostJson("/settings/algorand/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.algoURL.value = response[1].defaultAlgoURL;
                DOM.algoThrottle.value = response[1].defaultAlgoThrottle;
                DOM.algoThrottleNumber.textContent = response[1].defaultAlgoThrottle;
                DOM.algoThrottle.disabled = true;
                ShowSavedToast();
            }
        }
        async function setAlgoIndexerReset() {
            const confirmed = await ShowModalYesNoHTML("⚠️ Are you sure you want to reset the Algorand indexer? ⚠️<br><br>This will delete cached Algorand YourPlace data and re-index everything<br><br>It will take a long time and download a lot of data<br><br>Your personal data, posts, and profile <u>will not</u> be deleted");
            if (confirmed) {
                let response = await HttpPostJson("/settings/algorand/indexerReset",
                    {indexerReset: true}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    LogInfo("Algorand Indexer Reset");
                    ShowSavedToast();
                } else {
                    LogInfo("Algorand Indexer Reset Error");
                }
            }
        }
        async function setAlgoIndexerCatchUp(variable: string) {
            switch (variable) {
                case "full":
                    let response = await HttpPostJson("/settings/algorand/indexerCatchUp",
                        {indexerCatchUp: "full"}, DOM.csrfToken.value);
                    if (response[0] === 200) {
                        LogInfo("Algorand Indexer Full Catch-Up Started");
                        ShowSavedToast();
                    } else {
                        ShowDialogModal(response[1].status);
                    }
                    break;
                case "h":
                    ShowDialogModalHTML("<div class='modalBodyLeft'>This Indexer Catch-Up feature will download a fully cached copy of YourPlace data that we've already downloaded from the blockchain. This prevents you from needing to traverse the whole chain, and allows Servers to quickly catch up to the latest data.<br><br>This will save you bandwidth and time, but can only be run once every 24 hours.<br><br>To stream YourPlace data in real-time, you will still need your own blockchain RPC server.</div>");
                    break;
            }
        }
        // Ethereum Setters
        async function setEthereumURL() {
            const data = {
                ethereumURL: DOM.ethereumURL.value,
            }
            let response = await HttpPostJson("/settings/ethereum/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Ethereum URL Saved");
                ShowSavedToast();
                await getEthereumThrottle();
            } else {
                DOM.ethereumURL.value = DOMPurify.sanitize(response[1].status);
            }
        }
        async function setEthereumThrottle() {
            const data = {
                throttle: DOM.ethereumThrottle.valueAsNumber,
            }
            let response = await HttpPostJson("/settings/ethereum/throttle", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Ethereum Throttle Saved");
                DOM.ethereumThrottleNumber.textContent = DOM.ethereumThrottle.value;
                ShowSavedToast();
            }
        }
        async function setDefaultEthereumURL() {
            const data = {
                ethereumURL: "default",
            }
            let response = await HttpPostJson("/settings/ethereum/url", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.ethereumURL.value = response[1].defaultEthereumURL;
                DOM.ethereumThrottle.value = response[1].defaultEthereumThrottle;
                DOM.ethereumThrottleNumber.textContent = response[1].defaultEthereumThrottle;
                DOM.ethereumThrottle.disabled = true;
                ShowSavedToast();
            }
        }
        async function setEthereumIndexerReset() {
            const confirmed = await ShowModalYesNoHTML("⚠️ Are you sure you want to reset the Ethereum indexer? ⚠️<br><br>This will delete cached Ethereum YourPlace data and re-index everything<br><br>It will take a long time and download a lot of data<br><br>Your personal data, posts, and profile <u>will not</u> be deleted");
            if (confirmed) {
                let response = await HttpPostJson("/settings/ethereum/indexerReset",
                    {indexerReset: true}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    LogInfo("Ethereum Indexer Reset");
                    ShowSavedToast();
                } else {
                    LogInfo("Ethereum Indexer Reset Error");
                }
            }
        }
        async function setEthereumIndexerCatchUp(variable: string) {
            switch (variable) {
                case "full":
                    let response = await HttpPostJson("/settings/ethereum/indexerCatchUp",
                        {indexerCatchUp: "full"}, DOM.csrfToken.value);
                    if (response[0] === 200) {
                        LogInfo("Ethereum Indexer Full Catch-Up Started");
                        ShowSavedToast();
                    } else {
                        ShowDialogModal(response[1].status);
                    }
                    break;
                case "h":
                    ShowDialogModalHTML("<div class='modalBodyLeft'>This Indexer Catch-Up feature will download a fully cached copy of YourPlace data that we've already downloaded from the blockchain. This prevents you from needing to traverse the whole chain, and allows Servers to quickly catch up to the latest data.<br><br>This will save you bandwidth and time, but can only be run once every 24 hours.<br><br>To stream YourPlace data in real-time, you will still need your own blockchain RPC server.</div>");
                    break;
            }
        }
        async function setEthereumIndexerRunning() {
            let response = await HttpPostJson("/settings/ethereum/indexer/running",
                {indexerRunning: DOM.ethereumIndexerRunCheckbox.checked}, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Ethereum Indexer " + (DOM.ethereumIndexerRunCheckbox.checked ? "Started" : "Stopped"));
                ShowSavedToast();
                updateGlobalIndexerCheckbox();
            } else {
                LogError("Ethereum Indexer Toggle Error");
                DOM.ethereumIndexerRunCheckbox.checked = !DOM.ethereumIndexerRunCheckbox.checked;
            }
        }
        async function getSolanaIndexerStatus() {
            if (!DOM.collapseSolana.classList.contains("show")) return;
            const [code, result] = await HttpGetJson("/settings/solana/indexer/status");
            const label = DOM.solanaIndexerStats;
            if (code !== 200 || !result) {
                label.textContent = "Indexer status unavailable";
                return;
            }
            if (result.status === "unconfigured") {
                label.textContent = "No Solana RPC configured";
                return;
            }
            label.textContent = "Indexer " + (result.status || "pending");
            if (result.status === "stopped" || result.status === "failed") return;
            const [status, progress] = await HttpGetJson("/settings/solana/indexerProgress");
            if (status === 200 && progress?.headBlock && progress.latestBlock) {
                label.textContent += " · Slot " + progress.headBlock.toLocaleString() + " of " + progress.latestBlock.toLocaleString();
            }
        }
        async function getSolanaSettings() {
            const [running, throttle, url] = await Promise.all([
                HttpGetJson("/settings/solana/indexer/running"),
                HttpGetJson("/settings/solana/throttle"),
                gatewayMode ? null : HttpGetJson("/settings/solana/url"),
            ]);
            DOM.solanaIndexerRunCheckbox.checked = !!running[1]?.indexerRunning;
            DOM.solanaThrottle.value = throttle[1]?.throttle || "";
            DOM.solanaThrottle.disabled = DOM.saveSolanaThrottleBtn.disabled = gatewayMode || !!throttle[1]?.managed;
            const managed = gatewayMode || !!url?.[1]?.managed;
            DOM.solanaURL.disabled = DOM.defaultSolanaURLBtn.disabled = DOM.saveSolanaURLBtn.disabled = managed;
            DOM.solanaURL.placeholder = managed ? "Managed by server" : "Public HTTPS endpoint";
            DOM.solanaURL.value = url?.[1]?.solanaURL || "";
            await getSolanaIndexerStatus();
        }
        async function setSolanaSetting(path: string, data: object) {
            const [code] = await HttpPostJson("/settings/solana/" + path, data, DOM.csrfToken.value);
            if (code === 200) {
                if (path === "indexer/running") updateGlobalIndexerCheckbox();
                ShowSavedToast();
            } else {
                ShowToast("Could not apply the Solana setting. Check your RPC and indexer configuration.");
            }
            await getSolanaSettings();
        }
        async function setSpiceometer() {
            if (DOM.spiceometerCheck.checked) {
                let response = await HttpPostJson("/settings/ai/spiceometer", {enable: 1}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    DOM.spiceometerCheck.checked = true;
                    ShowSavedToast();
                } else {
                    DOM.spiceometerCheck.checked = false;
                    ShowDialogModal("Could not enable Spice-o-Meter");
                }
            } else {
                let response = await HttpPostJson("/settings/ai/spiceometer", {enable: 0}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    DOM.spiceometerCheck.checked = false;
                    ShowSavedToast();
                } else {
                    DOM.spiceometerCheck.checked = true;
                    ShowDialogModal("Could not disable Spice-o-Meter");
                }
            }
        }
        async function setIndexerRunning() {
            if (DOM.indexerRunCheckbox.checked) {
                let response = await HttpPostJson("/settings/indexer/start", {indexerRun: DOM.indexerRunCheckbox.checked}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    LogInfo(response[1].status);
                    DOM.indexerOnBatteryCheckbox.disabled = false;
                    DOM.algoIndexerRunCheckbox.checked = true;
                    DOM.baseIndexerRunCheckbox.checked = true;
                    DOM.ethereumIndexerRunCheckbox.checked = true;
                    DOM.solanaIndexerRunCheckbox.checked = true;
                } else {
                    LogError("Indexer Run Error");
                }
            } else {
                let response = await HttpPostJson("/settings/indexer/stop", {indexerRun: DOM.indexerRunCheckbox.checked}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    LogInfo(response[1].status);
                    DOM.indexerOnBatteryCheckbox.disabled = true;
                    DOM.algoIndexerRunCheckbox.checked = false;
                    DOM.baseIndexerRunCheckbox.checked = false;
                    DOM.ethereumIndexerRunCheckbox.checked = false;
                    DOM.solanaIndexerRunCheckbox.checked = false;
                } else {
                    LogError("Indexer Stop Error");
                }
            }
        }
        async function setIndexerOnBattery() {
            let response = await HttpPostJson("/settings/indexer/onBattery",
                {indexerOnBattery: DOM.indexerOnBatteryCheckbox.checked}, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Indexer On Battery Saved");
                ShowSavedToast();
            } else {
                LogError("Indexer On Battery Error");
            }
        }
        async function setBaseIndexerRunning() {
            let response = await HttpPostJson("/settings/base/indexer/running",
                {indexerRunning: DOM.baseIndexerRunCheckbox.checked}, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Base Indexer " + (DOM.baseIndexerRunCheckbox.checked ? "Started" : "Stopped"));
                ShowSavedToast();
                updateGlobalIndexerCheckbox();
            } else {
                LogError("Base Indexer Toggle Error");
                DOM.baseIndexerRunCheckbox.checked = !DOM.baseIndexerRunCheckbox.checked;
            }
        }
        async function setAlgoIndexerRunning() {
            let response = await HttpPostJson("/settings/algorand/indexer/running",
                {indexerRunning: DOM.algoIndexerRunCheckbox.checked}, DOM.csrfToken.value);
            if (response[0] === 200) {
                LogInfo("Algorand Indexer " + (DOM.algoIndexerRunCheckbox.checked ? "Started" : "Stopped"));
                ShowSavedToast();
                updateGlobalIndexerCheckbox();
            } else {
                LogError("Algorand Indexer Toggle Error");
                DOM.algoIndexerRunCheckbox.checked = !DOM.algoIndexerRunCheckbox.checked;
            }
        }
        function updateGlobalIndexerCheckbox() {
            const anyRunning = DOM.algoIndexerRunCheckbox.checked || DOM.baseIndexerRunCheckbox.checked || DOM.ethereumIndexerRunCheckbox.checked || DOM.solanaIndexerRunCheckbox.checked;
            DOM.indexerRunCheckbox.checked = anyRunning;
        }
        async function setIPFSPinning() {
            if (DOM.ipfsPinningKey.value === "**********") {
                ShowDialogModal("Please enter a new pinning key or clear the field to remove the pinning service");
                return;
            }
            const data = {
                pinningURL: DOM.ipfsPinningURL.value,
                pinningKey: DOM.ipfsPinningKey.value,
            }
            let response = await HttpPostJson("/settings/content/ipfsPinning", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                ShowSavedToast();
                await getIpfsPinning();
            } else {
                ShowDialogModal(response[1].status || "Failed to save IPFS pinning settings");
            }
        }
        async function setRemoveIPFSPinning() {
            let response = await HttpPostJson("/settings/content/ipfsPinning/remove", {}, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.ipfsPinningURL.value = "";
                DOM.ipfsPinningKey.value = "";
                ShowSavedToast();
            }
        }
        async function setIpfsGateway() {
            const data = {
                gateway: DOM.ipfsGatewayURL.value,
            }
            let response = await HttpPostJson("/settings/content/ipfsGateway", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                ShowSavedToast();
            } else {
                ShowDialogModal(response[1].status || "Failed to save IPFS gateway");
            }
        }
        async function setDefaultIpfsGateway() {
            const data = {
                gateway: "default",
            }
            let response = await HttpPostJson("/settings/content/ipfsGateway", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.ipfsGatewayURL.value = response[1].gateway || GetBootstrappedIpfsGateway();
                ShowSavedToast();
            }
        }
        async function setDebugMode() {
            const data = {
                debug: DOM.serverDebugModeCheckbox.checked,
            }
            let response = await HttpPostJson("/settings/server/debug", data, DOM.csrfToken.value);
            ShowSavedToast(); // todo: need a more graceful exit, as the server may restart at this point
        }
        async function setUninstall() {
            const uninstallHTML = "<span id=\"uninstallTitle\">Do you want to uninstall YourPlace? 🗑️</span><br>" +
                "<div class=\"form-check form-switch uninstallCheck\">\n" +
                "  <input class=\"form-check-input\" type=\"checkbox\" role=\"switch\" id=\"keepUploadFilesCheck\" checked>\n" +
                "  <label class=\"form-check-label\" for=\"switchCheckDefault\">Keep Uploaded Files</label>\n" +
                "</div>" +
                "<div class=\"form-check form-switch uninstallCheck\">\n" +
                "  <input class=\"form-check-input\" type=\"checkbox\" role=\"switch\" id=\"keepBlockchainDataCheck\">\n" +
                "  <label class=\"form-check-label\" for=\"switchCheckDefault\">Keep Blockchain Data</label>\n" +
                "</div>";
            const confirmed = await ShowModalYesNoHTML(uninstallHTML);
            if (confirmed) {
                let keepUploadFiles = (document.getElementById("keepUploadFilesCheck") as HTMLInputElement).checked;
                let keepBlockchainData = (document.getElementById("keepBlockchainDataCheck") as HTMLInputElement).checked;
                let data = {
                    uploadFiles: keepUploadFiles,
                    blockchainData: keepBlockchainData,
                }
                let response = await HttpPostJson("/settings/uninstall", data, DOM.csrfToken.value);
                if (response[0] === 200) {
                    ShowDialogModal("Uninstalling YourPlace...\nPlease Wait");
                    await Sleep(10000);
                    window.location.href = "https://yourplace.network/uninstall";
                } else {
                    ShowDialogModal(response[1].message);
                }
            }
        }
        async function setTorHiddenService() {
            const data = {
                enabled: DOM.torHiddenServiceCheck.checked,
            }
            let response = await HttpPostJson("/settings/privacy/torHiddenService", data, DOM.csrfToken.value);
            if (response[0] === 200 && response[1].status === "success") {
                ShowSavedToast();
            } else {
                DOM.torHiddenServiceCheck.checked = !DOM.torHiddenServiceCheck.checked;
                ShowDialogModal(response[1].status || "Failed to toggle TOR hidden service");
            }
        }
        let spotifyEnvLocked = false;
        async function getSpotifySettings() {
            DOM.spotifyRedirectUri.value = GetSpotifyRedirectUri();
            let response = await HttpGetJson("/settings/services/spotify/clientid");
            if (response[0] === 200) {
                spotifyEnvLocked = !!response[1].envLocked;
                DOM.spotifyClientId.value = response[1].clientId || "";
                if (spotifyEnvLocked) {
                    DOM.spotifyClientId.disabled = true;
                    DOM.saveSpotifyClientIdBtn.disabled = true;
                    DOM.removeSpotifyClientIdBtn.disabled = true;
                    DOM.spotifyClientId.placeholder = "Set via YOURPLACE_SPOTIFY_CLIENT_ID environment variable";
                }
                updateSpotifyStatusLight(!!DOM.spotifyClientId.value);
            }
        }
        async function removeSpotifyClientId() {
            let response = await HttpPostJson("/settings/services/spotify/clientid/remove", {}, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.spotifyClientId.value = "";
                updateSpotifyStatusLight(false);
                ShowSavedToast();
            } else {
                ShowDialogModal(response[1].status || "Failed to remove Spotify client ID");
            }
        }
        async function saveSpotifyClientId() {
            const clientId = DOM.spotifyClientId.value.trim();
            if (!/^[a-f0-9]{32}$/.test(clientId)) {
                ShowDialogModal("Invalid Spotify client ID format (expected 32-character hex string)");
                return;
            }
            let response = await HttpPostJson("/settings/services/spotify/clientid", {clientId: clientId}, DOM.csrfToken.value);
            if (response[0] === 200) {
                updateSpotifyStatusLight(true);
                ShowSavedToast();
            } else {
                ShowDialogModal(response[1].status || "Failed to save Spotify client ID");
            }
        }
        function showSpotifyHelpModal() {
            const redirectUri = XSSSanitizeValue(GetSpotifyRedirectUri());
            ShowDialogModalHTML(
                "<div class='modalBodyLeft'>" +
                "<b>Spotify Full-Track Playback Setup</b><br><br>" +
                "1. Create a new app in the <a href='https://developer.spotify.com/dashboard' target='_blank'>Spotify Developer Dashboard</a>.<br>" +
                "2. Add <b>" + redirectUri + "</b> to your app's Redirect URIs list.<br>" +
                "3. Under <b>APIs used</b>, enable <b>Web API</b> and <b>Web Playback SDK</b>.<br>" +
                "4. Copy the app's <b>Client ID</b> into the field above and click Save.<br>" +
                "5. Under <b>User Management</b>, add your own Spotify account name and email. You can whitelist up to 5 accounts total.<br><br>" +
                "Requires <b>Spotify Premium</b> on both the app owner (you) and the listener. Free accounts fall back to the 30-second preview." +
                "</div>"
            );
        }
        function updateSpotifyStatusLight(configured: boolean) {
            let tooltip = DOM.spotifyStatusLight.getAttribute("data-bs-original-title") || DOM.spotifyStatusLight.getAttribute("data-bs-title");
            let newTooltip = configured ? "Client ID configured" : "Client ID not configured";
            if (configured) {
                DOM.spotifyStatusLight.classList.remove("redLight");
                DOM.spotifyStatusLight.classList.add("greenLight");
            } else {
                DOM.spotifyStatusLight.classList.remove("greenLight");
                DOM.spotifyStatusLight.classList.add("redLight");
            }
            if (tooltip !== newTooltip) {
                let bsTooltip = window.bootstrap.Tooltip.getInstance(DOM.spotifyStatusLight);
                if (bsTooltip) {
                    bsTooltip.setContent({".tooltip-inner": newTooltip});
                }
                DOM.spotifyStatusLight.setAttribute("data-bs-title", newTooltip);
                DOM.spotifyStatusLight.setAttribute("data-bs-original-title", newTooltip);
            }
        }
        let xcomCredentialsValid = false;
        let xcomIsFreeTier = true;
        let xcomRateLimited = false;
        async function getXcomSettings() {
            let response = await HttpGetJson("/settings/services/xcom/settings");
            if (response[0] === 200) {
                DOM.xcomCrossPostCheckbox.checked = response[1].crossPostEnabled;
                DOM.xcomFeedAggregationCheckbox.checked = response[1].feedAggregationEnabled;
                updateXcomScrapeCredentialsVisibility();
            }
        }
        async function getXcomTier() {
            let response = await HttpGetJson("/settings/services/xcom/tier");
            if (response[0] === 200) {
                xcomIsFreeTier = response[1].isFreeTier;
                updateXcomScrapeCredentialsVisibility();
            }
        }
        function updateXcomScrapeCredentialsVisibility() {
            if (xcomIsFreeTier && DOM.xcomFeedAggregationCheckbox.checked) {
                DOM.xcomScrapeCredentialsDiv.style.display = "block";
            } else {
                DOM.xcomScrapeCredentialsDiv.style.display = "none";
            }
        }
        function showXcomCredentialsModal() {
            ShowDialogModalHTML(
                "<b>X.com API Credentials Required</b><br><br>" +
                "To use X.com features, you need to create an X.com Developer account and generate API credentials.<br><br>" +
                "<b>Steps:</b><br>" +
                "1. Go to the <a href='https://developer.x.com/en/portal/dashboard' target='_blank'>X Developer Portal</a><br>" +
                "2. Create a new App or use an existing one<br>" +
                "3. Generate your API Key, API Secret, Access Token, and Access Token Secret<br>" +
                "4. Enter the credentials above and click Save<br><br>" +
                "<a href='https://developer.x.com/en/docs/authentication/oauth-1-0a' target='_blank'>View X.com OAuth Documentation</a>"
            );
        }
        async function setXcomCrossPost() {
            const enabling = DOM.xcomCrossPostCheckbox.checked;
            if (enabling) {
                await getXcomCredentials();
                if (!xcomCredentialsValid) {
                    DOM.xcomCrossPostCheckbox.checked = false;
                    showXcomCredentialsModal();
                    return;
                }
            }
            let response = await HttpPostJson("/settings/services/xcom/crosspost", {enabled: enabling}, DOM.csrfToken.value);
            if (response[0] === 200) {
                ShowSavedToast();
            } else {
                DOM.xcomCrossPostCheckbox.checked = !enabling;
                ShowDialogModal(response[1].status || "Failed to update cross-post setting");
            }
        }
        async function setXcomFeedAggregation() {
            const enabling = DOM.xcomFeedAggregationCheckbox.checked;
            if (enabling) {
                await getXcomCredentials();
                if (!xcomCredentialsValid) {
                    DOM.xcomFeedAggregationCheckbox.checked = false;
                    showXcomCredentialsModal();
                    return;
                }
            }
            if (enabling) {
                await getXcomTier();
                if (xcomIsFreeTier) {
                    let response = await HttpPostJson("/settings/services/xcom/feedaggregation", {enabled: true}, DOM.csrfToken.value);
                    if (response[0] === 200) {
                        ShowSavedToast();
                        updateXcomScrapeCredentialsVisibility();
                    } else {
                        DOM.xcomFeedAggregationCheckbox.checked = false;
                        ShowDialogModal(response[1].status || "Failed to enable feed aggregation");
                    }
                } else {
                    let response = await HttpPostJson("/settings/services/xcom/feedaggregation", {enabled: true}, DOM.csrfToken.value);
                    if (response[0] === 200) {
                        ShowSavedToast();
                        updateXcomScrapeCredentialsVisibility();
                    } else {
                        DOM.xcomFeedAggregationCheckbox.checked = false;
                        ShowDialogModal(response[1].status || "Failed to enable feed aggregation");
                    }
                }
            } else {
                let response = await HttpPostJson("/settings/services/xcom/feedaggregation", {enabled: false}, DOM.csrfToken.value);
                if (response[0] === 200) {
                    ShowSavedToast();
                    updateXcomScrapeCredentialsVisibility();
                } else {
                    DOM.xcomFeedAggregationCheckbox.checked = true;
                    ShowDialogModal(response[1].status || "Failed to disable feed aggregation");
                }
            }
        }
        async function getXcomCredentials() {
            let response = await HttpGetJson("/settings/services/xcom/credentials");
            if (response[0] === 200) {
                DOM.xcomApiKey.value = response[1].apiKey || "";
                if (response[1].hasCredentials) {
                    DOM.xcomApiSecret.value = "**********";
                    DOM.xcomAccessToken.value = response[1].accessToken || "";
                    DOM.xcomAccessTokenSecret.value = "**********";
                } else {
                    DOM.xcomApiSecret.value = "";
                    DOM.xcomAccessToken.value = "";
                    DOM.xcomAccessTokenSecret.value = "";
                }
                xcomCredentialsValid = response[1].isValid;
                xcomRateLimited = response[1].rateLimited || false;
                updateXcomStatusLight(response[1].isValid);
                updateXcomRateLimitUI(response[1].rateLimited, response[1].rateLimitRemaining);
            }
        }
        function updateXcomRateLimitUI(rateLimited: boolean, remaining: string) {
            if (rateLimited) {
                DOM.testXcomCredentialsBtn.disabled = true;
                DOM.testXcomCredentialsBtn.textContent = "Rate Limited";
                DOM.testXcomCredentialsBtn.title = "X.com API rate limited. " + remaining + " remaining.";
            } else {
                DOM.testXcomCredentialsBtn.disabled = false;
                DOM.testXcomCredentialsBtn.textContent = "Test";
                DOM.testXcomCredentialsBtn.title = "";
            }
        }
        async function setXcomCredentials() {
            if (DOM.xcomApiSecret.value === "**********" || DOM.xcomAccessTokenSecret.value === "**********") {
                ShowDialogModal("Please enter new credentials or clear the fields to remove them");
                return;
            }
            const data = {
                apiKey: DOM.xcomApiKey.value,
                apiSecret: DOM.xcomApiSecret.value,
                accessToken: DOM.xcomAccessToken.value,
                accessTokenSecret: DOM.xcomAccessTokenSecret.value,
            }
            let response = await HttpPostJson("/settings/services/xcom/credentials", data, DOM.csrfToken.value);
            if (response[0] === 429 || response[1].rateLimited) {
                xcomRateLimited = true;
                updateXcomRateLimitUI(true, "24h0m0s");
                ShowDialogModalHTML(
                    "<b>X.com API Rate Limited</b><br><br>" +
                    "You have exceeded X.com's API rate limits. Credential testing is disabled for 24 hours.<br><br>" +
                    "Please try saving your credentials again later."
                );
                return;
            }
            if (response[0] === 200) {
                ShowSavedToast();
                await getXcomCredentials();
                await getXcomTier();
                updateXcomScrapeCredentialsVisibility();
            } else {
                ShowDialogModal(response[1].status || "Failed to save X.com credentials");
            }
        }
        async function removeXcomCredentials() {
            let response = await HttpPostJson("/settings/services/xcom/credentials/remove", {}, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.xcomApiKey.value = "";
                DOM.xcomApiSecret.value = "";
                DOM.xcomAccessToken.value = "";
                DOM.xcomAccessTokenSecret.value = "";
                xcomCredentialsValid = false;
                xcomIsFreeTier = true;
                updateXcomStatusLight(false);
                updateXcomScrapeCredentialsVisibility();
                ShowSavedToast();
            } else {
                ShowDialogModal(response[1].status || "Failed to remove X.com credentials");
            }
        }
        async function testXcomCredentials() {
            if (xcomRateLimited) {
                ShowDialogModalHTML(
                    "<b>X.com API Rate Limited</b><br><br>" +
                    "You have exceeded X.com's API rate limits. Testing is disabled for 24 hours to prevent further issues.<br><br>" +
                    "Your credentials are saved and will continue to work once the rate limit expires."
                );
                return;
            }
            DOM.testXcomCredentialsBtn.disabled = true;
            DOM.testXcomCredentialsBtn.textContent = "Testing...";
            let response = await HttpGetJson("/settings/services/xcom/test");
            if (response[1].rateLimited) {
                xcomRateLimited = true;
                updateXcomRateLimitUI(true, "24h0m0s");
                ShowDialogModalHTML(
                    "<b>X.com API Rate Limited</b><br><br>" +
                    "You have exceeded X.com's API rate limits. Testing is disabled for 24 hours to prevent further issues.<br><br>" +
                    "Your credentials are saved and will continue to work once the rate limit expires."
                );
                return;
            }
            DOM.testXcomCredentialsBtn.disabled = false;
            DOM.testXcomCredentialsBtn.textContent = "Test";
            if (response[0] === 200 && response[1].isValid) {
                updateXcomStatusLight(true);
                ShowToast("X.com credentials are valid");
            } else {
                updateXcomStatusLight(false);
                ShowDialogModal(response[1].status || "X.com credentials are invalid");
            }
        }
        function updateXcomStatusLight(isValid: boolean) {
            let tooltip = DOM.xcomStatusLight.getAttribute("data-bs-original-title") || DOM.xcomStatusLight.getAttribute("data-bs-title");
            let newTooltip = isValid ? "API credentials valid" : "API credentials not configured";
            if (isValid) {
                DOM.xcomStatusLight.classList.remove("redLight");
                DOM.xcomStatusLight.classList.add("greenLight");
            } else {
                DOM.xcomStatusLight.classList.remove("greenLight");
                DOM.xcomStatusLight.classList.add("redLight");
            }
            if (tooltip !== newTooltip) {
                let bsTooltip = window.bootstrap.Tooltip.getInstance(DOM.xcomStatusLight);
                if (bsTooltip) {
                    bsTooltip.setContent({".tooltip-inner": newTooltip});
                }
                DOM.xcomStatusLight.setAttribute("data-bs-title", newTooltip);
                DOM.xcomStatusLight.setAttribute("data-bs-original-title", newTooltip);
            }
        }
        function updateXcomScrapeStatusLight(isValid: boolean) {
            let tooltip = DOM.xcomScrapeStatusLight.getAttribute("data-bs-original-title") || DOM.xcomScrapeStatusLight.getAttribute("data-bs-title");
            let newTooltip = isValid ? "Login credentials valid" : "Login credentials not configured";
            if (isValid) {
                DOM.xcomScrapeStatusLight.classList.remove("redLight");
                DOM.xcomScrapeStatusLight.classList.add("greenLight");
            } else {
                DOM.xcomScrapeStatusLight.classList.remove("greenLight");
                DOM.xcomScrapeStatusLight.classList.add("redLight");
            }
            if (tooltip !== newTooltip) {
                let bsTooltip = window.bootstrap.Tooltip.getInstance(DOM.xcomScrapeStatusLight);
                if (bsTooltip) {
                    bsTooltip.setContent({".tooltip-inner": newTooltip});
                }
                DOM.xcomScrapeStatusLight.setAttribute("data-bs-title", newTooltip);
                DOM.xcomScrapeStatusLight.setAttribute("data-bs-original-title", newTooltip);
            }
        }
        async function getXcomScrapeCredentials() {
            let response = await HttpGetJson("/settings/services/xcom/scrape/credentials");
            if (response[0] === 200) {
                DOM.xcomScrapeEmail.value = response[1].email || "";
                DOM.xcomScrapeUsername.value = response[1].username || "";
                if (response[1].hasPassword) {
                    DOM.xcomScrapePassword.value = "**********";
                } else {
                    DOM.xcomScrapePassword.value = "";
                }
                updateXcomScrapeStatusLight(response[1].isValid || false);
            }
        }
        async function setXcomScrapeCredentials() {
            if (DOM.xcomScrapePassword.value === "**********") {
                ShowDialogModal("Please enter a new password or clear the field to remove credentials");
                return;
            }
            let confirmed = await ShowModalYesNoHTML(
                "<b>Experimental Feature Warning</b><br><br>" +
                "This screen scraping feature is <b>experimental</b> and may cause issues with your X.com account, " +
                "including but not limited to account suspension or termination.<br><br>" +
                "We recommend purchasing <a href='https://developer.x.com/en/portal/products' target='_blank'>Basic or Pro API access</a> " +
                "for reliable feed aggregation.<br><br>" +
                "By proceeding, you accept all responsibility for its use.<br><br>" +
                "Do you wish to continue?"
            );
            if (!confirmed) {
                await removeXcomScrapeCredentials();
                DOM.xcomFeedAggregationCheckbox.checked = false;
                await HttpPostJson("/settings/services/xcom/feedaggregation", {enabled: false}, DOM.csrfToken.value);
                updateXcomScrapeCredentialsVisibility();
                return;
            }
            const data = {
                email: DOM.xcomScrapeEmail.value,
                username: DOM.xcomScrapeUsername.value,
                password: DOM.xcomScrapePassword.value,
            }
            let response = await HttpPostJson("/settings/services/xcom/scrape/credentials", data, DOM.csrfToken.value);
            if (response[0] === 200) {
                ShowSavedToast();
                await getXcomScrapeCredentials();
            } else {
                ShowDialogModal(response[1].status || "Failed to save X.com scraping credentials");
            }
        }
        async function removeXcomScrapeCredentials() {
            let response = await HttpPostJson("/settings/services/xcom/scrape/credentials/remove", {}, DOM.csrfToken.value);
            if (response[0] === 200) {
                DOM.xcomScrapeEmail.value = "";
                DOM.xcomScrapeUsername.value = "";
                DOM.xcomScrapePassword.value = "";
                updateXcomScrapeStatusLight(false);
                ShowSavedToast();
            } else {
                ShowDialogModal(response[1].status || "Failed to remove X.com scraping credentials");
            }
        }
        async function testXcomScrapeCredentials() {
            DOM.testXcomScrapeCredentialsBtn.disabled = true;
            DOM.testXcomScrapeCredentialsBtn.textContent = "Testing...";
            let response = await HttpGetJson("/settings/services/xcom/scrape/test");
            DOM.testXcomScrapeCredentialsBtn.disabled = false;
            DOM.testXcomScrapeCredentialsBtn.textContent = "Test";
            if (response[0] === 200 && response[1].isValid) {
                updateXcomScrapeStatusLight(true);
                ShowToast("Login credentials are valid");
            } else {
                updateXcomScrapeStatusLight(false);
                ShowDialogModal(response[1].status || "Login credentials are invalid");
            }
        }

        /* Throttle Slider */
        function getThumbElement(slider: HTMLInputElement): HTMLElement {
            const thumbPosition = (Number(slider.value) - Number(slider.min)) /
                (Number(slider.max) - Number(slider.min));
            const inputRect = slider.getBoundingClientRect();
            const thumbWidth = 16;
            return {
                getBoundingClientRect: () => ({
                    width: thumbWidth,
                    height: thumbWidth,
                    top: inputRect.top,
                    bottom: inputRect.bottom,
                    left: inputRect.left + (thumbPosition * (inputRect.width - thumbWidth)),
                    right: inputRect.left + (thumbPosition * (inputRect.width - thumbWidth)) + thumbWidth,
                    x: inputRect.left + (thumbPosition * (inputRect.width - thumbWidth)),
                    y: inputRect.top,
                    toJSON: () => {}
                }),
                clientWidth: thumbWidth,
                clientHeight: thumbWidth
            } as unknown as HTMLElement;
        }
        function showBaseTooltip() {
            DOM.baseThrottleTooltip.style.display = 'block';
            if (!popperInstance) {
                popperInstance = createPopper(getThumbElement(DOM.baseThrottle), DOM.baseThrottleTooltip, {
                    placement: 'top',
                    modifiers: [{name: 'offset', options: {offset: [0, 8]}}],
                });
            }
        }
        function hideBaseTooltip() {
            DOM.baseThrottleTooltip.style.display = 'none';
            if (popperInstance) {
                popperInstance.destroy();
                popperInstance = null;
            }
        }
        function updateBaseTooltip() {
            DOM.baseThrottleTooltip.querySelector('.throttle-tooltip-inner')!.textContent = DOM.baseThrottle.value;
            if (popperInstance) {
                popperInstance.state.elements.reference = getThumbElement(DOM.baseThrottle);
                popperInstance.update();
            }
        }
        function showAlgoTooltip() {
            DOM.algoThrottleTooltip.style.display = 'block';
            if (!algoPopperInstance) {
                algoPopperInstance = createPopper(getThumbElement(DOM.algoThrottle), DOM.algoThrottleTooltip, {
                    placement: 'top',
                    modifiers: [{name: 'offset', options: {offset: [0, 8]}}],
                });
            }
        }
        function hideAlgoTooltip() {
            DOM.algoThrottleTooltip.style.display = 'none';
            if (algoPopperInstance) {
                algoPopperInstance.destroy();
                algoPopperInstance = null;
            }
        }
        function updateAlgoTooltip() {
            DOM.algoThrottleTooltip.querySelector('.throttle-tooltip-inner')!.textContent = DOM.algoThrottle.value;
            if (algoPopperInstance) {
                algoPopperInstance.state.elements.reference = getThumbElement(DOM.algoThrottle);
                algoPopperInstance.update();
            }
        }
        DOM.baseThrottle.addEventListener("input", () => { showBaseTooltip(); updateBaseTooltip(); });
        DOM.baseThrottle.addEventListener("mousedown", showBaseTooltip);
        DOM.baseThrottle.addEventListener("touchstart", showBaseTooltip);
        DOM.baseThrottle.addEventListener("mouseup", hideBaseTooltip);
        DOM.baseThrottle.addEventListener("mouseleave", hideBaseTooltip);
        DOM.baseThrottle.addEventListener("touchend", hideBaseTooltip);
        DOM.algoThrottle.addEventListener("input", () => { showAlgoTooltip(); updateAlgoTooltip(); });
        DOM.algoThrottle.addEventListener("mousedown", showAlgoTooltip);
        DOM.algoThrottle.addEventListener("touchstart", showAlgoTooltip);
        DOM.algoThrottle.addEventListener("mouseup", hideAlgoTooltip);
        DOM.algoThrottle.addEventListener("mouseleave", hideAlgoTooltip);
        DOM.algoThrottle.addEventListener("touchend", hideAlgoTooltip);
        function showEthereumTooltip() {
            DOM.ethereumThrottleTooltip.style.display = 'block';
            if (!ethereumPopperInstance) {
                ethereumPopperInstance = createPopper(getThumbElement(DOM.ethereumThrottle), DOM.ethereumThrottleTooltip, {
                    placement: 'top',
                    modifiers: [{name: 'offset', options: {offset: [0, 8]}}],
                });
            }
        }
        function hideEthereumTooltip() {
            DOM.ethereumThrottleTooltip.style.display = 'none';
            if (ethereumPopperInstance) {
                ethereumPopperInstance.destroy();
                ethereumPopperInstance = null;
            }
        }
        function updateEthereumTooltip() {
            DOM.ethereumThrottleTooltip.querySelector('.throttle-tooltip-inner')!.textContent = DOM.ethereumThrottle.value;
            if (ethereumPopperInstance) {
                ethereumPopperInstance.state.elements.reference = getThumbElement(DOM.ethereumThrottle);
                ethereumPopperInstance.update();
            }
        }
        DOM.ethereumThrottle.addEventListener("input", () => { showEthereumTooltip(); updateEthereumTooltip(); });
        DOM.ethereumThrottle.addEventListener("mousedown", showEthereumTooltip);
        DOM.ethereumThrottle.addEventListener("touchstart", showEthereumTooltip);
        DOM.ethereumThrottle.addEventListener("mouseup", hideEthereumTooltip);
        DOM.ethereumThrottle.addEventListener("mouseleave", hideEthereumTooltip);
        DOM.ethereumThrottle.addEventListener("touchend", hideEthereumTooltip);

        /* Event Listeners */
        DOM.baseDataDirectory!.addEventListener("change", setBaseDataDirectory);
        DOM.baseDefaultDataDirectoryBtn!.addEventListener("click", setDefaultBaseDataDirectory);
        DOM.baseFullNodeCheckbox!.addEventListener("change", setBaseFullNode);
        DOM.baseThrottle!.addEventListener("change", setBaseThrottle);
        DOM.baseSaveDataDirectoryBtn!.addEventListener("click", setBaseDataDirectory);
        DOM.baseIndexerResetBtn!.addEventListener("click", setBaseIndexerReset);
        DOM.baseCatchUpFullBtn!.addEventListener("click", function() { setBaseIndexerCatchUp("full").then(); });
        DOM.baseCatchUpHelpBtn!.addEventListener("click", function() { setBaseIndexerCatchUp("h").then(); });
        DOM.defaultBaseURLBtn!.addEventListener("click", setDefaultBaseURL);
        DOM.defaultUploadDirectoryBtn!.addEventListener("click", setDefaultUploadDirectory);
        DOM.saveBaseURLBtn!.addEventListener("click", setBaseURL);
        DOM.saveUploadDirectoryBtn!.addEventListener("click", setUploadDirectory);
        DOM.spiceometerCheck!.addEventListener("change", setSpiceometer);
        DOM.indexerRunCheckbox!.addEventListener("change", setIndexerRunning);
        DOM.indexerOnBatteryCheckbox!.addEventListener("change", setIndexerOnBattery);
        DOM.retestPortsBtn!.addEventListener("click", getNetworkPorts);
        DOM.saveIpfsPinningBtn.addEventListener("click", setIPFSPinning);
        DOM.removeIpfsPinningBtn.addEventListener("click", setRemoveIPFSPinning);
        DOM.ipfsPinningKey.addEventListener("focus", function() {
            if (DOM.ipfsPinningKey.value === "**********") {
                DOM.ipfsPinningKey.value = "";
            }
        });
        DOM.saveIpfsGatewayBtn.addEventListener("click", setIpfsGateway);
        DOM.defaultIpfsGatewayBtn.addEventListener("click", setDefaultIpfsGateway);
        DOM.serverDebugModeCheckbox.addEventListener("change", setDebugMode);
        DOM.serverUpdateBtn.addEventListener("click", getServerUpdates);
        DOM.serverUninstallBtn.addEventListener("click", setUninstall);
        DOM.serverLogsViewBtn.addEventListener("click", getServerLogs);
        DOM.helperLogsViewBtn.addEventListener("click", getHelperLogs);
        DOM.torHiddenServiceCheck.addEventListener("change", setTorHiddenService);
        DOM.baseIndexerRunCheckbox!.addEventListener("change", setBaseIndexerRunning);
        DOM.algoThrottle!.addEventListener("change", setAlgoThrottle);
        DOM.algoIndexerResetBtn!.addEventListener("click", setAlgoIndexerReset);
        DOM.algoCatchUpFullBtn!.addEventListener("click", function() { setAlgoIndexerCatchUp("full").then(); });
        DOM.algoCatchUpHelpBtn!.addEventListener("click", function() { setAlgoIndexerCatchUp("h").then(); });
        DOM.defaultAlgoURLBtn!.addEventListener("click", setDefaultAlgoURL);
        DOM.saveAlgoURLBtn!.addEventListener("click", setAlgoURL);
        DOM.algoIndexerRunCheckbox!.addEventListener("change", setAlgoIndexerRunning);
        DOM.defaultEthereumURLBtn!.addEventListener("click", setDefaultEthereumURL);
        DOM.ethereumCatchUpFullBtn!.addEventListener("click", function() { setEthereumIndexerCatchUp("full").then(); });
        DOM.ethereumCatchUpHelpBtn!.addEventListener("click", function() { setEthereumIndexerCatchUp("h").then(); });
        DOM.ethereumIndexerResetBtn!.addEventListener("click", setEthereumIndexerReset);
        DOM.ethereumIndexerRunCheckbox!.addEventListener("change", setEthereumIndexerRunning);
        DOM.ethereumThrottle!.addEventListener("change", setEthereumThrottle);
        DOM.saveEthereumURLBtn!.addEventListener("click", setEthereumURL);
        DOM.collapseSolana.addEventListener("shown.bs.collapse", getSolanaSettings);
        DOM.defaultSolanaURLBtn.addEventListener("click", () => setSolanaSetting("url", {solanaURL: "default"}));
        DOM.saveSolanaURLBtn.addEventListener("click", () => setSolanaSetting("url", {solanaURL: DOM.solanaURL.value.trim()}));
        DOM.saveSolanaThrottleBtn.addEventListener("click", () => setSolanaSetting("throttle", {throttle: DOM.solanaThrottle.valueAsNumber}));
        DOM.solanaIndexerRunCheckbox.addEventListener("change", () => setSolanaSetting("indexer/running", {indexerRunning: DOM.solanaIndexerRunCheckbox.checked}));
        DOM.solanaIndexerCatchUpBtn.addEventListener("click", () => setSolanaSetting("indexerCatchUp", {indexerCatchUp: "full"}));
        DOM.solanaIndexerResetBtn.addEventListener("click", async () => {
            if (await ShowModalYesNoHTML("Clear cached Solana data and rebuild the index from the configured RPC?")) {
                await setSolanaSetting("indexerReset", {indexerReset: true});
            }
        });
        DOM.saveSpotifyClientIdBtn.addEventListener("click", saveSpotifyClientId);
        DOM.removeSpotifyClientIdBtn.addEventListener("click", removeSpotifyClientId);
        DOM.helpSpotifyClientIdBtn.addEventListener("click", showSpotifyHelpModal);
        DOM.xcomCrossPostCheckbox.addEventListener("change", setXcomCrossPost);
        DOM.xcomFeedAggregationCheckbox.addEventListener("change", setXcomFeedAggregation);
        DOM.saveXcomCredentialsBtn.addEventListener("click", setXcomCredentials);
        DOM.removeXcomCredentialsBtn.addEventListener("click", removeXcomCredentials);
        DOM.testXcomCredentialsBtn.addEventListener("click", testXcomCredentials);
        DOM.xcomApiSecret.addEventListener("focus", function() {
            if (DOM.xcomApiSecret.value === "**********") {
                DOM.xcomApiSecret.value = "";
            }
        });
        DOM.xcomAccessTokenSecret.addEventListener("focus", function() {
            if (DOM.xcomAccessTokenSecret.value === "**********") {
                DOM.xcomAccessTokenSecret.value = "";
            }
        });
        DOM.saveXcomScrapeCredentialsBtn.addEventListener("click", setXcomScrapeCredentials);
        DOM.removeXcomScrapeCredentialsBtn.addEventListener("click", removeXcomScrapeCredentials);
        DOM.testXcomScrapeCredentialsBtn.addEventListener("click", testXcomScrapeCredentials);
        DOM.xcomScrapePassword.addEventListener("focus", function() {
            if (DOM.xcomScrapePassword.value === "**********") {
                DOM.xcomScrapePassword.value = "";
            }
        });

        /* On-Demand Loading */
        DOM.collapseWallet.addEventListener("show.bs.collapse", function() {
            getWalletInfo().then();
            getWalletConnectionStatuses().then();
        });
        DOM.collapseContent.addEventListener("show.bs.collapse", function() {
            if (gatewayMode) {
                return;
            }
            getUploadDirectory().then();
            getIpfsPinning().then();
            getIpfsGateway().then();
            getSpiceometer().then();
            getOllamaEnabled().then();
            getOllamaModelEnabled().then();
        });
        DOM.collapseBlockchain.addEventListener("show.bs.collapse", function() {
            getIndexerRunning().then();
            getIndexerStatus().then();
            if (!gatewayMode) {
                getIndexerOnBattery().then();
            }
        });
        DOM.collapseBase.addEventListener("show.bs.collapse", function() {
            getBaseIndexerProgress().then();
            getBaseThrottle().then();
            getBaseIndexerRunning().then();
            getBaseIndexerStatus().then();
            if (!gatewayMode) {
                getBaseURL().then();
                getBaseFullNode().then();
                getBaseDataDirectory().then();
            }
        });
        DOM.collapseAlgo.addEventListener("show.bs.collapse", function() {
            getAlgoIndexerProgress().then();
            getAlgoThrottle().then();
            getAlgoIndexerRunning().then();
            getAlgoIndexerStatus().then();
            if (!gatewayMode) {
                getAlgoURL().then();
            }
        });
        DOM.collapseEthereum.addEventListener("show.bs.collapse", function() {
            getEthereumIndexerProgress().then();
            getEthereumThrottle().then();
            getEthereumIndexerRunning().then();
            getEthereumIndexerStatus().then();
            if (!gatewayMode) {
                getEthereumURL().then();
            }
        });
        DOM.collapseServerInfo.addEventListener("show.bs.collapse", function() {
            getServerVersion().then();
            if (!gatewayMode) {
                getDebugMode().then();
                getServerRuntime().then();
            }
        });
        DOM.collapseNetworking.addEventListener("show.bs.collapse", function() {
            if (gatewayMode) {
                return;
            }
            getNetworkPorts().then();
        });
        DOM.collapseSpotify.addEventListener("show.bs.collapse", function() {
            if (gatewayMode) {
                return;
            }
            getSpotifySettings().then();
        });
        DOM.collapseXcom.addEventListener("show.bs.collapse", function() {
            if (gatewayMode) {
                return;
            }
            getXcomCredentials().then();
            getXcomSettings().then();
            getXcomTier().then();
            getXcomScrapeCredentials().then();
        });

        init().then();
    }
})();
