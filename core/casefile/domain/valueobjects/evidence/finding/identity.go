package finding

import (
	"crypto/sha256"
	"fmt"
	"strconv"
)

const identityBytes = 16

type Place struct {
	line            int
	lineText        string
	toolFingerprint string
}

func PlaceOf(line int, lineText, toolFingerprint string) Place {
	return Place{line: line, lineText: lineText, toolFingerprint: toolFingerprint}
}

func (p Place) marker() string {
	switch {
	case p.toolFingerprint != "":
		return p.toolFingerprint
	case p.lineText != "":
		return p.lineText
	default:
		return strconv.Itoa(p.line)
	}
}

func IdentityOf(tool, rule, file string, place Place) FingerprintID {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s:%s", tool, rule, file, place.marker())))
	return FingerprintID{value: fmt.Sprintf("%x", hash[:identityBytes])}
}

func BridgeIdentityOf(tool string, identity FingerprintID) (FingerprintID, error) {
	scoped, err := NewFingerprintID("bridge/" + tool + "/" + identity.value)
	if err != nil {
		return FingerprintID{}, fmt.Errorf("scope the identity of a finding of the bridge %s: %w", tool, err)
	}
	return scoped, nil
}

func Numbered(identities []FingerprintID) []FingerprintID {
	seen := make(map[string]int, len(identities))
	numbered := make([]FingerprintID, 0, len(identities))
	for _, identity := range identities {
		repetition := seen[identity.value]
		seen[identity.value]++
		if repetition == 0 {
			numbered = append(numbered, identity)
			continue
		}
		numbered = append(numbered, FingerprintID{value: fmt.Sprintf("%s:%d", identity.value, repetition)})
	}
	return numbered
}
