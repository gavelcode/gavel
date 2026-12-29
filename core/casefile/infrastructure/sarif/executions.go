package sarif

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
)

const (
	unknownTool  = "unknown"
	errorLevel   = "error"
	warningLevel = "warning"

	maxNamedNotifications = 3

	undescribedProblem = "analyzer reported a problem without describing it"
)

func (*Parser) ParseToolExecutions(data []byte) ([]evidencedto.ToolFailure, error) {
	if len(data) == 0 {
		return nil, nil
	}

	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDecodeSARIF, err)
	}

	var failures []evidencedto.ToolFailure
	for _, currentRun := range doc.Runs {
		toolName := currentRun.Tool.Driver.Name
		if strings.TrimSpace(toolName) == "" {
			toolName = unknownTool
		}
		for _, inv := range currentRun.Invocations {
			if inv.ExecutionSuccessful {
				if reason := degradedReason(inv); reason != "" {
					failures = append(failures, evidencedto.ToolFailure{
						Tool:     toolName,
						Reason:   reason,
						Degraded: true,
					})
				}
				continue
			}
			if isConfigurationOnly(inv) {
				continue
			}
			failures = append(failures, evidencedto.ToolFailure{
				Tool:   toolName,
				Reason: invocationReason(inv),
			})
		}
	}
	return failures, nil
}

func degradedReason(inv invocation) string {
	var texts []string
	reported := false
	for _, note := range inv.ToolExecutionNotifications {
		if !makesIncomplete(note.Level) {
			continue
		}
		reported = true
		if text := strings.TrimSpace(note.Message.Text); text != "" {
			texts = append(texts, text)
		}
	}
	for _, note := range inv.ToolConfigurationNotifications {
		if !strings.EqualFold(strings.TrimSpace(note.Level), errorLevel) {
			continue
		}
		reported = true
		if text := strings.TrimSpace(note.Message.Text); text != "" {
			texts = append(texts, text)
		}
	}
	if len(texts) == 0 {
		if reported {
			return undescribedProblem
		}
		return ""
	}
	return namedlist.New(texts).Distinct().Summary(maxNamedNotifications, "; ")
}

func makesIncomplete(level string) bool {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", warningLevel, errorLevel:
		return true
	default:
		return false
	}
}

func isConfigurationOnly(inv invocation) bool {
	if len(inv.ToolExecutionNotifications) > 0 || len(inv.ToolConfigurationNotifications) == 0 {
		return false
	}
	return !hasErrorNotification(inv.ToolConfigurationNotifications)
}

func hasErrorNotification(notes []notification) bool {
	for _, note := range notes {
		if strings.EqualFold(strings.TrimSpace(note.Level), errorLevel) {
			return true
		}
	}
	return false
}

func invocationReason(inv invocation) string {
	reasons := make([]string, 0, len(inv.ToolExecutionNotifications)+len(inv.ToolConfigurationNotifications))
	reasons = appendNotificationTexts(reasons, inv.ToolExecutionNotifications)
	reasons = appendNotificationTexts(reasons, inv.ToolConfigurationNotifications)
	if len(reasons) == 0 {
		return "analyzer reported an unsuccessful run"
	}
	return namedlist.New(reasons).Distinct().Summary(maxNamedNotifications, "; ")
}

func appendNotificationTexts(reasons []string, notes []notification) []string {
	for _, note := range notes {
		if text := strings.TrimSpace(note.Message.Text); text != "" {
			reasons = append(reasons, text)
		}
	}
	return reasons
}
