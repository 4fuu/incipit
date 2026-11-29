package plugins

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type signedIndexEnvelope struct {
	V          int    `json:"v"`
	Payload    []byte `json:"payload"`
	Signatures []struct {
		KeyID string `json:"kid"`
		Sig   string `json:"sig"`
	} `json:"signatures"`
}

func parsePublicKey(encoded string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("plugins: decoding public key: %w", err)
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("plugins: public key is %d bytes, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

func verifyEnvelope(raw []byte, key ed25519.PublicKey) ([]byte, error) {
	var env signedIndexEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("plugins: decoding signed index: %w", err)
	}
	if env.V == 0 || len(env.Payload) == 0 || len(env.Signatures) == 0 {
		return nil, errors.New("plugins: index is not a valid signed envelope (missing v, payload, or signatures)")
	}
	for _, signature := range env.Signatures {
		sig, err := base64.StdEncoding.DecodeString(signature.Sig)
		if err != nil || len(sig) != ed25519.SignatureSize {
			continue
		}
		if ed25519.Verify(key, env.Payload, sig) {
			return env.Payload, nil
		}
	}
	return nil, errors.New("plugins: index signature does not verify with the configured key")
}
