package security

import (
	"YourPlace/src/core"
	"YourPlace/src/core/db"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"filippo.io/edwards25519"
	_algotypes "github.com/algorand/go-algorand-sdk/v2/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/google/uuid"
	"github.com/ipfs/go-cid"
	"github.com/mr-tron/base58"
)

func CheckPasswordComplexity(password string) (bool, error) {
	if len(password) < 10 {
		return false, errors.New("password too short")
	}
	re1 := regexp.MustCompile(`\d+`)
	match1 := re1.FindString(password)
	if match1 == "" {
		return false, errors.New("password must contain at least one number")
	}
	re2 := regexp.MustCompile(`[a-z]`)
	match2 := re2.FindString(password)
	if match2 == "" {
		return false, errors.New("password must contain at least one lowercase letter")
	}
	re3 := regexp.MustCompile(`[A-Z]`)
	match3 := re3.FindString(password)
	if match3 == "" {
		return false, errors.New("password must contain at least one uppercase letter")
	} else {
		return true, nil
	}
}
func GetFileType(path string) (string, string) {
	// Checks if the file is actually the type it claims to be
	// Returns (true, "filetype") if the file is the type it claims to be
	// https://en.wikipedia.org/wiki/List_of_file_signatures & https://www.garykessler.net/library/file_sigs.html
	type FileType string
	const (
		TypeUnknown FileType = "unknown"
		TypeAVI     FileType = "avi"
		TypeJPEG    FileType = "jpeg"
		TypePNG     FileType = "png"
		TypeGIF     FileType = "gif"
		TypeMP4     FileType = "mp4"
		TypeMKV     FileType = "mkv"
		TypeMOV     FileType = "mov"
		TypeMZ      FileType = "mz"
		TypeELF     FileType = "elf"
		TypePDF     FileType = "pdf"
		TypeMP3     FileType = "mp3"
		TypeWEBP    FileType = "webp"
	)
	var mimeTypes = map[FileType]string{
		TypeUnknown: "application/octet-stream",
		TypeAVI:     "video/x-msvideo",
		TypeJPEG:    "image/jpeg",
		TypePNG:     "image/png",
		TypeGIF:     "image/gif",
		TypeMP4:     "video/mp4",
		TypeMKV:     "video/x-matroska",
		TypeMOV:     "video/quicktime",
		TypeMZ:      "application/x-msdownload",
		TypeELF:     "application/x-executable",
		TypePDF:     "application/pdf",
		TypeMP3:     "audio/mpeg",
		TypeWEBP:    "image/webp",
	}
	var fileSignatures = map[FileType][][]byte{
		TypeAVI:  {{0x52, 0x49, 0x46, 0x46}},
		TypeJPEG: {{0xFF, 0xD8, 0xFF}},
		TypePNG:  {{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}},
		TypeGIF:  {{0x47, 0x49, 0x46, 0x38}},
		TypeMP4:  {{0x66, 0x74, 0x79, 0x70}},
		TypeMKV:  {{0x1A, 0x45, 0xDF, 0xA3}},
		TypeMOV:  {{0x66, 0x74, 0x79, 0x70, 0x71, 0x74, 0x20, 0x20}, {0x6D, 0x6F, 0x6F, 0x76}, {0x66, 0x72, 0x65, 0x65}, {0x6D, 0x64, 0x61, 0x74}, {0x77, 0x69, 0x64, 0x65}, {0x70, 0x6E, 0x6F, 0x74}, {0x73, 0x6B, 0x69, 0x70}},
		TypeMZ:   {{0x4D, 0x5A}},
		TypeELF:  {{0x7F, 0x45, 0x4C, 0x46}},
		TypePDF:  {{0x25, 0x50, 0x44, 0x46}},
		TypeMP3:  {{0x49, 0x44, 0x33}},
	}
	data, err := os.ReadFile(path)
	if err != nil {
		core.LogError("Failed to read file: " + err.Error())
		return string(TypeUnknown), mimeTypes[TypeUnknown]
	}
	detectedType := TypeUnknown
	extUpper := filepath.Ext(path)
	ext := strings.ToLower(extUpper)
	switch ext {
	case ".avi":
		detectedType = TypeAVI
	case ".jpg", ".jpeg":
		detectedType = TypeJPEG
	case ".png":
		detectedType = TypePNG
	case ".gif":
		detectedType = TypeGIF
	case ".mp4":
		detectedType = TypeMP4
	case ".mkv", ".webm":
		detectedType = TypeMKV
	case ".mov":
		detectedType = TypeMOV
	case ".exe", ".dll":
		detectedType = TypeMZ
	case ".pdf":
		detectedType = TypePDF
	case "":
		detectedType = TypeELF
	case ".mp3":
		detectedType = TypeMP3
	case ".webp":
		detectedType = TypeWEBP
	default:
		detectedType = TypeUnknown
	}
	if ext == ".webp" && len(data) >= 12 {
		if bytes.Equal(data[0:4], []byte{0x52, 0x49, 0x46, 0x46}) &&
			bytes.Equal(data[8:12], []byte{0x57, 0x45, 0x42, 0x50}) {
			return string(TypeWEBP), mimeTypes[TypeWEBP]
		}
	}
	if detectedType == TypeMP4 && len(data) >= 8 && bytes.Equal(data[4:8], []byte{0x66, 0x74, 0x79, 0x70}) {
		return string(TypeMP4), mimeTypes[TypeMP4]
	}
	for fileType, signatures := range fileSignatures {
		for _, signature := range signatures {
			if bytes.HasPrefix(data, signature) {
				if fileType == detectedType {
					return string(fileType), mimeTypes[fileType]
				}
			}
		}

	}
	return string(TypeUnknown), mimeTypes[TypeUnknown]
}
func IsInParentDirectory(parent string, child string) bool {
	parent, err := filepath.Abs(parent)
	if err != nil {
		return false
	}
	child, err = filepath.Abs(child)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
func IsIntBetween(start int, end int, payload int) bool {
	if payload > end || payload < start {
		return false
	}
	return true
}
func IsPrivateHost(hostname string) bool {
	ips, err := net.LookupIP(hostname)
	if err != nil {
		return true
	}
	for _, ip := range ips {
		if !IsPublicIP(ip.String()) {
			return true
		}
	}
	return false
}
func IsPublicIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	if !parsed.IsGlobalUnicast() || parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsLinkLocalUnicast() {
		return false
	}
	if ipv4 := parsed.To4(); ipv4 != nil {
		return ipv4[0] != 0 && ipv4[0] < 224 && !(ipv4[0] == 100 && ipv4[1] >= 64 && ipv4[1] <= 127) && !(ipv4[0] == 198 && (ipv4[1] == 18 || ipv4[1] == 19))
	}
	return true
}
func IsSystemPort(port int) bool {
	if IsIntBetween(0, 1023, port) {
		return true
	}
	return false
}
func IsValidCryptoHex(payload string) bool {
	if len(payload) != 64 {
		return false
	}
	_, err := hex.DecodeString(payload)
	if err != nil {
		return false
	}
	return true
}
func IsValidURL(payload string) bool {
	if strings.HasPrefix(payload, "ipfs://") {
		return IsValidCID(payload)
	}
	parsed, err := url.Parse(payload)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return false
	}
	if parsed.Host == "" {
		return false
	}
	return true
}
func IsValidAlgoNetwork(payload string) bool {
	payload = strings.ToLower(payload)
	validNetworks := []string{"mainnet", "testnet", "betanet", "devnet"}
	for _, network := range validNetworks {
		if strings.EqualFold(network, strings.ToLower(payload)) {
			return true
		}
	}
	return false
}
func IsValidAlgodToken(payload string) bool {
	if LengthMatch(payload, 40) { // purestake
		if RegexMatch("[a-zA-Z0-9]{40}", payload) {
			return true
		}
	} else if LengthMatch(payload, 64) { // bisontrails
		if RegexMatch("[a-zA-Z0-9_-]{64}", payload) {
			return true
		}
	} else if LengthMatch(payload, 0) { // algoexplorer
		return true
	}
	return false
}
func IsValidAddress(payload string, blockchain string) bool {
	if blockchain == "base" || blockchain == "ethereum" {
		return IsValidEthAddress(payload)
	} else if blockchain == "algorand" {
		return IsValidAlgoAddress(payload)
	} else if blockchain == "solana" {
		return IsValidSolanaAddress(payload)
	}
	core.LogError("Invalid blockchain")
	return false
}
func IsValidAddressAnyChain(payload string) bool {
	for _, blockchain := range core.ValidNetworks {
		if IsValidAddress(payload, blockchain) {
			return true
		}
	}
	return false
}
func IsValidAlgoAddress(payload string) bool {
	_, err := _algotypes.DecodeAddress(payload)
	if err != nil {
		return false
	}
	return true
}
func IsValidAlgoTransaction(payload string) bool {
	if !LengthRange(payload, 10, 2048) {
		fmt.Println("failed transaction length check")
		return false
	}
	return RegexMatch("[a-zA-Z\\d+/]+={0,2}", payload)
}
func IsValidBlockchain(payload string) bool {
	validBlockchains := core.ValidNetworks
	for _, validBlockchain := range validBlockchains {
		if strings.EqualFold(validBlockchain, strings.ToLower(payload)) {
			return true
		}
	}
	return false
}
func IsValidNetwork(payload string) bool {
	if IsValidBlockchain(payload) {
		return true
	}
	otherValidNetworks := []string{"nostr", "farcaster"}
	for _, validNetwork := range otherValidNetworks {
		if strings.EqualFold(validNetwork, strings.ToLower(payload)) {
			return true
		}
	}
	return false
}
func IsValidCID(_cid string) bool {
	_cid = strings.TrimPrefix(_cid, "ipfs://")
	_, err := cid.Decode(_cid)
	if err != nil {
		return false
	}
	return true
}
func IsValidUUID(payload string) bool {
	_, err := uuid.Parse(payload)
	if err != nil {
		return false
	}
	return true
}
func IsValidEthAddress(payload string) bool {
	if !strings.HasPrefix(payload, "0x") {
		return false
	}
	if len(payload) != 42 { // 42 characters = 2 for "0x" + 40 for address
		return false
	}
	if RegexMatch("^0x[0-9a-fA-F]{40}$", payload) { // Check for valid hex characters
		return true
	}
	return false
}
func IsValidENSName(payload string) (bool, string) {
	validSuffixes := []struct {
		suffix string
		chain  string
	}{
		{".algo", "algorand"},
		{".base.eth", "base"},
		{".eth", "ethereum"},
		{".sns", "solana"},
		{".sol", "solana"},
	}
	hasValidSuffix := false
	var blockchain string
	var namePart string
	for _, entry := range validSuffixes {
		if strings.HasSuffix(payload, entry.suffix) {
			hasValidSuffix = true
			blockchain = entry.chain
			namePart = strings.TrimSuffix(payload, entry.suffix)
			break
		}
	}
	if !hasValidSuffix { // must have valid suffix
		return false, ""
	}
	if namePart == "" || (len(namePart) < 3 && blockchain != "solana") { // minimum length
		return false, ""
	}
	if strings.HasPrefix(namePart, "-") || strings.HasSuffix(namePart, "-") { // cannot start or end with hyphen
		return false, ""
	}
	for _, char := range namePart { // check for valid character set
		if !((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-') {
			return false, ""
		}
	}
	return true, blockchain
}
func IsERC6492Signature(signature string) bool {
	// Detects if signature is wrapped with EIP-6492 magic bytes for undeployed smart wallets
	// Magic suffix: 0x6492649264926492649264926492649264926492649264926492649264926492
	const ERC6492_DETECTION_SUFFIX = "6492649264926492649264926492649264926492649264926492649264926492"
	if !strings.HasPrefix(signature, "0x") {
		return false
	}
	sigHex := signature[2:]
	if len(sigHex) < 64 {
		return false
	}
	suffix := sigHex[len(sigHex)-64:]
	return strings.EqualFold(suffix, ERC6492_DETECTION_SUFFIX)
}
func IsContractDeployed(address string, database *db.Database) bool {
	baseRPC := database.SettingsGetValue("baseURL")
	core.LogDebug("IsContractDeployed: baseURL from settings = " + baseRPC)
	if baseRPC == "" || strings.HasPrefix(baseRPC, "/") {
		baseRPC = "https://mainnet.base.org"
		core.LogDebug("IsContractDeployed: using public fallback RPC")
	}
	core.LogDebug("IsContractDeployed: dialing RPC at " + baseRPC)
	client, err := ethclient.Dial(baseRPC)
	if err != nil {
		core.LogDebug("Failed to connect to Base RPC for contract check: " + err.Error())
		return false
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	contractAddress := common.HexToAddress(address)
	code, err := client.CodeAt(ctx, contractAddress, nil)
	if err != nil {
		core.LogDebug("Failed to get code at address: " + err.Error())
		return false
	}
	return len(code) > 0
}
func IsValidEthSignature(payload string, signature string, address string) bool {
	decodedSignature, err := hex.DecodeString(signature[2:])
	if err != nil {
		core.LogError("Failed to decode signature: " + err.Error())
		return false
	}
	if len(decodedSignature) != 65 {
		core.LogError("Invalid signature length")
		return false
	}
	r := decodedSignature[:32]
	s := decodedSignature[32:64]
	if decodedSignature[64] >= 27 {
		decodedSignature[64] -= 27
	}
	if !crypto.ValidateSignatureValues(decodedSignature[64], new(big.Int).SetBytes(r), new(big.Int).SetBytes(s), true) {
		core.LogError("Invalid signature values")
		return false
	}
	decodedPayload, err := hex.DecodeString(payload[2:])
	if err != nil {
		core.LogError("Failed to decode payload: " + err.Error())
		return false
	}
	validateMsg := "\x19Ethereum Signed Message:\n" + strconv.Itoa(len(decodedPayload)) + string(decodedPayload)
	hash := crypto.Keccak256([]byte(validateMsg))
	pubKeyBytes, err := crypto.Ecrecover(hash, decodedSignature)
	if err != nil {
		core.LogError("Failed to recover public key: " + err.Error())
		return false
	}
	pubKey, err := crypto.UnmarshalPubkey(pubKeyBytes)
	if err != nil {
		core.LogError("Failed to unmarshal public key: " + err.Error())
		return false
	}
	ethAddress := crypto.PubkeyToAddress(*pubKey).Hex()
	if strings.EqualFold(address, ethAddress) {
		return true
	}
	core.LogWarn("Signature is invalid")
	return false
}
func ValidateERC1271Signature(message string, signature string, address string, database *db.Database) bool {
	baseRPC := database.SettingsGetValue("baseURL")
	if baseRPC == "" || strings.HasPrefix(baseRPC, "/") {
		baseRPC = "https://mainnet.base.org"
		core.LogDebug("ValidateERC1271Signature: using public fallback RPC")
	}
	const ERC1271_MAGIC_VALUE = "1626ba7e"
	client, err := ethclient.Dial(baseRPC)
	if err != nil {
		core.LogDebug("Failed to connect to Base RPC: " + err.Error())
		return false
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	contractAddress := common.HexToAddress(address)
	sigBytes, err := hex.DecodeString(signature[2:])
	if err != nil {
		core.LogDebug("Failed to decode signature: " + err.Error())
		return false
	}
	// Strip EIP-6492 wrapper if present to get the inner signature
	const ERC6492_SUFFIX_LEN = 32
	innerSigBytes := sigBytes
	if len(sigBytes) > ERC6492_SUFFIX_LEN {
		suffix := hex.EncodeToString(sigBytes[len(sigBytes)-ERC6492_SUFFIX_LEN:])
		if strings.EqualFold(suffix, "6492649264926492649264926492649264926492649264926492649264926492") {
			core.LogDebug("Stripping EIP-6492 wrapper from signature")
			// EIP-6492 format: abi.encode((factory, factoryCalldata, originalSig), magicBytes)
			// We need to decode and extract the original signature
			// For now, try using the full signature as some wallets handle this internally
			innerSigBytes = sigBytes[:len(sigBytes)-ERC6492_SUFFIX_LEN]
		}
	}
	bytes32Type, _ := abi.NewType("bytes32", "", nil)
	bytesType, _ := abi.NewType("bytes", "", nil)
	arguments := abi.Arguments{
		{Type: bytes32Type},
		{Type: bytesType},
	}
	methodID := crypto.Keccak256([]byte("isValidSignature(bytes32,bytes)"))[:4]
	// Try EIP-191 prefixed hash first (standard for personal_sign messages)
	eip191Hash := crypto.Keccak256([]byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d%s", len(message), message)))
	core.LogDebug("Trying ERC-1271 with EIP-191 hash: " + hex.EncodeToString(eip191Hash))
	if tryERC1271Call(client, ctx, contractAddress, eip191Hash, innerSigBytes, arguments, methodID, ERC1271_MAGIC_VALUE) {
		core.LogDebug("ERC-1271 validation succeeded with EIP-191 hash")
		return true
	}
	// Try raw message hash (some smart wallets expect this)
	rawHash := crypto.Keccak256([]byte(message))
	core.LogDebug("Trying ERC-1271 with raw hash: " + hex.EncodeToString(rawHash))
	if tryERC1271Call(client, ctx, contractAddress, rawHash, innerSigBytes, arguments, methodID, ERC1271_MAGIC_VALUE) {
		core.LogDebug("ERC-1271 validation succeeded with raw hash")
		return true
	}
	// Try with full signature including EIP-6492 wrapper (wallet may handle internally)
	if len(innerSigBytes) != len(sigBytes) {
		core.LogDebug("Trying ERC-1271 with full EIP-6492 wrapped signature")
		if tryERC1271Call(client, ctx, contractAddress, eip191Hash, sigBytes, arguments, methodID, ERC1271_MAGIC_VALUE) {
			core.LogDebug("ERC-1271 validation succeeded with full wrapped signature")
			return true
		}
	}
	core.LogDebug("All ERC-1271 validation attempts failed")
	return false
}
func tryERC1271Call(client *ethclient.Client, ctx context.Context, contractAddress common.Address, hash []byte, sigBytes []byte, arguments abi.Arguments, methodID []byte, magicValue string) bool {
	callData, err := arguments.Pack(common.BytesToHash(hash), sigBytes)
	if err != nil {
		core.LogDebug("Failed to pack isValidSignature call: " + err.Error())
		return false
	}
	fullCallData := append(methodID, callData...)
	msg := map[string]interface{}{
		"to":   contractAddress.Hex(),
		"data": hexutil.Encode(fullCallData),
	}
	var result hexutil.Bytes
	err = client.Client().CallContext(ctx, &result, "eth_call", msg, "latest")
	if err != nil {
		core.LogDebug("Failed to call isValidSignature: " + err.Error())
		return false
	}
	if len(result) < 4 {
		return false
	}
	returnValue := hex.EncodeToString(result[:4])
	return strings.EqualFold(returnValue, magicValue)
}
func IsValidHex(payload string) bool {
	_, err := hex.DecodeString(payload)
	if err != nil {
		return false
	}
	return true
}
func IsValidHexColor(payload string) bool {
	if len(payload) != 7 {
		return false
	}
	if payload[0] != '#' {
		return false
	}
	return RegexMatch("^#[0-9A-Fa-f]{6}$", payload)
}
func IsValidBase64(payload string) bool {
	if len(payload) == 0 {
		return false
	}
	decoded := Base64DecodeBytes(payload)
	if decoded == nil {
		return false
	}
	return true
}
func IsValidIndexedFilename(fileName string) bool { // Returns bool because we probably shouldn't index a file that actually needs this sanitization.
	if SanitizePathTraversal(fileName) != fileName {
		return false
	}
	if SanitizeCommandInjection(fileName) != fileName {
		return false
	}
	if SanitizeNonPrintable(fileName) != fileName {
		return false
	}
	if !LengthRange(fileName, 1, 255) {
		return false
	}
	return true
}
func IsValidNFDomain(payload string) bool {
	return RegexMatch("^[a-zA-Z0-9]{1,27}\\.algo$", payload)
}
func IsValidPort(port int) bool {
	if IsIntBetween(0, 65535, port) {
		return true
	}
	return false
}
func IsValidSolanaAddress(payload string) bool {
	if len(payload) < 32 || len(payload) > 44 {
		return false
	}
	key, err := base58.Decode(payload)
	if err != nil || len(key) != 32 || base58.Encode(key) != payload {
		return false
	}
	point, err := new(edwards25519.Point).SetBytes(key)
	return err == nil && bytes.Equal(point.Bytes(), key) && new(edwards25519.Point).MultByCofactor(point).Equal(edwards25519.NewIdentityPoint()) == 0
}
func IsValidTxHash(payload string, blockchain string) bool {
	if blockchain == "solana" {
		if len(payload) < 64 || len(payload) > 88 {
			return false
		}
		signature, err := base58.Decode(payload)
		return err == nil && len(signature) == 64 && base58.Encode(signature) == payload && !bytes.Equal(signature, make([]byte, 64))
	}
	if blockchain == "algorand" {
		return IsValidAlgoTransaction(payload)
	}
	if !strings.HasPrefix(payload, "0x") {
		return false
	}
	if len(payload) != 66 {
		return false
	}
	_, err := hex.DecodeString(payload[2:])
	return err == nil
}
func IsValidYourPlaceVersion(payload string) bool {
	pattern := `^[0-9]+\.[0-9]+\.[0-9]+$`
	matched, err := regexp.MatchString(pattern, payload)
	if err != nil {
		return false
	}
	return matched
}
func IsVersionGreater(current string, latest string) bool {
	currentParts := strings.Split(current, ".")
	latestParts := strings.Split(latest, ".")
	if IsValidYourPlaceVersion(current) == false || IsValidYourPlaceVersion(latest) == false {
		return false
	}
	for i := 0; i < 3; i++ { // Compare each part
		current2, _ := strconv.Atoi(currentParts[i])
		latest2, _ := strconv.Atoi(latestParts[i])
		if latest2 > current2 {
			return true
		}
		if latest2 < current2 {
			return false
		}
	}
	return false // Versions are equal
}
func IsValidWallet(payload string) bool {
	validWallets := []string{"cbwalletbase", "metamaskethereum", "pera", "phantomsolana"}
	for _, wallet := range validWallets {
		if payload == wallet {
			return true
		}
	}
	return false
}
func IsValidNumberRange(payload int, min int, max int) bool {
	if payload > max || payload < min {
		return false
	}
	return true
}
func IsValidBirthDate(payload int64) bool {
	now := time.Now().Unix()
	thirteenYears := int64(13 * 365.25 * 24 * 60 * 60)
	twoHundredYears := int64(200 * 365.25 * 24 * 60 * 60)
	diff := now - int64(payload)
	return diff >= thirteenYears && diff <= twoHundredYears
}
func IsValidVertical(payload string) bool {
	validVerticals := []string{
		"art", "music", "gaming", "education", "technology", "health", "fitness",
		"finance", "travel", "lifestyle", "news", "sports", "entertainment",
		"food", "cooking", "fashion", "beauty", "photography", "science", "history",
		"nature", "culture", "business", "pets", "parenting", "automotive",
		"comedy", "books", "diy", "politics", "spirituality", "anime", "movies",
		"television", "outdoors", "sustainability", "realestate", "luxury",
		"asmr", "career", "other",
	}
	for _, vertical := range validVerticals {
		if strings.EqualFold(vertical, strings.ToLower(payload)) {
			return true
		}
	}
	return false
}
func IsVideo(filename string) bool {
	// mov files are currently excluded from this check
	fileType := ""
	if filepath.Ext(filename) == ".mov" {
		fileType = "mov"
	} else {
		fileType, _ = GetFileType(filename)
	}
	switch fileType {
	case "avi":
		return true
	case "mkv":
		return true
	case "mov":
		return true
	case "mp4":
		return true
	default:
		return false
	}
}
func IsAllZeros(data []byte) bool {
	for _, b := range data {
		if b != 0 {
			return false
		}
	}
	return true
}
func IsHttpProtocol(url string) bool {
	lowerURL := strings.ToLower(url)
	if strings.HasPrefix(lowerURL, "https:") {
		return true
	} else if strings.HasPrefix(lowerURL, "http:") {
		return true
	}
	return false
}
func IsHttpsProtocol(url string) bool {
	lowerURL := strings.ToLower(url)
	if strings.HasPrefix(lowerURL, "https:") {
		return true
	}
	return false
}
func IsNewerVersion(current, latest string) bool {
	current = strings.TrimPrefix(current, "v") // drop any 'v' prefix if present
	latest = strings.TrimPrefix(latest, "v")
	currentParts := strings.Split(current, ".")
	latestParts := strings.Split(latest, ".")
	if len(currentParts) != 3 || len(latestParts) != 3 {
		return false // Invalid version format
	}
	for i := 0; i < 3; i++ { // Compare each part, validating they are 1-3 digits
		if !regexp.MustCompile(`^\d{1,3}$`).MatchString(currentParts[i]) ||
			!regexp.MustCompile(`^\d{1,3}$`).MatchString(latestParts[i]) {
			core.LogError(fmt.Sprintf("Invalid version number at position %d - must be 1-3 digits", i))
			return false
		}
		current2, _ := strconv.Atoi(currentParts[i])
		latest2, _ := strconv.Atoi(latestParts[i])
		if latest2 > current2 {
			return true
		}
		if latest2 < current2 {
			return false
		}
	}
	return false // Versions are equal
}
func LengthMatch(payload string, length uint) bool {
	if uint(len(payload)) == length {
		return true
	}
	return false
}
func LengthRange(payload string, minLength uint, maxLength uint) bool {
	if uint(len(payload)) < minLength {
		return false
	} else if uint(len(payload)) > maxLength {
		return false
	}
	return true
}
func RegexMatch(regex string, payload string) bool {
	found, err := regexp.MatchString(regex, payload)
	if err != nil {
		return false
	}
	if found {
		return true
	}
	return false
}
func RecursiveURLDecode(payload string) string {
	decodedStr, err := url.QueryUnescape(payload)
	if err != nil {
		core.LogError("Failed to decode URL: " + err.Error())
		return ""
	}
	if decodedStr == payload {
		return decodedStr
	}
	return RecursiveURLDecode(decodedStr)
}
func SanitizeURL(scheme string, host string, path string) string {
	urlParsed := url.URL{} // prevent URL injection by constructing URL object
	urlParsed.Scheme = scheme
	urlParsed.Host = host
	urlParsed.Path = path
	return urlParsed.String() // URLs String() method uses the EscapedPath() method
}
func SanitizePathTraversal(payload string) string {
	payload = RecursiveURLDecode(payload)
	payload = filepath.Clean(payload)
	payload = strings.ReplaceAll(payload, "..", "")
	payload = strings.ReplaceAll(payload, "./", "")
	payload = strings.ReplaceAll(payload, "../", "")
	payload = strings.ReplaceAll(payload, ".\\", "")
	payload = strings.ReplaceAll(payload, "..\\", "")
	return payload
}
func SanitizeCommandInjection(payload string) string {
	payload = strings.ReplaceAll(payload, "|", "")
	payload = strings.ReplaceAll(payload, "&", "")
	payload = strings.ReplaceAll(payload, ";", "")
	payload = strings.ReplaceAll(payload, "`", "")
	payload = strings.ReplaceAll(payload, "'", "")
	payload = strings.ReplaceAll(payload, "\"", "")
	//payload = strings.ReplaceAll(payload, "\\", "")
	payload = strings.ReplaceAll(payload, "$", "")
	payload = strings.ReplaceAll(payload, "(", "")
	payload = strings.ReplaceAll(payload, ")", "")
	payload = strings.ReplaceAll(payload, "{", "")
	payload = strings.ReplaceAll(payload, "}", "")
	payload = strings.ReplaceAll(payload, "<", "")
	payload = strings.ReplaceAll(payload, ">", "")
	payload = strings.ReplaceAll(payload, "!", "")
	payload = strings.ReplaceAll(payload, "?", "")
	payload = strings.ReplaceAll(payload, "~", "")
	payload = strings.ReplaceAll(payload, "[", "")
	payload = strings.ReplaceAll(payload, "]", "")
	payload = strings.ReplaceAll(payload, "*", "")
	payload = strings.ReplaceAll(payload, "\n", "")
	payload = strings.ReplaceAll(payload, "\r", "")
	return payload
}
func SanitizeNewLines(payload string) string {
	payload = strings.ReplaceAll(payload, "\n", "")
	payload = strings.ReplaceAll(payload, "\r", "")
	return payload
}
func SanitizeLeet(input string) []string {
	// take in a possible 1337 speak string and return all possible unleeted strings
	leetMap := map[string][]string{
		"a": {"4", "@", "/-\\", "/\\", "/~\\", "/*\\", "^", "aye", "ɐ"},
		"b": {"8", "|3", "13", "|8", "|o", "q"},
		"c": {"(", "<", "{", "[", "©", "ɔ"},
		"d": {"|)", "|]", "[)", "|>", "I)", "|}", "|]", "])", "I>", "p"},
		"e": {"3", "£", "€", "ë", "*", "ǝ"},
		"f": {"|=", "ph", "|#", "|\"", "ƒ", "ɟ"},
		"g": {"6", "9", "&", "ƃ"},
		"h": {"#", "/-/", "[-]", "]-[", ")-(", "#", "}-{", "(-)", ")-)", "(-(", ":-:", "|-|", " |-|", "#", "aych", "ɥ"},
		"i": {"!", "1", "|", "eye", "3y3", "ai", "¡", "ᴉ"},
		"j": {"_|", "_/", "¿", "</", "_]", "ʝ", "ɾ"},
		"k": {"|<", "|{", "1<", "l<", "|_", "|c", "ʞ"},
		"l": {"1", "|_", "|", "£", "|", "][", "1_", "l", "|", "el", "!", "l"},
		"m": {"|v|", "|\\/|", "/\\/\\", "/X\\", "|\\|\\", "(u)", "(V)", "(\\/)", "/|\\", "/v\\", "][\\][", "^^", "nn", "IVIV", "nn", "IVI", "IVI", "ɯ"},
		"n": {"|\\|", "/\\/", "/V", "][\\][", "l\\", "|\\|", "/V", "И", "n", "И", "u"},
		"o": {"0", "()", "oh", "[]", "p", "<>", "Ø", "¤", "°", "ø", "o", "*"},
		"p": {"|*", "|o", "|º", "|^(o)", "|>", "p", "|D", "d"},
		"q": {"9", "0_", "kw", "kw", "O_", "[]_", "2", "b"},
		"r": {"|2", "12", ".-", "|^", "l2", "|9", "|2", "2", "®", "[z", "|`", "|~", "|?", "/2", "I2", "|2", "Я", ".-", "ɹ"},
		"s": {"5", "$", "z", "§", "ehs", "es", "s"},
		"t": {"7", "+", "7", "-|-", "1", "']['", "†", "ʇ"},
		"u": {"|_|", "v", "L|", "n"},
		"v": {"\\/", "|/", "\\|", "ʌ", "\\/", "u"},
		"w": {"\\|/", "vv", "\\N", "'//", "\\\\'", "\\^/", "(n)", "\\V/", "\\X/", "\\|/", "ʍ", "\\/\\/", "uu"},
		"x": {"><", "*", "%", ")(", "Ж", "}{", "ecks", "×", "][", "x"},
		"y": {"`/", "\\|/", "¥", "Ч", "7", "%", ">/", "\\//", "ʎ"},
		"z": {"2", "7_", "-/_", "%", ">_", "~/_", "-\\_", "-|_", "z", "zee"},
	}
	results := []string{}
	for _, char := range input {
		if replacements, ok := leetMap[string(char)]; ok {
			for _, replacement := range replacements {
				results = append(results, strings.Replace(input, string(char), replacement, -1))
			}
		}
	}
	return nil
}
func SanitizeNonPrintable(payload string) string {
	if len(payload) == 0 {
		return payload
	}
	// Convert string to rune slice for proper Unicode handling
	runes := []rune(payload)
	result := make([]rune, 0, len(runes))
	// Process each character
	for _, r := range runes {
		if unicode.IsPrint(r) || r == '\u200D' {
			result = append(result, r)
		}
	}
	return string(result)
}
func SanitizeBOM(payload string) string {
	bom := []byte{0xEF, 0xBB, 0xBF}
	bytesInput := []byte(payload)
	bytesInput = bytes.TrimPrefix(bytesInput, bom)
	return string(bytesInput)
}
func SanitizeReservedTLDs(payload string) string {
	reservedTLDs := []string{"local", "localhost", "onion", "base.eth", "eth", "algo", "sns", "sol"}
	cleanPayload := ""
	for _, reservedTLD := range reservedTLDs {
		if strings.HasSuffix(payload, "."+reservedTLD) {
			cleanPayload = strings.TrimSuffix(payload, "."+reservedTLD)
		}
	}
	return cleanPayload
}
func SanitizeHostname(hostname string) string {
	hostname = strings.TrimSpace(hostname)
	hostname = strings.ToLower(hostname)
	hostname = strings.TrimPrefix(hostname, "http://")
	hostname = strings.TrimPrefix(hostname, "https://")
	hostname = strings.TrimSuffix(hostname, "/")
	// Remove any path components
	if idx := strings.Index(hostname, "/"); idx != -1 {
		hostname = hostname[:idx]
	}
	// Basic hostname validation - alphanumeric, dots, and hyphens only
	validHostname := regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*[a-z0-9]$`)
	if !validHostname.MatchString(hostname) && hostname != "" {
		// Single character hostnames
		if len(hostname) == 1 && regexp.MustCompile(`^[a-z0-9]$`).MatchString(hostname) {
			return hostname
		}
		return ""
	}
	return hostname
}
func ConvertPasskeyToEthSignature(passkeySig []byte) ([]byte, error) {
	if len(passkeySig) < 65 {
		return nil, core.LogErrorReturn("Invalid passkey signature")
	}
	var r, s []byte
	var v byte
	for i := 0; i < len(passkeySig)-65; i++ {
		// Look for a sequence that could be an r,s pair
		potentialR := passkeySig[i : i+32]
		potentialS := passkeySig[i+32 : i+64]
		// Check if this looks like a valid signature component
		if !IsAllZeros(potentialR) && !IsAllZeros(potentialS) {
			r = potentialR
			s = potentialS
			// For v, we typically use 27 or 28
			v = 27
			break
		}
	}
	if r == nil || s == nil {
		return nil, core.LogErrorReturn("Failed to extract r,s from passkey signature")
	}
	// Combine into standard Ethereum signature format
	ethSig := make([]byte, 65)
	copy(ethSig[0:32], r)
	copy(ethSig[32:64], s)
	ethSig[64] = v
	return ethSig, nil
}
