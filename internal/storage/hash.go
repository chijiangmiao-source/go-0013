package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

func stableHash(v any) (string, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:]), nil
}
