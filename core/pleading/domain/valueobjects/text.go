package valueobjects

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxTitleLength      = 500
	MaxPetitionerLength = 200
	MaxCommitLength     = 200
)

func cleanLine(field, value string, maxLength int) (string, error) {
	trimmed := strings.TrimSpace(value)
	if !utf8.ValidString(trimmed) {
		return "", fmt.Errorf("%w: %s is not valid UTF-8", ErrInvalidPleading, field)
	}
	if utf8.RuneCountInString(trimmed) > maxLength {
		return "", fmt.Errorf("%w: %s has more than %d characters", ErrInvalidPleading, field, maxLength)
	}
	for _, character := range trimmed {
		if unicode.IsControl(character) {
			return "", fmt.Errorf("%w: %s has a control character (U+%04X)", ErrInvalidPleading, field, character)
		}
	}
	return trimmed, nil
}

type Title struct {
	value string
}

func NewTitle(value string) (Title, error) {
	cleaned, err := cleanLine("title", value, MaxTitleLength)
	if err != nil {
		return Title{}, err
	}
	if cleaned == "" {
		return Title{}, fmt.Errorf("%w: title must not be empty", ErrInvalidPleading)
	}
	return Title{value: cleaned}, nil
}

func (title Title) String() string { return title.value }

func (title Title) IsZero() bool { return title.value == "" }

func (title Title) Equal(other Title) bool { return title.value == other.value }

type Petitioner struct {
	value string
}

func NewPetitioner(value string) (Petitioner, error) {
	cleaned, err := cleanLine("petitioner", value, MaxPetitionerLength)
	if err != nil {
		return Petitioner{}, err
	}
	return Petitioner{value: cleaned}, nil
}

func (petitioner Petitioner) String() string { return petitioner.value }

func (petitioner Petitioner) IsZero() bool { return petitioner.value == "" }

func (petitioner Petitioner) Equal(other Petitioner) bool { return petitioner.value == other.value }

type Commit struct {
	value string
}

func NewCommit(value string) (Commit, error) {
	if strings.TrimSpace(value) == "" {
		return Commit{}, fmt.Errorf("%w: commit must not be empty", ErrInvalidPleading)
	}
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > MaxCommitLength {
		return Commit{}, fmt.Errorf("%w: commit must be valid text of at most %d characters", ErrInvalidPleading, MaxCommitLength)
	}
	for _, character := range value {
		if !unicode.IsGraphic(character) || unicode.IsSpace(character) {
			return Commit{}, fmt.Errorf("%w: commit %q has a character that is not printable", ErrInvalidPleading, value)
		}
	}
	return Commit{value: value}, nil
}

func (commit Commit) String() string { return commit.value }

func (commit Commit) IsZero() bool { return commit.value == "" }

func (commit Commit) Equal(other Commit) bool { return commit.value == other.value }
