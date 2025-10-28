package main

import (
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"os"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
	"github.com/hf/nitrite"
	"github.com/hf/nsm"
	"github.com/hf/nsm/request"
)

func main() {
	log.Println("TEE Verifier Tester starting...")

	verifierURL := os.Getenv("VERIFIER_SERVICE_URL")
	if verifierURL == "" {
		verifierURL = "http://localhost:8000"
		log.Printf("VERIFIER_SERVICE_URL not set, using default: %s", verifierURL)
	}

	userPubKey := os.Getenv("USER_PUBLIC_KEY")
	if userPubKey == "" {
		log.Fatalf("USER_PUBLIC_KEY not set (the public key to include in attestation)")
	}

	signerPubKeyHex := os.Getenv("SIGNER_PUBLIC_KEY")
	if signerPubKeyHex == "" {
		log.Fatalf("SIGNER_PUBLIC_KEY not set (the public key of the attestation signer)")
	}

	log.Println("Getting attestation document from enclave...")
	attestationDoc, err := getAttestationDocument([]byte(userPubKey))
	if err != nil {
		log.Fatalf("Failed to get attestation document: %v", err)
	}
	log.Printf("Got attestation document: %d bytes", len(attestationDoc))

	// Encode attestation document to Base64
	attestationDocBase64 := base64.StdEncoding.EncodeToString(attestationDoc)
	log.Printf("Attestation document (Base64): %d characters", len(attestationDocBase64))

	log.Println("Sending attestation to verifier service via vsock...")
	client := NewAttestationVerifierClient(verifierURL)

	domain := EIP712Domain{
		Name:    "TEE-Verifier-Tester",
		Version: "1",
	}

	// vsock parameters: CID 3 = parent/host, port 8001
	const (
		VSOCK_CID  = 3    // Parent instance (host)
		VSOCK_PORT = 8001 // Port where host is listening
	)

	log.Printf("Connecting to vsock %d:%d", VSOCK_CID, VSOCK_PORT)

	response, err := client.GetAttestation(
		attestationDocBase64, // Use Base64 encoded string
		domain,
		"",
		nil,
		VSOCK_CID,
		VSOCK_PORT,
	)

	if err != nil {
		log.Fatalf("Verification failed: %v", err)
	}

	log.Println("Verification successful!")
	log.Printf("Signature (base64): %s", response.Data.Attributes.Signature)

	signature, err := base64.StdEncoding.DecodeString(response.Data.Attributes.Signature)
	if err != nil {
		log.Printf("Warning: Failed to decode signature: %v", err)
	} else {
		log.Printf("Signature length: %d bytes", len(signature))
		log.Printf("Signature (hex): %x", signature)

		if len(signature) == 65 {
			log.Println("\nVerifying signature...")
			valid, err := verifySignature(attestationDoc, domain, signature, signerPubKeyHex)
			if err != nil {
				log.Printf("❌ Signature verification failed: %v", err)
			} else if valid {
				log.Println("✅ Signature is VALID!")
			} else {
				log.Println("❌ Signature is INVALID!")
			}
		}
	}

	log.Println("\nFull Response:")
	responseJSON, _ := json.MarshalIndent(response, "", "  ")
	log.Println(string(responseJSON))

	log.Println("\nTest completed successfully!")
}

func getAttestationDocument(key []byte) ([]byte, error) {

	log.Println("Attempting to get attestation from NSM device...")
	attestationDoc, err := getNitroAttestation(key)
	if err != nil {
		log.Println("falling back to mock attestation for testing")
		return getMockAttestation()
	}

	return attestationDoc, nil
}

func getMockAttestation() ([]byte, error) {
	log.Println("WARNING: Using mock attestation document - this is for testing only!")
	mockData := []byte("mock_attestation_document_for_testing")
	return mockData, nil
}

// This function gets the attestation document for AWS Nitro Enclaves
// We retrieve the Attestation using our epheremal public key we created in EspressoKeyManager
// After we retrieve, we verify the attestation, where we retrieve the result
// Which will contain the complete attestation which we serialize for further processing
func getNitroAttestation(pubKey []byte) ([]byte, error) {

	sess, err := nsm.OpenDefaultSession()
	if err != nil {
		return nil, fmt.Errorf("failed to open nsm session: %w", err)
	}
	defer sess.Close()

	res, err := sess.Send(&request.Attestation{
		PublicKey: pubKey,
	})

	if err != nil {
		return nil, fmt.Errorf("failed to send attestation request: %w", err)
	}

	if res.Error != "" {
		return nil, fmt.Errorf("nsm returned error: %s", res.Error)
	}

	if res.Attestation == nil || res.Attestation.Document == nil {
		return nil, fmt.Errorf("no attestation document returned")
	}

	attestation, err := nitrite.Verify(res.Attestation.Document, nitrite.VerifyOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to verify attestation")
	}

	attestationBytes, err := json.Marshal(attestation)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal attestation")
	}
	return attestationBytes, nil
}

func verifySignature(attestationDoc []byte, domain EIP712Domain, signature []byte, signerPubKeyHex string) (bool, error) {
	if len(signature) != 65 {
		return false, fmt.Errorf("invalid signature length: expected 65, got %d", len(signature))
	}

	var attestation map[string]interface{}
	if err := json.Unmarshal(attestationDoc, &attestation); err != nil {
		return false, fmt.Errorf("failed to unmarshal attestation: %w", err)
	}

	signerPubKey, err := parsePublicKey(signerPubKeyHex)
	if err != nil {
		return false, fmt.Errorf("failed to parse signer public key: %w", err)
	}

	typedData, err := buildTypedData(attestation, domain)
	if err != nil {
		return false, fmt.Errorf("failed to build typed data: %w", err)
	}

	domainSeparator, err := typedData.HashStruct("EIP712Domain", typedData.Domain.Map())
	if err != nil {
		return false, fmt.Errorf("failed to hash domain: %w", err)
	}

	messageHash, err := typedData.HashStruct(typedData.PrimaryType, typedData.Message)
	if err != nil {
		return false, fmt.Errorf("failed to hash message: %w", err)
	}

	rawData := append([]byte("\x19\x01"), append(domainSeparator, messageHash...)...)
	hash := crypto.Keccak256(rawData)

	log.Printf("  Typed Data Hash: 0x%x", hash)

	r := new(big.Int).SetBytes(signature[:32])
	s := new(big.Int).SetBytes(signature[32:64])

	valid := ecdsa.Verify(signerPubKey, hash, r, s)

	return valid, nil
}

// buildTypedData constructs EIP712 TypedData matching the TEE verifer's implementation
func buildTypedData(attestation map[string]interface{}, domain EIP712Domain) (apitypes.TypedData, error) {
	pcr0, err := extractBytes(attestation, "pcr0")
	if err != nil {
		return apitypes.TypedData{}, fmt.Errorf("failed to extract pcr0: %w", err)
	}

	publicKey, err := extractBytes(attestation, "public_key")
	if err != nil {
		return apitypes.TypedData{}, fmt.Errorf("failed to extract public_key: %w", err)
	}

	typedData := apitypes.TypedData{
		Types: apitypes.Types{
			"EIP712Domain": []apitypes.Type{
				{Name: "name", Type: "string"},
				{Name: "version", Type: "string"},
			},
			"Register": []apitypes.Type{
				{Name: "pcr0", Type: "bytes"},
				{Name: "public_key", Type: "bytes"},
			},
		},
		PrimaryType: "Register",
		Domain: apitypes.TypedDataDomain{
			Name:    domain.Name,
			Version: domain.Version,
		},
		Message: apitypes.TypedDataMessage{
			"pcr0":       hexutil.Encode(pcr0),
			"public_key": hexutil.Encode(publicKey),
		},
	}

	return typedData, nil
}

// extractBytes extracts byte array from attestation field
func extractBytes(attestation map[string]interface{}, field string) ([]byte, error) {
	value, ok := attestation[field]
	if !ok {
		return nil, fmt.Errorf("field %s not found", field)
	}

	// Handle different types
	switch v := value.(type) {
	case string:
		// Try to decode as hex
		if len(v) > 2 && v[:2] == "0x" {
			return hex.DecodeString(v[2:])
		}
		return hex.DecodeString(v)
	case []byte:
		return v, nil
	case []interface{}:
		// Convert to byte slice
		b := make([]byte, len(v))
		for i, val := range v {
			if num, ok := val.(float64); ok {
				b[i] = byte(num)
			} else {
				return nil, fmt.Errorf("invalid byte value at index %d", i)
			}
		}
		return b, nil
	default:
		return nil, fmt.Errorf("unsupported type for field %s: %T", field, v)
	}
}

// parsePublicKey parses a hex-encoded public key
func parsePublicKey(pubKeyHex string) (*ecdsa.PublicKey, error) {
	// Remove 0x prefix if present
	if len(pubKeyHex) > 2 && pubKeyHex[:2] == "0x" {
		pubKeyHex = pubKeyHex[2:]
	}

	pubKeyBytes, err := hex.DecodeString(pubKeyHex)
	if err != nil {
		return nil, fmt.Errorf("failed to decode hex: %w", err)
	}

	// Unmarshal the public key
	pubKey, err := crypto.UnmarshalPubkey(pubKeyBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal public key: %w", err)
	}

	return pubKey, nil
}
