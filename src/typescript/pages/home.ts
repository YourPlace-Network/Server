window.bootstrap = require("bootstrap/dist/js/bootstrap.bundle");
import "../../scss/pages/home.scss";
import "../components/scrollTop";
import "../../scss/components/scrollTop.scss";
import "../components/addPost";
import "../components/menu";
import {CreatePostCard} from "../components/postCard";
import {CreateProfileCard, FetchAndUpdateProfileCard} from "../components/profileCard";
import {HttpGetJson} from "../util/network";
import {IsValidAlgoAddress, IsValidAlgoTxId, IsValidBlockchain, XSSSanitizeUrl} from "../util/security";
import {WalletGetAvatar, WalletGetCachedAvatar, WalletGetCachedName, WalletGetDescription, WalletGetName, GetAddress, GetChain, IsValidAddress} from "../util/blockchain/wallet";
import {baseGetEnsAddress} from "../util/blockchain/base";
import {algoGetNfdAddress} from "../util/blockchain/algorand";
import {ethereumGetEnsAddress} from "../util/blockchain/ethereum";
import {ApplyIpfsImageLoadPolicy, CIDToSubdomainURL, getIpfsAvatarUrl} from "../util/ipfs";
import {getBlockchainIconPath} from "../util/domFactory";
import {ShowNotifications} from "../util/notifications";
import {CreateXcomCard} from "../components/xcomOEmbedCard";

(function initialize() {
    if (document.readyState === "loading") {document.addEventListener("DOMContentLoaded", main);} else {main();}

    function main() {
        let DOM = {
            discoverFollowersRow: document.getElementById("discoverFollowersRow")! as HTMLDivElement,
            discoverPostsRow: document.getElementById("discoverPostsRow")! as HTMLDivElement,
            discoverRandomRefreshBtn: document.getElementById("discoverRandomRefreshBtn")! as HTMLButtonElement,
            discoverRandomRow: document.getElementById("discoverRandomRow")! as HTMLDivElement,
            discoverStatus: document.getElementById("discoverStatus")!,
            feedRefreshBtn: document.getElementById("feedRefreshBtn")! as HTMLButtonElement,
            feedStatus: document.getElementById("feedStatus")!,
            followersFeedDiv: document.getElementById("followersFeedDiv")!,
            followersFeedSection: document.getElementById("followersFeedSection")!,
            homeContent: document.getElementById("homeContent")!,
            htmlMenu: document.getElementById("htmlMenu")!,
            isCookieAuthenticated: document.getElementById("isCookieAuthenticated")! as HTMLInputElement,
            logoDiv: document.getElementById("logoDiv")!,
            newPostsBtn: document.getElementById("newPostsBtn")! as HTMLButtonElement,
            randomTab: document.getElementById("randomTab")!,
            resultsDiv: document.getElementById("resultsDiv")!,
            searchClearBtn: document.getElementById("searchClearBtn")! as HTMLButtonElement,
            searchDiv: document.getElementById("searchDiv")!,
            searchInput: document.getElementById("searchInput")! as HTMLInputElement,
            topicList: document.getElementById("topicList")!,
            trendingTopicsDiv: document.getElementById("trendingTopicsDiv")!,
        };
        const authenticated = DOM.isCookieAuthenticated.value === "true";
        const FEED_PAGE_SIZE = 5;
        const SEARCH_POSTS_PAGE_SIZE = 25;
        const SEARCH_PROFILES_VISIBLE = 5;
        let feedOffset = 0;
        let feedLoading = false;
        let feedHasMore = true;
        let feedObserver: IntersectionObserver | null = null;
        let searchGeneration = 0;
        let searchPostsObserver: IntersectionObserver | null = null;
        let searchTimer: number;
        let searchPostsOffset = 0;
        let searchPostsHasMore = false;
        let searchPostsLoading = false;
        let currentSearchQuery = "";
        const loadedTxHashes = new Set<string>();

        async function loadXcomTimeline(): Promise<any[]> {
            try {
                let resp = await HttpGetJson("/services/xcom/timeline");
                if (resp[0] === 200 && Array.isArray(resp[1]?.posts)) {
                    const seen = new Set<string>();
                    return resp[1].posts.filter((post: any) => {
                        if (!post || typeof post.text !== "string" || !/^[a-zA-Z0-9_]+$/.test(post.username) ||
                            !/^\d+$/.test(post.id) || seen.has(post.id)) return false;
                        seen.add(post.id);
                        return true;
                    });
                }
            } catch (error) {
                console.error("Error loading X.com timeline:", error);
            }
            return [];
        }
        async function loadFeed(mode: "initial" | "more" | "check") {
            if (feedLoading || (mode === "more" && !feedHasMore)) return;
            const initial = mode === "initial";
            const offset = mode === "more" ? feedOffset : 0;
            const limit = mode === "check" ? 1 : FEED_PAGE_SIZE;
            let url = `/discover/posts?limit=${initial ? 25 : limit}&offset=${offset}`;
            if (authenticated) {
                const address = GetAddress();
                const chain = GetChain();
                if (!address || !chain || !IsValidBlockchain(chain) || !IsValidAddress(address, chain)) {
                    DOM.feedStatus.textContent = "Connect your wallet to see posts from people you follow.";
                    return;
                }
                url = `/feed/${chain}/${encodeURIComponent(address)}?limit=${limit + 1}&offset=${offset}`;
            }
            feedLoading = true;
            DOM.feedRefreshBtn.disabled = true;
            DOM.newPostsBtn.disabled = true;
            try {
                const [feedResp, xcomPosts] = await Promise.all([
                    HttpGetJson(url),
                    authenticated && initial ? loadXcomTimeline() : Promise.resolve([])
                ]);
                if (feedResp[0] !== 200 || !feedResp[1] || !("posts" in feedResp[1])) throw new Error("Feed unavailable");
                const results: any[] = feedResp[1].posts ?? [];
                if (!Array.isArray(results)) throw new Error("Invalid feed");
                if (mode === "check") {
                    const newest = results[0];
                    DOM.newPostsBtn.hidden = !newest || loadedTxHashes.has(newest.blockchain + ":" + newest.txHash);
                    return;
                }
                if (!authenticated && initial) showTopics(results);
                const page = results.slice(0, limit);
                const posts = page.filter(post => isValidProfile(post) && typeof post.payload === "string" &&
                    typeof post.txHash === "string" && Number.isFinite(post.timestamp) &&
                    (initial || !loadedTxHashes.has(post.blockchain + ":" + post.txHash)));
                interface FeedItem {
                    type: "native" | "xcom";
                    timestamp: number;
                    data: any;
                }
                let feedItems: FeedItem[] = posts.map(post => ({
                    type: "native" as const,
                    timestamp: post.timestamp * 1000,
                    data: post
                }));
                if (initial && xcomPosts.length > 0) {
                    for (const xpost of xcomPosts) {
                        feedItems.push({
                            type: "xcom",
                            timestamp: new Date(xpost.created_at).getTime(),
                            data: xpost
                        });
                    }
                    feedItems.sort((a, b) => b.timestamp - a.timestamp);
                }
                const pendingCards: HTMLDivElement[] = [];
                for (const item of feedItems) {
                    if (item.type === "native") {
                        item.data.author = WalletGetCachedName(item.data.blockchain, item.data.address) || "Loading…";
                        item.data.avatarSrc = "/static/image/avatar.svg";
                        let postDiv = await CreatePostCard(item.data);
                        pendingCards.push(postDiv);
                    } else {
                        const createdAt = new Date(item.data.created_at);
                        const postDiv = await CreateXcomCard({
                            date: createdAt.toLocaleDateString(undefined, {month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true}),
                            postUrl: `https://x.com/${item.data.username}/status/${item.data.id}`,
                            text: item.data.text,
                            username: item.data.username,
                        });
                        pendingCards.push(postDiv);
                    }
                }
                if (initial) {
                    DOM.followersFeedDiv.replaceChildren();
                    loadedTxHashes.clear();
                    DOM.newPostsBtn.hidden = true;
                }
                DOM.followersFeedDiv.append(...pendingCards);
                posts.forEach(post => loadedTxHashes.add(post.blockchain + ":" + post.txHash));
                feedOffset = offset + page.length;
                feedHasMore = results.length > limit || feedResp[1].hasMore === true;
                DOM.feedStatus.textContent = DOM.followersFeedDiv.childElementCount ? "" :
                    authenticated ? "Your feed is quiet. Follow someone in Discover people to get started." : "No public posts yet. Be the first to share one.";
                if (!DOM.followersFeedDiv.childElementCount) {
                    const icon = document.createElement("i");
                    icon.className = "bi bi-inbox";
                    icon.setAttribute("aria-hidden", "true");
                    DOM.feedStatus.prepend(icon);
                }
                setupFeedObserver();
                void hydrateCards(pendingCards, posts);
            } catch (error) {
                if (mode !== "check") DOM.feedStatus.textContent = "Couldn’t load posts. Refresh to try again.";
                console.error("Error loading feed:", error);
            } finally {
                feedLoading = false;
                DOM.feedRefreshBtn.disabled = false;
                DOM.newPostsBtn.disabled = false;
            }
        }
        function isValidProfile(profile: any): boolean {
            return profile && IsValidBlockchain(profile.blockchain) && typeof profile.address === "string" &&
                IsValidAddress(profile.address, profile.blockchain);
        }
        async function loadDiscoverProfiles(shuffle = false) {
            DOM.discoverRandomRefreshBtn.disabled = true;
            DOM.discoverStatus.textContent = "";
            try {
                const [status, data] = await HttpGetJson(shuffle ? "/discover/random" : "/discover");
                if (status !== 200 || !data) throw new Error("Discovery unavailable");
                await populateDiscoverRow(DOM.discoverRandomRow, data.random);
                if (!shuffle) {
                    await populateDiscoverRow(DOM.discoverFollowersRow, data.byFollowers);
                    await populateDiscoverRow(DOM.discoverPostsRow, data.byPosts);
                }
            } catch (error) {
                DOM.discoverRandomRow.querySelectorAll(".skeletonCard").forEach(card => card.remove());
                DOM.discoverStatus.textContent = "Couldn’t load profiles. Shuffle to try again.";
            } finally {
                DOM.discoverRandomRefreshBtn.disabled = false;
            }
        }
        async function createHomeProfile(profile: any) {
            const card = await CreateProfileCard(profile);
            const icon = getBlockchainIconPath(profile.blockchain);
            if (icon) {
                const badge = document.createElement("img");
                badge.className = "profileChain";
                badge.src = icon;
                badge.alt = profile.blockchain;
                badge.title = profile.blockchain;
                card.querySelector(".profileCardAvatar")?.appendChild(badge);
            }
            return card;
        }
        async function populateDiscoverRow(row: HTMLElement, profiles: any[]) {
            const cards = [];
            for (const profile of Array.isArray(profiles) ? profiles.slice(0, 5) : []) {
                if (!isValidProfile(profile)) continue;
                profile.name = WalletGetCachedName(profile.blockchain, profile.address) || "Loading…";
                profile.avatarSrc = WalletGetCachedAvatar(profile.blockchain, profile.address) || "/static/image/avatar.svg";
                profile.description = "";
                const card = await createHomeProfile(profile);
                cards.push(card);
                void FetchAndUpdateProfileCard(card, profile.blockchain, profile.address);
            }
            row.replaceChildren(...cards);
            if (!cards.length) row.textContent = "No profiles here yet.";
            row.scrollLeft = 0;
        }
        function showTopics(posts: any[]) {
            const counts = new Map<string, number>();
            for (const post of posts.slice(0, 25)) {
                if (typeof post?.payload !== "string") continue;
                const text: string = post.payload.slice(0, 16384).replace(/<[^<>]*>/g, " ");
                const tags = text.match(/(?<!\S)#[\p{L}\p{N}_]{2,32}(?![\p{L}\p{N}_])/gu) || [];
                for (const tag of new Set(tags)) counts.set(tag, (counts.get(tag) || 0) + 1);
            }
            DOM.topicList.replaceChildren();
            for (const [tag] of [...counts].sort((a, b) => b[1] - a[1]).slice(0, 6)) {
                const button = document.createElement("button");
                button.type = "button";
                button.textContent = tag;
                button.addEventListener("click", () => {
                    DOM.searchInput.value = tag;
                    DOM.searchInput.focus();
                    startSearch();
                });
                DOM.topicList.appendChild(button);
            }
            DOM.trendingTopicsDiv.hidden = !DOM.topicList.childElementCount;
        }
        function updateCardAvatar(element: HTMLImageElement, avatarStr: string | null) {
            const defaultPath = "/static/image/avatar.svg";
            if (avatarStr) {
                let avatarSrc = avatarStr;
                if (avatarSrc.startsWith("ipfs://")) {
                    avatarSrc = CIDToSubdomainURL(avatarSrc) || defaultPath;
                }
                const avatarUrl = XSSSanitizeUrl(avatarSrc);
                element.onerror = () => {
                    element.src = defaultPath;
                    element.onerror = null;
                };
                ApplyIpfsImageLoadPolicy(element, avatarUrl);
                element.src = avatarUrl;
            } else {
                element.src = defaultPath;
            }
        }
        async function hydrateCards(cards: HTMLElement[], results: any[]) {
            const profileCardMap = new Map<string, HTMLElement[]>();
            const postCardMap = new Map<string, HTMLElement[]>();
            for (const card of cards) {
                const profileAddr = card.querySelector('.profileCardAddressInput') as HTMLInputElement;
                const profileChain = card.querySelector('.profileCardBlockchain') as HTMLInputElement;
                if (profileAddr && profileChain) {
                    const key = profileChain.value + profileAddr.value;
                    if (!profileCardMap.has(key)) profileCardMap.set(key, []);
                    profileCardMap.get(key)!.push(card);
                }
                const postAddr = card.querySelector('.postCardAddress') as HTMLInputElement;
                const postChain = card.querySelector('.postCardBlockchain') as HTMLInputElement;
                if (postAddr && postChain) {
                    const key = postChain.value + postAddr.value;
                    if (!postCardMap.has(key)) postCardMap.set(key, []);
                    postCardMap.get(key)!.push(card);
                }
            }
            const uniqueKeys = new Set<string>();
            const uniqueAuthors: {blockchain: string, address: string, isProfile: boolean}[] = [];
            for (const result of results) {
                const key = result.blockchain + result.address;
                if (!uniqueKeys.has(key)) {
                    uniqueKeys.add(key);
                    uniqueAuthors.push({blockchain: result.blockchain, address: result.address, isProfile: result.resultType === "profile"});
                }
            }
            const profilePromises = uniqueAuthors.map(async (author) => {
                const key = author.blockchain + author.address;
                const [name, ipfsAvatar, description] = await Promise.all([
                    WalletGetName(author.blockchain, author.address),
                    getIpfsAvatarUrl(author.blockchain, author.address),
                    author.isProfile ? WalletGetDescription(author.blockchain, author.address) : Promise.resolve(null)
                ]);
                let avatarStr = ipfsAvatar;
                if (!avatarStr || avatarStr === "") {
                    avatarStr = await WalletGetAvatar(author.blockchain, author.address);
                }
                const pCards = profileCardMap.get(key);
                if (pCards) {
                    for (const card of pCards) {
                        const nameDiv = card.querySelector('.profileCardName') as HTMLDivElement;
                        const avatarImg = card.querySelector('img.profileCardAvatar') as HTMLImageElement;
                        const descriptionDiv = card.querySelector('.profileCardDescription') as HTMLDivElement;
                        if (nameDiv) nameDiv.textContent = name || "Anonymous";
                        if (avatarImg) updateCardAvatar(avatarImg, avatarStr);
                        if (descriptionDiv) descriptionDiv.textContent = description || "";
                    }
                }
                const ptCards = postCardMap.get(key);
                if (ptCards) {
                    for (const card of ptCards) {
                        const authorEl = card.querySelector('.postCardAuthor') as HTMLElement;
                        const avatarEl = card.querySelector('img.postCardAvatar') as HTMLImageElement;
                        if (authorEl) authorEl.textContent = name || "Anonymous";
                        if (avatarEl) updateCardAvatar(avatarEl, avatarStr);
                    }
                }
            });
            await Promise.all(profilePromises);
        }
        async function handleSearch(generation: number) {
            DOM.resultsDiv.replaceChildren();
            const query = currentSearchQuery;
            const algoQuery = query.trim();
            let spinnerDiv = document.createElement("div");
            spinnerDiv.className = "search-spinner-container";
            let spinner = document.createElement("div");
            spinner.classList.add("spinner-border", "text-primary");
            spinner.setAttribute("role", "status");
            let hiddenText = document.createElement("span");
            hiddenText.className = "visually-hidden";
            hiddenText.textContent = "Searching...";
            spinner.appendChild(hiddenText);
            spinnerDiv.appendChild(spinner);
            let visibleText = document.createElement("span");
            visibleText.className = "search-spinner-text";
            visibleText.textContent = "Searching...";
            spinnerDiv.appendChild(visibleText);
            DOM.resultsDiv.appendChild(spinnerDiv);
            let algoTxIdPostPromise: Promise<[number, any]> | null = null;
            if (IsValidAlgoTxId(algoQuery)) {
                algoTxIdPostPromise = HttpGetJson("/post/data/algorand/" + algoQuery);
            }
            const [resp, algoTxIdResp] = await Promise.all([
                HttpGetJson(`/s?q=${encodeURIComponent(query)}&limit=${SEARCH_POSTS_PAGE_SIZE + 1}&offset=0`),
                algoTxIdPostPromise
            ]);
            if (generation !== searchGeneration) return;
            DOM.resultsDiv.replaceChildren();
            let profiles: any[] = [];
            let posts: any[] = [];
            searchPostsHasMore = false;
            if (resp[0] === 200 && resp[1]) {
                profiles = Array.isArray(resp[1].profiles) ? resp[1].profiles : [];
                posts = Array.isArray(resp[1].posts) ? resp[1].posts : [];
                searchPostsHasMore = resp[1].hasMorePosts || false;
            } else if (resp[0] !== 200) {
                console.error("Search failed with status:", resp[0], "Response:", resp[1]);
            }
            if (algoTxIdResp && algoTxIdResp[0] === 200 && algoTxIdResp[1] && algoTxIdResp[1].post) {
                let post = algoTxIdResp[1].post;
                post.resultType = "post";
                posts.unshift(post);
            }
            if (IsValidAlgoAddress(algoQuery)) {
                profiles.unshift({resultType: "profile", blockchain: "algorand", address: algoQuery});
            }
            if (profiles.length === 0 && !query.startsWith("#")) {
                let lowerQuery = query.toLowerCase().trim();
                let ensQuery = "";
                let ethEnsQuery = "";
                let nfdQuery = "";
                if (lowerQuery.endsWith(".base.eth")) {
                    ensQuery = lowerQuery;
                } else if (lowerQuery.endsWith(".eth")) {
                    ethEnsQuery = lowerQuery;
                } else if (lowerQuery.endsWith(".algo")) {
                    nfdQuery = lowerQuery;
                } else if (!lowerQuery.includes(".")) {
                    ensQuery = lowerQuery + ".base.eth";
                    ethEnsQuery = lowerQuery + ".eth";
                    nfdQuery = lowerQuery + ".algo";
                }
                const [ensAddress, ethEnsAddress, nfdAddress] = await Promise.all([
                    ensQuery !== "" ? baseGetEnsAddress(ensQuery) : Promise.resolve(""),
                    ethEnsQuery !== "" ? ethereumGetEnsAddress(ethEnsQuery) : Promise.resolve(""),
                    nfdQuery !== "" ? algoGetNfdAddress(nfdQuery) : Promise.resolve("")
                ]);
                if (nfdAddress && nfdAddress !== "") {
                    profiles.unshift({resultType: "profile", blockchain: "algorand", address: nfdAddress});
                }
                if (ethEnsAddress && ethEnsAddress !== "") {
                    profiles.unshift({resultType: "profile", blockchain: "ethereum", address: ethEnsAddress});
                }
                if (ensAddress && ensAddress !== "") {
                    profiles.unshift({resultType: "profile", blockchain: "base", address: ensAddress});
                }
            }
            if (generation !== searchGeneration) return;
            const seenProfiles = new Set<string>();
            profiles = profiles.filter(p => {
                if (!isValidProfile(p)) return false;
                const key = p.blockchain + p.address;
                if (seenProfiles.has(key)) return false;
                seenProfiles.add(key);
                return true;
            });
            if (profiles.length === 0 && posts.length === 0) {
                let noResultsDiv = document.createElement("div");
                noResultsDiv.className = "no-results-dropdown";
                noResultsDiv.textContent = resp[0] === 200 ? "No matches. Try a different name, address or keyword." : "Search is unavailable. Press Enter to retry.";
                const icon = document.createElement("i");
                icon.className = "bi bi-search";
                icon.setAttribute("aria-hidden", "true");
                noResultsDiv.prepend(icon);
                DOM.resultsDiv.appendChild(noResultsDiv);
                return;
            }
            const allCards: HTMLElement[] = [];
            const allResults: any[] = [];
            if (profiles.length > 0) {
                let profilesLabel = document.createElement("div");
                profilesLabel.className = "searchSectionLabel";
                profilesLabel.textContent = "Profiles";
                DOM.resultsDiv.appendChild(profilesLabel);
                let searchProfilesDiv = document.createElement("div");
                searchProfilesDiv.id = "searchProfilesDiv";
                DOM.resultsDiv.appendChild(searchProfilesDiv);
                for (let i = 0; i < profiles.length; i++) {
                    profiles[i].resultType = "profile";
                    profiles[i].name = WalletGetCachedName(profiles[i].blockchain, profiles[i].address) || "Loading...";
                    profiles[i].avatarSrc = WalletGetCachedAvatar(profiles[i].blockchain, profiles[i].address) || "/static/image/avatar.svg";
                    let profileDiv = await createHomeProfile(profiles[i]);
                    if (generation !== searchGeneration) return;
                    if (i >= SEARCH_PROFILES_VISIBLE) {
                        profileDiv.classList.add("searchProfileHidden");
                    }
                    allCards.push(profileDiv);
                    allResults.push(profiles[i]);
                    searchProfilesDiv.appendChild(profileDiv);
                }
                if (profiles.length > SEARCH_PROFILES_VISIBLE) {
                    let loadMoreBtn = document.createElement("button");
                    loadMoreBtn.className = "loadMoreBtn";
                    loadMoreBtn.textContent = `Show ${profiles.length - SEARCH_PROFILES_VISIBLE} more profiles`;
                    loadMoreBtn.addEventListener("click", () => {
                        const hidden = searchProfilesDiv.querySelectorAll(".searchProfileHidden");
                        hidden.forEach(el => {
                            el.classList.remove("searchProfileHidden");
                        });
                        loadMoreBtn.remove();
                    });
                    searchProfilesDiv.appendChild(loadMoreBtn);
                }
            }
            if (posts.length > 0 || searchPostsHasMore) {
                let postsLabel = document.createElement("div");
                postsLabel.className = "searchSectionLabel";
                postsLabel.textContent = "Posts";
                DOM.resultsDiv.appendChild(postsLabel);
                let searchPostsDiv = document.createElement("div");
                searchPostsDiv.id = "searchPostsDiv";
                DOM.resultsDiv.appendChild(searchPostsDiv);
                for (let i = 0; i < posts.length; i++) {
                    posts[i].author = "Loading...";
                    posts[i].avatarSrc = "/static/image/avatar.svg";
                    let postDiv = await CreatePostCard(posts[i]);
                    if (generation !== searchGeneration) return;
                    allCards.push(postDiv);
                    allResults.push(posts[i]);
                    searchPostsDiv.appendChild(postDiv);
                }
                searchPostsOffset = posts.length;
                if (searchPostsHasMore) {
                    setupSearchPostsObserver(searchPostsDiv);
                }
            }
            await hydrateCards(allCards, allResults);
        }
        async function loadMoreSearchPosts() {
            if (searchPostsLoading || !searchPostsHasMore) return;
            const generation = searchGeneration;
            searchPostsLoading = true;
            try {
                let searchPostsDiv = document.getElementById("searchPostsDiv");
                if (!searchPostsDiv) return;
                const resp = await HttpGetJson(`/s?q=${encodeURIComponent(currentSearchQuery)}&limit=${SEARCH_POSTS_PAGE_SIZE + 1}&offset=${searchPostsOffset}`);
                if (generation !== searchGeneration || resp[0] !== 200 || !resp[1]) return;
                let posts: any[] = Array.isArray(resp[1].posts) ? resp[1].posts : [];
                searchPostsHasMore = resp[1].hasMorePosts || false;
                const newCards: HTMLElement[] = [];
                for (let i = 0; i < posts.length; i++) {
                    posts[i].author = "Loading...";
                    posts[i].avatarSrc = "/static/image/avatar.svg";
                    let postDiv = await CreatePostCard(posts[i]);
                    if (generation !== searchGeneration) return;
                    newCards.push(postDiv);
                    searchPostsDiv.appendChild(postDiv);
                }
                searchPostsOffset += posts.length;
                if (searchPostsHasMore) {
                    setupSearchPostsObserver(searchPostsDiv);
                }
                await hydrateCards(newCards, posts);
            } catch (error) {
                console.error("Error loading more search posts:", error);
            } finally {
                if (generation === searchGeneration) searchPostsLoading = false;
            }
        }
        function setupSearchPostsObserver(searchPostsDiv: HTMLElement) {
            if (searchPostsObserver) {
                searchPostsObserver.disconnect();
            }
            searchPostsObserver = new IntersectionObserver((entries) => {
                for (const entry of entries) {
                    if (entry.isIntersecting && searchPostsHasMore && !searchPostsLoading) {
                        loadMoreSearchPosts().then();
                    }
                }
            }, {rootMargin: "100px"});
            const lastPost = searchPostsDiv.lastElementChild;
            if (lastPost) {
                searchPostsObserver.observe(lastPost);
            }
        }

        function startSearch(delay = 0) {
            const generation = ++searchGeneration;
            window.clearTimeout(searchTimer);
            searchPostsObserver?.disconnect();
            searchPostsLoading = false;
            searchPostsOffset = 0;
            searchPostsHasMore = false;
            currentSearchQuery = DOM.searchInput.value.trim();
            DOM.searchClearBtn.hidden = !DOM.searchInput.value;
            DOM.resultsDiv.replaceChildren();
            DOM.resultsDiv.hidden = currentSearchQuery.length < 3;
            DOM.homeContent.hidden = !DOM.resultsDiv.hidden;
            if (DOM.resultsDiv.hidden) return;
            window.scrollTo(0, 0);
            searchTimer = window.setTimeout(() => void handleSearch(generation), delay);
        }
        function setupFeedObserver() {
            if (feedObserver) {
                feedObserver.disconnect();
            }
            feedObserver = new IntersectionObserver((entries) => {
                for (const entry of entries) {
                    if (entry.isIntersecting && feedHasMore && !feedLoading) {
                        void loadFeed("more");
                    }
                }
            }, { rootMargin: "100px" });
            const lastPost = DOM.followersFeedDiv.lastElementChild;
            if (lastPost) {
                feedObserver.observe(lastPost);
            }
        }

        DOM.htmlMenu.setAttribute("aria-label", "Open menu");
        new IntersectionObserver(([entry]) => {
            DOM.searchDiv.classList.toggle("compact", !entry.isIntersecting);
        }).observe(DOM.logoDiv);
        DOM.searchInput.addEventListener("input", () => startSearch(350));
        DOM.searchInput.addEventListener("keydown", event => {
            if (event.key === "Enter") startSearch();
            if (event.key === "Escape") DOM.searchClearBtn.click();
        });
        DOM.searchClearBtn.addEventListener("click", () => {
            DOM.searchInput.value = "";
            startSearch();
            DOM.searchInput.focus();
        });
        DOM.discoverRandomRefreshBtn.addEventListener("click", () => {
            DOM.randomTab.click();
            void loadDiscoverProfiles(!DOM.discoverStatus.textContent);
        });
        DOM.feedRefreshBtn.addEventListener("click", () => void loadFeed("initial"));
        DOM.newPostsBtn.addEventListener("click", () => {
            DOM.followersFeedSection.scrollIntoView();
            void loadFeed("initial");
        });
        DOM.searchInput.value = "";
        void ShowNotifications();
        void loadFeed("initial");
        void loadDiscoverProfiles();
        if (authenticated) {
            HttpGetJson("/discover/posts?limit=25").then(([status, data]) => {
                if (status === 200 && Array.isArray(data?.posts)) showTopics(data.posts);
            });
        }
        window.setInterval(() => {
            if (!document.hidden && !DOM.homeContent.hidden && DOM.newPostsBtn.hidden) void loadFeed("check");
        }, 60000);
    }
})();
