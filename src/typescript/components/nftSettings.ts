import {HttpGetJson, HttpPostJson} from "../util/network";
import {WalletConnectAddress, WalletGetExplorerTxLink, WalletGetNFTNetworks, WalletNFTAmountToUnits, WalletNFTSuggestedCost, WalletNFTUnitsToAmount, WalletValidateNFTField} from "../util/blockchain/wallet";
import {ShowDialogModal} from "./modalDialog";
import {InitNFTTemplate} from "./nftTemplate";

type AddressConnection = {input: HTMLInputElement; button: HTMLButtonElement; network: () => string; role: string; revision: number};
type ChainConfig = {
    network: string; chainId: string; sender: string; contract: string; codeHash: string;
    metadataUri: string; metadataHash: string; name: string; unit: string; maxCost: string; maxTopUp: number;
};
type ChainForm = {
    network: string; label: string; controls: HTMLElement; panel: HTMLElement; include: HTMLInputElement; sender: HTMLInputElement;
    chainId?: HTMLInputElement; contract?: HTMLInputElement; codeHash?: HTMLInputElement;
    cost: HTMLInputElement; topUp: HTMLInputElement; registered: boolean;
    secret: HTMLInputElement; saveKey: HTMLButtonElement; keyStatus: HTMLElement; readiness: HTMLElement; keyManaged: boolean;
};
type MintEstimate = {expires: number; loading: boolean; usd?: number};
type Registration = {operatorNetwork: string; operatorAddress: string; chains: ChainConfig[]};

export function InitNFTSettings() {
    const DOM = {
        root: document.getElementById("nftSettings"),
        form: document.getElementById("nftForm") as HTMLFormElement,
        enabled: document.getElementById("nftEnabled") as HTMLInputElement,
        autoMintControls: document.getElementById("nftAutoMintControls")!,
        dailyLimitControls: document.getElementById("nftDailyLimitControls")!,
        limitEnabled: document.getElementById("nftLimitEnabled") as HTMLInputElement,
        limit: document.getElementById("nftDailyLimit") as HTMLInputElement,
        limitLabel: document.getElementById("nftDailyLimitLabel")!,
        chains: document.getElementById("nftChains")!,
        counts: document.getElementById("nftCounts")!,
        status: document.getElementById("nftStatus")!,
        queue: document.getElementById("nftQueue")!,
        queuePanel: document.getElementById("collapseNFTQueue")!,
        page: document.getElementById("nftPage")!,
        previous: document.getElementById("nftPrevious") as HTMLButtonElement,
        next: document.getElementById("nftNext") as HTMLButtonElement,
        refresh: document.getElementById("nftRefresh") as HTMLButtonElement,
        save: document.getElementById("nftSave") as HTMLButtonElement,
        saveOperator: document.getElementById("nftSaveOperator") as HTMLButtonElement,
        csrf: document.getElementById("csrfToken") as HTMLInputElement,
        registrationForm: document.getElementById("nftRegistrationForm") as HTMLFormElement,
        registrationHelp: document.getElementById("nftRegistrationHelp") as HTMLButtonElement,
        registrationSource: document.getElementById("nftRegistrationSource")!,
        operatorNetwork: document.getElementById("nftOperatorNetwork") as HTMLSelectElement,
        operatorAddress: document.getElementById("nftOperatorAddress") as HTMLInputElement,
        operatorStatus: document.getElementById("nftOperatorStatus")!,
    };
    if (DOM.root?.dataset.operator !== "true") return;
    let forms: ChainForm[] = [];
    let addressConnections: AddressConnection[] = [];
    let connectionBusy = false;
    let costEstimatesPending = 0;
    let registrationGeneration = 0;
    let registrationLocked = true;
    let registrationSaving = false;
    let registration: Registration = {operatorNetwork: "", operatorAddress: "", chains: []};
    let offset = 0;
    let loading = false;
    let estimateGeneration = 0;
    let operatorDraftNetwork = "";
    const operatorDrafts = new Map<string, string>();
    const mintEstimates = new Map<string, MintEstimate>();
    const templatePicker = InitNFTTemplate(() => {
        mintEstimates.clear();
        estimateGeneration++;
        updateDailyEstimate();
    });

    function accordion(parent: HTMLElement, id: string, title: string): HTMLDivElement {
        const item = document.createElement("div");
        const heading = document.createElement("h2");
        const button = document.createElement("button");
        const text = document.createElement("b");
        const panel = document.createElement("div");
        const body = document.createElement("div");
        item.className = "accordion-item";
        heading.className = "accordion-header";
        heading.id = id + "Heading";
        button.className = "accordion-button button collapsed";
        button.type = "button";
        button.dataset.bsToggle = "collapse";
        button.dataset.bsTarget = "#" + id;
        button.setAttribute("aria-expanded", "false");
        button.setAttribute("aria-controls", id);
        text.textContent = title;
        button.append(text);
        heading.append(button);
        panel.id = id;
        panel.className = "accordion-collapse collapse";
        panel.dataset.bsParent = "#" + parent.id;
        panel.setAttribute("aria-labelledby", heading.id);
        body.className = "accordion-body";
        panel.append(body);
        item.append(heading, panel);
        parent.append(item);
        return body;
    }
    function addressInput(input: HTMLInputElement, network: () => string, role: string) {
        const group = document.createElement("div");
        const button = document.createElement("button");
        const icon = document.createElement("i");
        const connection = {input, button, network, role, revision: 0};
        group.className = "input-group nftAddressGroup";
        button.type = "button";
        button.className = "btn btn-secondary";
        icon.className = "bi bi-wallet2";
        icon.setAttribute("aria-hidden", "true");
        button.append(icon);
        input.before(group);
        group.append(input, button);
        addressConnections.push(connection);
        input.addEventListener("input", () => { connection.revision++; });
        button.addEventListener("click", () => connectAddress(connection));
    }
    async function connectAddress(connection: AddressConnection) {
        const {input, button} = connection;
        const network = connection.network();
        const generation = registrationGeneration;
        const revision = connection.revision;
        const value = input.value;
        const icon = button.firstElementChild!;
        if (connectionBusy || registrationLocked || registrationSaving || input.disabled || input.readOnly) return;
        connectionBusy = true;
        icon.className = "spinner-border spinner-border-sm";
        button.setAttribute("aria-busy", "true");
        DOM.status.textContent = "";
        updateAddressControls();
        try {
            const result = await WalletConnectAddress(network);
            if (generation !== registrationGeneration || revision !== connection.revision || network !== connection.network() || input.value !== value || !input.isConnected || input.disabled || input.readOnly) return;
            if (result.status === "success") {
                input.value = result.address;
                input.dispatchEvent(new Event("input", {bubbles: true}));
            } else if (result.status === "error") {
                DOM.status.textContent = result.message;
            }
        } finally {
            icon.className = "bi bi-wallet2";
            button.removeAttribute("aria-busy");
            connectionBusy = false;
            updateAddressControls();
        }
    }
    function field(parent: HTMLElement, label: string, value: string, readonly = false, numeric = false, help?: {id: string; text: string}): HTMLInputElement {
        const wrapper = document.createElement(help ? "div" : "label");
        const text = document.createElement("span");
        const input = document.createElement("input");
        wrapper.className = "nftField";
        text.textContent = label;
        input.className = "form-control";
        input.value = value;
        input.readOnly = readonly;
        input.type = numeric ? "number" : "text";
        if (numeric) { input.min = "0"; input.step = "1"; }
        if (help) {
            const heading = document.createElement("div");
            const caption = document.createElement("label");
            heading.className = "nftFieldHeading";
            input.id = help.id;
            caption.htmlFor = input.id;
            caption.append(text);
            heading.append(caption, helpButton(label, help.text));
            wrapper.append(heading, input);
        } else {
            wrapper.append(text, input);
        }
        parent.append(wrapper);
        return input;
    }
    function helpButton(title: string, message: string): HTMLButtonElement {
        const button = document.createElement("button");
        const icon = document.createElement("i");
        button.type = "button";
        button.className = "nftHelpButton";
        button.title = title + " help";
        button.setAttribute("aria-label", title + " help");
        button.setAttribute("aria-haspopup", "dialog");
        icon.className = "bi bi-question-circle";
        icon.setAttribute("aria-hidden", "true");
        button.append(icon);
        button.addEventListener("click", () => {
            document.getElementById("modalDialog")!.addEventListener("hidden.bs.modal", () => button.focus(), {once: true});
            ShowDialogModal(title + ": " + message);
        });
        return button;
    }

    async function load() {
        const [status, response] = await HttpGetJson("/settings/content/nft");
        if (status !== 200 || !response) { DOM.status.textContent = "Settings unavailable"; return; }
        registration = response.registration;
        registrationLocked = response.registrationSource === "environment";
        registrationGeneration++;
        DOM.enabled.checked = response.config.enabled;
        DOM.limitEnabled.checked = response.config.dailyLimit > 0;
        DOM.limit.value = String(response.config.dailyLimit || 100);
        DOM.operatorNetwork.replaceChildren();
        operatorDrafts.clear();
        operatorDraftNetwork = registration.operatorNetwork;
        operatorDrafts.set(operatorDraftNetwork, registration.operatorAddress);
        DOM.operatorAddress.value = registration.operatorAddress;
        DOM.operatorStatus.textContent = "";
        DOM.registrationSource.textContent = registrationLocked ? "Gateway environment override" : "";
        DOM.registrationSource.hidden = !registrationLocked;
        templatePicker.update(response.config.template, registration);
        DOM.chains.replaceChildren();
        forms = [];
        addressConnections = addressConnections.filter(connection => connection.input === DOM.operatorAddress);
        for (const chain of WalletGetNFTNetworks()) {
            const option = document.createElement("option");
            const registered = registration.chains?.find(item => item.network === chain.network);
            const saved = response.config.chains?.find((item: ChainConfig) => item.network === chain.network);
            const credentials = response.credentialAddresses?.[chain.network] || "";
            const section = document.createElement("div");
            const controls = document.createElement("div");
            const toggle = document.createElement("div");
            const include = document.createElement("input");
            const label = document.createElement("label");
            const readiness = document.createElement("span");
            const configuration = document.createElement("span");
            const address = document.createElement("span");
            const details = document.createElement("div");
            option.value = chain.network;
            option.textContent = chain.label;
            DOM.operatorNetwork.append(option);
            section.className = "nftNetwork";
            controls.className = "nftNetworkControls nftNested";
            toggle.className = "form-check form-switch nftInclude";
            include.id = "nftChain-" + chain.network;
            include.type = "checkbox";
            include.className = "form-check-input";
            include.setAttribute("role", "switch");
            include.checked = !!saved;
            label.className = "form-check-label";
            label.htmlFor = include.id;
            label.textContent = chain.label;
            readiness.className = "nftReadiness";
            readiness.dataset.network = chain.network;
            readiness.textContent = response.ready?.[chain.network] ? "Credentials ready" : "Credentials required";
            configuration.textContent = registered ? "Registered" : "Registration required";
            configuration.className = "nftRegistrationState";
            address.className = "nftIssuer";
            address.textContent = registered?.sender || credentials || "Issuing address unavailable";
            details.className = "accordion nftNested";
            details.id = "nftNetworkDetails-" + chain.network;
            toggle.append(include, label);
            controls.append(configuration, readiness, address, details);
            section.append(toggle, controls);
            DOM.chains.append(section);
            const body = accordion(details, "nftChainPanel-" + chain.network, "Advanced");
            const panel = body.parentElement!;
            const grid = document.createElement("div");
            const keyControls = document.createElement("div");
            const keyToolbar = document.createElement("div");
            const saveKey = document.createElement("button");
            const keyStatus = document.createElement("span");
            const keyIcon = document.createElement("i");
            const keySource = response.credentialSources?.[chain.network];
            const keyManaged = keySource === "environment" || keySource === "deployment";
            const secret = field(keyControls, chain.credentialLabel, "", false, false, {id: "nftSecret-" + chain.network, text: "The issuing wallet's signing credential. Saved in this server's OS secret storage and restored after restart. Must match any registered issuing address. Environment and deployment credentials take priority."});
            secret.type = "password";
            secret.autocomplete = "new-password";
            secret.spellcheck = false;
            secret.maxLength = 1024;
            secret.autocapitalize = "none";
            secret.placeholder = keySource === "os" ? "Enter a replacement" : chain.credentialLabel;
            keyControls.className = "nftKeyControls";
            keyControls.hidden = keyManaged;
            keyToolbar.className = "nftToolbar";
            saveKey.type = "button";
            saveKey.className = "btn btn-primary nftTextButton";
            keyIcon.className = "bi bi-floppy";
            keyIcon.setAttribute("aria-hidden", "true");
            saveKey.append(keyIcon, " Save key");
            keyStatus.setAttribute("role", "status");
            keyStatus.setAttribute("aria-live", "polite");
            keyToolbar.append(saveKey, keyStatus);
            keyControls.append(keyToolbar);
            body.append(keyControls);
            if (keyManaged) {
                const managed = document.createElement("p");
                managed.textContent = keySource === "environment" ? "Key managed by environment" : "Key managed by deployment";
                body.append(managed);
            }
            grid.className = "nftFields";
            body.append(grid);
            const sender = field(grid, "Issuing wallet address", registered?.sender || credentials, false, false, {id: "nftSender-" + chain.network, text: "Derived from the provisioned key. An explicit override must match the key installed for this network. Saving confirms this address; wallet connection only fills the field."});
            sender.placeholder = "Derived from credentials";
            addressInput(sender, () => chain.network, "issuing wallet");
            const chainId = chain.chainIdLabel ? field(grid, chain.chainIdLabel, registered?.chainId || "", false, false, {id: "nftGenesis-" + chain.network, text: "Read from the configured node on first save, then pinned. An explicit override must match the node."}) : undefined;
            if (chainId) chainId.placeholder = "Automatic";
            const contract = chain.collection ? field(grid, "Collection contract", registered?.contract || chain.defaultContract, false, false, {id: "nftContract-" + chain.network, text: "Destination collection, not the source NFT. The deployed implementation must match the approved runtime code hash."}) : undefined;
            const codeHash = chain.collection ? field(grid, "Approved runtime code hash", registered?.codeHash || "", false, false, {id: "nftCodeHash-" + chain.network, text: "Keccak-256 hash of the reviewed deployed implementation. Existing approval is reused for this contract. A hash fetched from an unreviewed contract is not an approval."}) : undefined;
            const cost = field(grid, "Maximum transaction cost (" + chain.currency + ")", WalletNFTUnitsToAmount(chain.network, saved?.maxCost || ""), false, false, {id: "nftCost-" + chain.network, text: "Per-transaction ceiling in " + chain.currency + ". The estimate button adds a fee margin and, where applicable, the recipient funding limit and acceptance-group fees. Review before saving; actual costs vary."});
            const topUp = field(grid, "Maximum recipient funding (" + chain.currency + ")", WalletNFTUnitsToAmount(chain.network, String(saved?.maxTopUp ?? 200000)), false, false, {id: "nftTopUp-" + chain.network, text: "Maximum balance top-up for recipient acceptance, in " + chain.currency + ". Zero disables funding."});
            const suggest = document.createElement("button");
            const icon = document.createElement("i");
            cost.inputMode = topUp.inputMode = "decimal";
            topUp.parentElement!.hidden = chain.collection || chain.network === "solana";
            suggest.type = "button";
            suggest.className = "btn btn-secondary";
            suggest.title = suggest.ariaLabel = "Suggest transaction cost limit";
            icon.className = "bi bi-calculator";
            icon.setAttribute("aria-hidden", "true");
            suggest.append(icon);
            body.append(suggest);
            const form = {network: chain.network, label: chain.label, controls, panel, include, sender, chainId, contract, codeHash, cost, topUp, registered: !!registered, secret, saveKey, keyStatus, readiness, keyManaged};
            forms.push(form);
            saveKey.addEventListener("click", () => saveCredential(form));
            secret.addEventListener("input", () => { secret.setCustomValidity(""); keyStatus.textContent = ""; });
            secret.addEventListener("keydown", event => { if (event.key === "Enter") { event.preventDefault(); void saveCredential(form); } });
            suggest.addEventListener("click", async () => {
                suggest.disabled = true;
                try { await suggestCost(form); } finally { suggest.disabled = false; }
            });
            sender.addEventListener("input", () => { address.textContent = sender.value || "Issuing address unavailable"; });
            grid.addEventListener("input", () => validateRegistration());
            include.addEventListener("change", () => { registrationGeneration++; updateControls(); });
        }
        DOM.operatorNetwork.value = registration.operatorNetwork;
        mintEstimates.clear();
        estimateGeneration++;
        DOM.enabled.disabled = DOM.refresh.disabled = false;
        DOM.status.textContent = response.config.enabled ? "Auto-Minting enabled" : "Auto-Minting paused";
        updateControls();
        if (DOM.queuePanel.classList.contains("show")) await queue();
    }
    async function mintEstimate(network: string, generation: number) {
        const [status, response] = await HttpGetJson("/settings/content/nft/estimate?network=" + encodeURIComponent(network));
        if (generation !== estimateGeneration) return;
        const usd = status === 200 && typeof response?.mintUSD === "number" && Number.isFinite(response.mintUSD) && response.mintUSD > 0 ? response.mintUSD : undefined;
        mintEstimates.set(network, {usd, loading: false, expires: Date.now() + 60000});
        updateDailyEstimate();
    }
    async function queue() {
        if (loading || !DOM.queuePanel.classList.contains("show") || !DOM.queuePanel.getClientRects().length) return;
        loading = true;
        DOM.refresh.disabled = true;
        DOM.queue.setAttribute("aria-busy", "true");
        if (!DOM.queue.hasChildNodes()) DOM.queue.textContent = "Loading...";
        try {
            const [status, response] = await HttpGetJson("/settings/content/nft/grants?offset=" + offset);
            if (status !== 200 || !response) { DOM.queue.textContent = "Queue unavailable. Try refreshing."; return; }
            DOM.queue.replaceChildren();
            for (const grant of response.grants) {
                const row = document.createElement("div");
                const recipient = document.createElement("span");
                const stage = document.createElement("span");
                const retry = document.createElement("button");
                const icon = document.createElement("i");
                row.className = "nftQueueRow";
                recipient.textContent = grant.config.network + " · " + grant.recipient;
                stage.textContent = grant.stage.replaceAll("_", " ") + (grant.reason ? ": " + grant.reason.replaceAll("_", " ") : "");
                retry.className = "btn btn-secondary";
                retry.type = "button";
                retry.title = "Retry delivery";
                retry.setAttribute("aria-label", "Retry delivery");
                icon.className = "bi bi-arrow-clockwise";
                retry.append(icon);
                retry.disabled = grant.stage === "delivered";
                retry.addEventListener("click", async () => {
                    retry.disabled = true;
                    const [code] = await HttpPostJson("/settings/content/nft/retry", {id: grant.id}, DOM.csrf.value);
                    DOM.status.textContent = code === 200 ? "Retry queued" : "Retry unavailable";
                    await queue();
                });
                row.append(recipient, stage, retry);
                const hash = grant.transaction?.hash || grant.lastTransactionHash;
                if (hash) {
                    const link = document.createElement("a");
                    link.href = WalletGetExplorerTxLink(hash, grant.config.network);
                    link.textContent = hash;
                    link.target = "_blank";
                    link.rel = "noopener noreferrer";
                    row.append(link);
                }
                DOM.queue.append(row);
            }
            if (!response.grants.length) DOM.queue.textContent = "No deliveries";
            DOM.previous.disabled = offset === 0;
            DOM.next.disabled = response.grants.length < 25;
            DOM.page.textContent = String(offset / 25 + 1);
            DOM.counts.textContent = Object.entries(response.counts || {}).map(([stage, count]) => stage.replaceAll("_", " ") + ": " + count).join(" · ");
            DOM.chains.querySelectorAll<HTMLElement>(".nftReadiness").forEach(label => { label.textContent = response.ready?.[label.dataset.network!] ? "Credentials ready" : "Credentials required"; });
        } finally {
            loading = false;
            DOM.refresh.disabled = false;
            DOM.queue.setAttribute("aria-busy", "false");
        }
    }

    async function save() {
        if (connectionBusy || registrationSaving || costEstimatesPending > 0) return;
        if (!DOM.enabled.checked) {
            registrationSaving = true;
            updateControls();
            try {
                const [status, response] = await HttpGetJson("/settings/content/nft");
                if (status !== 200 || !response) { DOM.status.textContent = "Unable to pause minting"; return; }
                const [saved, result] = await HttpPostJson("/settings/content/nft", {...response.config, enabled: false}, DOM.csrf.value);
                if (saved !== 200) { DOM.status.textContent = result?.status?.replaceAll("_", " ") || "Unable to pause minting"; return; }
                await load();
            } finally { registrationSaving = false; updateControls(); }
            return;
        }
        validateRegistration(true);
        const enabled = DOM.enabled.checked;
        const selected = forms.filter(form => form.include.checked);
        if (enabled && !selected.length) { DOM.status.textContent = "Select a network."; return; }
        if (!DOM.operatorAddress.checkValidity()) {
            window.bootstrap.Collapse.getOrCreateInstance(document.getElementById("collapseNFTRegistration")!, {toggle: false}).show();
            DOM.status.textContent = "Enter a valid operator wallet.";
            return;
        }
        for (const form of selected) {
            const invalid = [form.sender, form.chainId, form.contract, form.codeHash].find(input => input && !input.checkValidity());
            if (invalid) {
                window.bootstrap.Collapse.getOrCreateInstance(form.panel, {toggle: false}).show();
                DOM.status.textContent = "Complete " + form.label + " Advanced settings: " + invalid.validationMessage;
                return;
            }
        }
        if (DOM.limitEnabled.checked && !DOM.limit.reportValidity()) return;
        registrationSaving = true;
        updateControls();
        DOM.status.textContent = "Saving...";
        try {
            const chains = new Map((registration.chains || []).map(chain => [chain.network, chain]));
            for (const form of selected) chains.set(form.network, {
                ...chains.get(form.network), network: form.network, sender: form.sender.value.trim(), chainId: form.chainId?.value.trim() || "",
                contract: form.contract?.value.trim() || "", codeHash: form.codeHash?.value.trim() || "",
            } as ChainConfig);
            if (!registrationLocked) {
                const [status, response] = await HttpPostJson("/settings/content/nft/registration", {
                    operatorNetwork: DOM.operatorNetwork.value, operatorAddress: DOM.operatorAddress.value.trim(), chains: [...chains.values()],
                }, DOM.csrf.value);
                if (status !== 200) { DOM.status.textContent = response?.status?.replaceAll("_", " ") || "Unable to save wallets"; return; }
                if (response.operatorChanged) { window.location.reload(); return; }
            }
            const [status, response] = await HttpGetJson("/settings/content/nft");
            if (status !== 200 || !response) { DOM.status.textContent = "Unable to verify saved wallets"; return; }
            registration = response.registration;
            let review = false;
            for (const form of selected) {
                form.registered = true;
                if (!form.cost.value.trim()) {
                    await suggestCost(form);
                    review = true;
                }
            }
            if (review) { DOM.status.textContent = "Wallets saved. Review transaction cost limits under Advanced, then Save."; return; }
            const active = [];
            for (const form of selected) {
                const maxCost = WalletNFTAmountToUnits(form.network, form.cost.value.trim());
                const maxTopUp = form.contract || form.network === "solana" ? "0" : WalletNFTAmountToUnits(form.network, form.topUp.value.trim());
                if (maxCost === null || BigInt(maxCost) === 0n || maxTopUp === null || BigInt(maxTopUp) > 10000000n) {
                    window.bootstrap.Collapse.getOrCreateInstance(form.panel, {toggle: false}).show();
                    DOM.status.textContent = "Enter valid " + form.label + " cost limits.";
                    return;
                }
                active.push({...registration.chains.find(chain => chain.network === form.network), maxCost, maxTopUp: Number(maxTopUp)});
            }
            const [saved, result] = await HttpPostJson("/settings/content/nft", {enabled, dailyLimit: DOM.limitEnabled.checked ? Number(DOM.limit.value) : 0, chains: active}, DOM.csrf.value);
            if (saved !== 200) { DOM.status.textContent = result?.status?.replaceAll("_", " ") || "Unable to save settings"; return; }
            await load();
            DOM.status.textContent = "Saved";
        } finally { registrationSaving = false; updateControls(); }
    }
    async function saveCredential(form: ChainForm) {
        if (form.keyManaged || connectionBusy || registrationSaving || costEstimatesPending > 0 || !form.include.checked || !DOM.enabled.checked) return;
        const payload = {network: form.network, secret: form.secret.value.trim()};
        if (!payload.secret || payload.secret.length > 1024) {
            form.secret.setCustomValidity("Enter the issuing wallet's signing credential.");
            form.secret.reportValidity();
            return;
        }
        form.secret.value = "";
        registrationSaving = true;
        updateControls();
        form.keyStatus.textContent = "Saving...";
        try {
            const [status, response] = await HttpPostJson("/settings/content/nft/credentials", payload, DOM.csrf.value);
            if (status !== 200 || !response || !WalletValidateNFTField(form.network, "address", response.sender)) {
                form.keyStatus.textContent = response?.status?.replaceAll("_", " ") || "Unable to save key";
                return;
            }
            form.sender.value = response.sender;
            form.sender.dispatchEvent(new Event("input", {bubbles: true}));
            form.readiness.textContent = "Credentials ready";
            form.secret.placeholder = "Enter a replacement";
            form.keyStatus.textContent = "Saved in OS secret storage";
        } finally { payload.secret = ""; registrationSaving = false; updateControls(); }
    }
    async function saveOperator() {
        if (registrationLocked || connectionBusy || registrationSaving || costEstimatesPending > 0) return;
        validateField(DOM.operatorAddress, DOM.operatorNetwork.value, "address", true);
        if (!DOM.registrationForm.reportValidity()) return;
        const updated = {...registration, operatorNetwork: DOM.operatorNetwork.value, operatorAddress: DOM.operatorAddress.value.trim()};
        registrationSaving = true;
        registrationGeneration++;
        updateControls();
        DOM.operatorStatus.textContent = "Saving...";
        try {
            const [status, response] = await HttpPostJson("/settings/content/nft/registration", updated, DOM.csrf.value);
            if (status !== 200 || !response) {
                DOM.operatorStatus.textContent = response?.status?.replaceAll("_", " ") || "Unable to save operator";
                return;
            }
            if (response.operatorChanged) { window.location.reload(); return; }
            registration = updated;
            DOM.operatorAddress.value = updated.operatorAddress;
            operatorDrafts.set(updated.operatorNetwork, updated.operatorAddress);
            DOM.operatorStatus.textContent = "Operator saved";
        } finally { registrationSaving = false; updateControls(); }
    }
    async function suggestCost(form: ChainForm) {
        const generation = registrationGeneration;
        const value = form.cost.value;
        const fields = () => JSON.stringify([form.sender.value, form.chainId?.value, form.contract?.value, form.codeHash?.value, form.topUp.value]);
        const snapshot = fields();
        costEstimatesPending++;
        updateAddressControls();
        try {
            const [status, response] = await HttpGetJson("/settings/content/nft/estimate?network=" + encodeURIComponent(form.network));
            if (generation !== registrationGeneration || value !== form.cost.value || snapshot !== fields() || !form.cost.isConnected) return;
            const chain = WalletGetNFTNetworks().find(chain => chain.network === form.network)!;
            const estimate = response?.mintNative;
            if (status !== 200 || typeof estimate !== "number" || !Number.isFinite(estimate) || estimate <= 0 || estimate > 1000000) {
                DOM.status.textContent = "Estimate unavailable. Save the wallet and choose an NFT, or enter a cost limit.";
                return;
            }
            const suggested = WalletNFTSuggestedCost(form.network, estimate, form.topUp.value.trim());
            if (suggested === null) { DOM.status.textContent = "Enter valid recipient funding before estimating."; return; }
            form.cost.value = suggested;
            window.bootstrap.Collapse.getOrCreateInstance(form.panel, {toggle: false}).show();
            DOM.status.textContent = "Review the suggested " + chain.currency + " limit before saving.";
        } finally { costEstimatesPending--; updateAddressControls(); }
    }
    function updateAddressControls() {
        const busy = connectionBusy || registrationSaving || costEstimatesPending > 0;
        DOM.operatorNetwork.disabled = DOM.operatorAddress.disabled = registrationLocked || busy;
        DOM.saveOperator.disabled = registrationLocked || busy;
        DOM.save.disabled = busy;
        for (const form of forms) {
            form.secret.disabled = form.saveKey.disabled = form.keyManaged || busy || !form.include.checked || !DOM.enabled.checked;
        }
        for (const connection of addressConnections) {
            const label = WalletGetNFTNetworks().find(chain => chain.network === connection.network())?.label || "wallet";
            const title = "Connect " + label + " " + connection.role;
            connection.button.title = title;
            connection.button.setAttribute("aria-label", title);
            connection.button.disabled = registrationLocked || busy || connection.input.disabled || connection.input.readOnly;
        }
    }
    function updateControls() {
        DOM.autoMintControls.hidden = !DOM.enabled.checked;
        DOM.enabled.setAttribute("aria-expanded", String(DOM.enabled.checked));
        DOM.enabled.disabled = registrationSaving;
        DOM.dailyLimitControls.hidden = !DOM.limitEnabled.checked;
        DOM.limitEnabled.setAttribute("aria-expanded", String(DOM.limitEnabled.checked));
        DOM.limitEnabled.disabled = registrationSaving;
        DOM.limit.disabled = !DOM.limitEnabled.checked || registrationSaving;
        for (const form of forms) {
            form.controls.hidden = !form.include.checked;
            if (!form.include.checked || !DOM.enabled.checked) form.secret.value = "";
            form.include.disabled = registrationSaving || (registrationLocked && !form.registered);
            for (const input of [form.sender, form.chainId, form.contract, form.codeHash]) if (input) input.disabled = registrationLocked || registrationSaving || !form.include.checked;
            form.cost.disabled = form.topUp.disabled = registrationSaving || !form.include.checked;
        }
        updateAddressControls();
        validateRegistration();
        updateDailyEstimate();
    }
    function updateDailyEstimate() {
        const active = forms.filter(form => form.include.checked);
        const count = DOM.limit.valueAsNumber;
        const explanation = "Estimated minting fees and gas at current prices, including the minter's fee safety margins. Assumes the entire daily limit uses the most expensive enabled chain. Excludes NFT delivery, recipient funding and locked balances. Not a spending cap; actual costs vary. Refreshes once per minute while visible.";
        DOM.limitLabel.title = explanation;
        DOM.limitLabel.setAttribute("aria-description", explanation);
        DOM.limitLabel.textContent = "Mints Per Day (USD estimate unavailable)";
        if (!DOM.enabled.checked || !DOM.limitEnabled.checked || !DOM.dailyLimitControls.getClientRects().length || !DOM.limit.validity.valid || !Number.isSafeInteger(count) || count < 1 || !active.length) return;
        for (const form of active) {
            const network = form.network;
            const estimate = mintEstimates.get(network);
            if (!estimate || estimate.expires <= Date.now()) {
                mintEstimates.set(network, {loading: true, expires: Infinity});
                void mintEstimate(network, estimateGeneration);
            }
        }
        const estimates = active.map(form => mintEstimates.get(form.network)!);
        if (estimates.some(estimate => estimate.loading)) {
            DOM.limitLabel.textContent = "Mints Per Day (estimating USD...)";
            return;
        }
        if (estimates.some(estimate => estimate.usd === undefined)) return;
        const daily = count * Math.max(...estimates.map(estimate => estimate.usd!));
        if (!Number.isFinite(daily) || daily > Number.MAX_SAFE_INTEGER) return;
        const dollars = daily < 0.01 ? "<$0.01" : new Intl.NumberFormat("en-US", {style: "currency", currency: "USD"}).format(daily);
        DOM.limitLabel.textContent = "Mints Per Day (~" + dollars + " USD)";
    }

    function updateRegistrationNetwork() {
        registrationGeneration++;
        DOM.operatorStatus.textContent = "";
        operatorDrafts.set(operatorDraftNetwork, DOM.operatorAddress.value);
        operatorDraftNetwork = DOM.operatorNetwork.value;
        DOM.operatorAddress.value = operatorDrafts.get(operatorDraftNetwork) || "";
        validateRegistration();
        updateAddressControls();
    }
    function validateField(input: HTMLInputElement, network: string, kind: "address" | "codeHash" | "genesis", submitted: boolean) {
        const value = input.value.trim();
        const valid = WalletValidateNFTField(network, kind, value);
        const message = kind === "address" ? "Enter a nonzero wallet or contract address with a valid checksum for the selected network." : kind === "codeHash" ? "Enter a nonzero 32-byte hash: 0x followed by 64 hexadecimal characters." : "Enter a nonzero 32-byte genesis hash in canonical padded base64.";
        const invalid = !input.disabled && !valid && (value.length > 0 || submitted);
        input.setCustomValidity(input.disabled || valid ? "" : message);
        input.classList.toggle("is-valid", !input.disabled && value.length > 0 && valid);
        input.classList.toggle("is-invalid", invalid);
        input.setAttribute("aria-invalid", String(invalid));
        input.title = value.length > 0 && valid ? "Valid format. Network and contract checks are performed when saving." : invalid ? message : "";
    }

    function validateRegistration(submitted = false) {
        validateField(DOM.operatorAddress, DOM.operatorNetwork.value, "address", submitted);
        for (const form of forms) {
            validateField(form.sender, form.network, "address", submitted);
            if (form.contract) validateField(form.contract, form.network, "address", submitted);
            if (form.codeHash) validateField(form.codeHash, form.network, "codeHash", submitted);
            if (form.chainId) {
                if (form.chainId.value.trim()) validateField(form.chainId, form.network, "genesis", submitted);
                else { form.chainId.setCustomValidity(""); form.chainId.classList.remove("is-valid", "is-invalid"); form.chainId.setAttribute("aria-invalid", "false"); }
            }
        }
    }
    DOM.operatorNetwork.previousElementSibling!.append(helpButton("Operator network", "Defaults to the server owner's login network. Changing it changes who can manage NFT settings."));
    DOM.operatorAddress.previousElementSibling!.append(helpButton("Operator wallet address", "Defaults to the server owner. This public address controls settings, not transaction signing. Changing it requires login with the new operator."));
    addressInput(DOM.operatorAddress, () => DOM.operatorNetwork.value, "operator wallet");
    updateAddressControls();
    DOM.enabled.addEventListener("change", updateControls);
    DOM.operatorNetwork.addEventListener("change", updateRegistrationNetwork);
    DOM.operatorAddress.addEventListener("input", () => { DOM.operatorStatus.textContent = ""; validateRegistration(); });
    DOM.limitEnabled.addEventListener("change", updateControls);
    DOM.limit.addEventListener("input", updateDailyEstimate);
    DOM.root.addEventListener("shown.bs.collapse", updateDailyEstimate);
    window.setInterval(updateDailyEstimate, 60000);
    DOM.refresh.addEventListener("click", queue);
    DOM.queuePanel.addEventListener("shown.bs.collapse", event => { if (event.target === DOM.queuePanel) void queue(); });
    DOM.previous.addEventListener("click", () => { if (!loading) { offset = Math.max(0, offset - 25); void queue(); } });
    DOM.next.addEventListener("click", () => { if (!loading) { offset += 25; void queue(); } });
    DOM.registrationHelp.addEventListener("click", () => ShowDialogModal("The server owner is the default operator. Change the network and address only to transfer control of NFT settings. Install signing keys through deployment, or save them in OS secret storage under each network's Advanced settings."));
    window.addEventListener("pagehide", () => { for (const form of forms) form.secret.value = ""; });
    DOM.form.noValidate = true;
    DOM.form.addEventListener("submit", event => { event.preventDefault(); void save(); });
    DOM.registrationForm.noValidate = true;
    DOM.registrationForm.addEventListener("submit", event => { event.preventDefault(); void saveOperator(); });
    void load();
}
