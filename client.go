package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type EIP712Domain struct {
	Name              string `json:"name"`
	Version           string `json:"version"`
	ChainID           string `json:"chainId,omitempty"`
	VerifyingContract string `json:"verifyingContract,omitempty"`
	Salt              string `json:"salt,omitempty"`
}

type AttestationRequestAttributes struct {
	Attestation  string       `json:"attestation"`
	Domain       EIP712Domain `json:"domain"`
	PrimaryType  string       `json:"primary_type,omitempty"`
	FieldsToSign []string     `json:"fields_to_sign,omitempty"`
}

type AttestationRequest struct {
	Type       string                       `json:"type"`
	Attributes AttestationRequestAttributes `json:"attributes"`
}

type AttestationResponseAttributes struct {
	Signature string `json:"signature"`
}

type AttestationResponseData struct {
	Type       string                        `json:"type"`
	Attributes AttestationResponseAttributes `json:"attributes"`
}

type AttestationResponse struct {
	Data AttestationResponseData `json:"data"`
}

type AttestationVerifierClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewAttestationVerifierClient(baseURL string) *AttestationVerifierClient {
	return &AttestationVerifierClient{
		BaseURL: baseURL,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *AttestationVerifierClient) GetAttestation(attestationDoc string, domain EIP712Domain, primaryType string, fieldsToSign []string) (*AttestationResponse, error) {
	if primaryType == "" {
		primaryType = "Register"
	}
	if len(fieldsToSign) == 0 {
		fieldsToSign = []string{"pcr0", "public_key"}
	}

	reqPayload := AttestationRequest{
		Type: "attestations",
		Attributes: AttestationRequestAttributes{
			Attestation:  attestationDoc,
			Domain:       domain,
			PrimaryType:  primaryType,
			FieldsToSign: fieldsToSign,
		},
	}

	// Marshal request to JSON
	jsonData, err := json.Marshal(reqPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	url := fmt.Sprintf("%s/v1/attestations", c.BaseURL)
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Send request
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Check status code
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server returned status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var attestationResp AttestationResponse
	if err := json.Unmarshal(body, &attestationResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	return &attestationResp, nil
}
