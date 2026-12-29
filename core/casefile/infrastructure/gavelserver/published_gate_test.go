package gavelserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelserver"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
)

var _ preparegate.GateSource = (*gavelserver.Client)(nil)

func ptr[T any](value T) *T { return &value }

func rulePerStrategy() map[string]sendtoserver.GateRule {
	return map[string]sendtoserver.GateRule{
		gatepolicy.StrategyZeroTolerance:      {Subtype: "secrets", Strategy: gatepolicy.StrategyZeroTolerance, MinResolved: ptr(1)},
		gatepolicy.StrategyCountBySeverity:    {Subtype: "code_quality", Strategy: gatepolicy.StrategyCountBySeverity, Thresholds: map[string]float64{"maxError": 0, "maxWarning": 500, "maxNote": 7}, MinResolved: ptr(2)},
		gatepolicy.StrategyMinPercentage:      {Subtype: "coverage", Strategy: gatepolicy.StrategyMinPercentage, Thresholds: map[string]float64{"min": 80.5}, MinDelta: ptr(-1.5)},
		gatepolicy.StrategyForbiddenList:      {Subtype: "license", Strategy: gatepolicy.StrategyForbiddenList, Forbidden: []string{"GPL-3.0", "AGPL-3.0"}},
		gatepolicy.StrategyMaxViolations:      {Subtype: "architecture", Strategy: gatepolicy.StrategyMaxViolations, Thresholds: map[string]float64{"max": 3}, MinResolved: ptr(1)},
		gatepolicy.StrategyMinNewCodeCoverage: {Subtype: "new_code_coverage", Strategy: gatepolicy.StrategyMinNewCodeCoverage, Thresholds: map[string]float64{"min": 70}},
	}
}

func publishedAs(t *testing.T, sent sendtoserver.Gate) []map[string]any {
	t.Helper()
	var posted map[string]any
	srv := jsonServer(t, func(_ *http.Request, body map[string]any) (int, any) {
		posted = body
		return http.StatusCreated, map[string]any{}
	})
	defer srv.Close()
	require.NoError(t, clientOf(t, srv).AdoptGate(context.Background(), "core", sent))
	raw, err := json.Marshal(posted["rules"])
	require.NoError(t, err)
	var rules []map[string]any
	require.NoError(t, json.Unmarshal(raw, &rules))
	for _, rule := range rules {
		rule["strategy_type"] = rule["strategy"].(map[string]any)["type"]
	}
	return rules
}

func TestPublishedGate_GivesBackTheRulesOfEveryStrategyAsTheyWereSent(t *testing.T) {
	samples := rulePerStrategy()
	for _, strategy := range (gatepolicy.Vocabulary{}).Strategies() {
		require.Contains(t, samples, strategy, "a strategy was added to the gate: add a sample of it here and teach the client to read it")
	}
	var sent sendtoserver.Gate
	for _, strategy := range (gatepolicy.Vocabulary{}).Strategies() {
		sent.Rules = append(sent.Rules, samples[strategy])
	}
	rules := publishedAs(t, sent)
	sent.Decided = true
	srv := jsonServer(t, func(req *http.Request, _ map[string]any) (int, any) {
		assert.Equal(t, "/api/v1/projects/core", req.URL.Path)
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_rules"] = rules
		return http.StatusOK, payload
	})
	defer srv.Close()

	read, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.NoError(t, err)
	assert.Equal(t, sent, read)
}

func TestPublishedGate_ARuleWithoutOptionsKeepsThemUnset(t *testing.T) {
	rules := publishedAs(t, sendtoserver.Gate{Rules: []sendtoserver.GateRule{{Subtype: "secrets", Strategy: gatepolicy.StrategyZeroTolerance}}})
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_rules"] = rules
		return http.StatusOK, payload
	})
	defer srv.Close()

	read, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.NoError(t, err)
	require.Len(t, read.Rules, 1)
	assert.Nil(t, read.Rules[0].MinResolved)
	assert.Nil(t, read.Rules[0].MinDelta)
}

func TestPublishedGate_AProjectWithoutRulesHasAnEmptyGate(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000001", "main")
	})
	defer srv.Close()

	read, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.NoError(t, err)
	assert.Empty(t, read.Rules)
}

func TestPublishedGate_AGateEmptiedOnPurposeIsTheGateOfTheServer(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_decided"] = true
		return http.StatusOK, payload
	})
	defer srv.Close()

	read, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.NoError(t, err)
	assert.Empty(t, read.Rules)
	assert.True(t, read.Decided)
}

func TestPublishedGate_RulesOfAServerThatDoesNotSayItDecidedStillCount(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_rules"] = publishedAs(t, sendtoserver.Gate{Rules: []sendtoserver.GateRule{rulePerStrategy()[gatepolicy.StrategyZeroTolerance]}})
		return http.StatusOK, payload
	})
	defer srv.Close()

	read, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.NoError(t, err)
	assert.True(t, read.Decided)
}

func TestPublishedGate_ANotFoundThatIsNotTheAPIsIsAServerThatCouldNotBeRead(t *testing.T) {
	for name, answer := range notTheAPIsNotFound {
		t.Run(name, func(t *testing.T) {
			srv := answeringWith(t, http.StatusNotFound, answer.contentType, answer.body)
			defer srv.Close()

			_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

			require.Error(t, err)
			require.NotErrorIs(t, err, preparegate.ErrProjectNotOnServer)
			assert.Contains(t, err.Error(), srv.URL+"/api/v1/projects/core")
		})
	}
}

func TestPublishedGate_AMissingProjectIsNotOnTheServer(t *testing.T) {
	srv := theAPIsNotFound(t)
	defer srv.Close()

	_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.ErrorIs(t, err, preparegate.ErrProjectNotOnServer)
}

func TestPublishedGate_AnyOtherStatusIsAFailure(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
			return status, map[string]any{"title": "no"}
		})

		_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")
		srv.Close()

		require.Error(t, err)
		require.NotErrorIs(t, err, preparegate.ErrProjectNotOnServer)
	}
}

func TestPublishedGate_ARuleThisClientDoesNotKnowAsksToUpdateTheCLI(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_rules"] = []map[string]any{{
			"subtype": "coverage", "strategy_type": "percentile_of_lines",
			"strategy": map[string]any{"type": "percentile_of_lines"},
		}}
		return http.StatusOK, payload
	})
	defer srv.Close()

	_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.ErrorIs(t, err, preparegate.ErrUnknownRule)
	assert.Contains(t, err.Error(), "percentile_of_lines")
	assert.Contains(t, err.Error(), "update the gavel CLI")
}

func TestPublishedGate_AServerThatDoesNotPublishTheThresholdsAsksToUpdateTheServer(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		return http.StatusOK, projectPayload("00000000-0000-0000-0000-000000000001", "main",
			map[string]any{"subtype": "coverage", "strategy_type": "min_percentage"})
	})
	defer srv.Close()

	_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.ErrorIs(t, err, preparegate.ErrGateNotPublished)
	assert.Contains(t, err.Error(), "update the server")
}

func TestPublishedGate_AStrategyWithoutItsPayloadIsUnreadable(t *testing.T) {
	srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
		payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
		payload["quality_gate_rules"] = []map[string]any{{
			"subtype": "coverage", "strategy_type": "min_percentage",
			"strategy": map[string]any{"type": "min_percentage"},
		}}
		return http.StatusOK, payload
	})
	defer srv.Close()

	_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

	require.ErrorIs(t, err, preparegate.ErrGateNotPublished)
}

func TestPublishedGate_AStrategyWithAParameterThatWasNotPublishedIsUnreadable(t *testing.T) {
	strategies := map[string]map[string]any{
		"min_percentage":        {"type": "min_percentage", "min_percentage": map[string]any{}},
		"min_new_code_coverage": {"type": "min_new_code_coverage", "min_new_code_coverage": map[string]any{}},
		"max_violations":        {"type": "max_violations", "max_violations": map[string]any{}},
		"count_by_severity": {"type": "count_by_severity",
			"count_by_severity": map[string]any{"max_error": 0, "max_warning": 0}},
	}
	for name, strategy := range strategies {
		t.Run(name, func(t *testing.T) {
			srv := jsonServer(t, func(_ *http.Request, _ map[string]any) (int, any) {
				payload := projectPayload("00000000-0000-0000-0000-000000000001", "main")
				payload["quality_gate_rules"] = []map[string]any{{"subtype": "coverage", "strategy_type": name, "strategy": strategy}}
				return http.StatusOK, payload
			})
			defer srv.Close()

			_, err := clientOf(t, srv).PublishedGate(context.Background(), "core")

			require.ErrorIs(t, err, preparegate.ErrGateNotPublished)
			assert.Contains(t, err.Error(), name)
		})
	}
}
