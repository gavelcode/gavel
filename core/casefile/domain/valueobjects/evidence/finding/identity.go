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

type Reported struct {
	tool     string
	rule     string
	file     string
	column   int
	message  string
	severity Severity
	place    Place
}

func ReportedBy(tool, rule, file string, place Place, column int, message string, severity Severity) Reported {
	return Reported{tool: tool, rule: rule, file: file, column: column, message: message, severity: severity, place: place}
}

func (r Reported) Tool() string       { return r.tool }
func (r Reported) Rule() string       { return r.rule }
func (r Reported) File() string       { return r.file }
func (r Reported) Line() int          { return r.place.line }
func (r Reported) Message() string    { return r.message }
func (r Reported) Severity() Severity { return r.severity }
func (r Reported) Place() Place       { return r.place }

func (r Reported) Identity() FingerprintID {
	return IdentityOf(r.tool, r.rule, r.file, r.place)
}

type reportedKey struct {
	tool, rule, file string
	line, column     int
	message          string
	toolFingerprint  string
}

func (r Reported) key() reportedKey {
	key := reportedKey{tool: r.tool, rule: r.rule, file: r.file, line: r.place.line, column: r.column, toolFingerprint: r.place.toolFingerprint}
	if r.place.toolFingerprint == "" {
		key.message = r.message
	}
	return key
}

func Collapse(reports []Reported) []Reported {
	kept := make([]Reported, 0, len(reports))
	position := make(map[reportedKey]int, len(reports))
	for _, candidate := range reports {
		key := candidate.key()
		index, repeated := position[key]
		if !repeated {
			position[key] = len(kept)
			kept = append(kept, candidate)
			continue
		}
		if candidate.severity.IsWorseThan(kept[index].severity) {
			kept[index] = candidate
		}
	}
	return kept
}
