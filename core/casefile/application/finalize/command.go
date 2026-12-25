package finalize

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/circumstances"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
)

type Reported struct {
	Tests       string
	CoverageGap string
	NewCodeGap  bool
}

type Command struct {
	tenantID           tenant.TenantID
	caseFileID         casefilevo.CaseFileID
	circumstance       circumstances.Circumstances
	withoutBaseline    bool
	fileCoverage       []standing.FileCoverage
	coverageUnmeasured bool
}

type Option func(*Command)

func OverPartOfTheProject() Option {
	return func(c *Command) { c.circumstance = c.circumstance.OverPartOfTheProject() }
}

func OnTheEvidenceAtHand() Option {
	return func(c *Command) { c.circumstance = c.circumstance.OnTheEvidenceAtHand() }
}

func WithoutBaseline() Option {
	return func(c *Command) { c.withoutBaseline = true }
}

func WithFileCoverage(files []standing.FileCoverage) Option {
	return func(c *Command) { c.fileCoverage = files }
}

func WithUnmeasuredCoverage() Option {
	return func(c *Command) { c.coverageUnmeasured = true }
}

func NewCommand(rawTenantID, rawCaseFileID string, reported Reported, opts ...Option) (Command, error) {
	if strings.TrimSpace(rawTenantID) == "" {
		return Command{}, fmt.Errorf("%w: tenantID must not be empty", ErrInvalidCommand)
	}
	tenantID, err := tenant.ParseTenantID(rawTenantID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: tenant id: %w", ErrInvalidCommand, err)
	}
	if strings.TrimSpace(rawCaseFileID) == "" {
		return Command{}, fmt.Errorf("%w: caseFileID must not be empty", ErrInvalidCommand)
	}
	caseFileID, err := casefilevo.ParseCaseFileID(rawCaseFileID)
	if err != nil {
		return Command{}, fmt.Errorf("%w: case file id: %w", ErrInvalidCommand, err)
	}
	circumstance, err := circumstancesOf(reported)
	if err != nil {
		return Command{}, err
	}
	cmd := Command{tenantID: tenantID, caseFileID: caseFileID, circumstance: circumstance}
	for _, opt := range opts {
		opt(&cmd)
	}
	return cmd, nil
}

func circumstancesOf(reported Reported) (circumstances.Circumstances, error) {
	circumstance := circumstances.New()
	switch reported.Tests {
	case "passed":
		circumstance = circumstance.WithTests(casefilevo.TestsPassed)
	case "failed":
		circumstance = circumstance.WithTests(casefilevo.TestsFailed)
	case "incomplete":
		circumstance = circumstance.WithTests(casefilevo.TestsIncomplete)
	case "not_run":
	default:
		return circumstances.Circumstances{}, fmt.Errorf("%w: tests must be one of passed, failed, incomplete, not_run, got %q", ErrInvalidCommand, reported.Tests)
	}
	switch reported.CoverageGap {
	case "":
	case "tests_failed":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageTestsFailed)
	case "no_tests":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageNoTests)
	case "no_data":
		circumstance = circumstance.WithoutCoverage(casefilevo.CoverageNoData)
	default:
		return circumstances.Circumstances{}, fmt.Errorf("%w: coverage_gap must be one of tests_failed, no_tests, no_data, got %q", ErrInvalidCommand, reported.CoverageGap)
	}
	if reported.NewCodeGap {
		circumstance = circumstance.WithoutNewCodeCoverage(casefilevo.CoverageNewCodeUndetermined)
	}
	return circumstance, nil
}

func (c Command) TenantID() tenant.TenantID         { return c.tenantID }
func (c Command) CaseFileID() casefilevo.CaseFileID { return c.caseFileID }

func (c Command) circumstances() circumstances.Circumstances { return c.circumstance }

func (c Command) recordsBaseline() bool {
	return !c.withoutBaseline && c.circumstance.WhatWasSeenMayBecomeTheBaseline()
}

func (c Command) baselineOptions() []recordbaseline.Option {
	opts := []recordbaseline.Option{recordbaseline.WithFileCoverage(c.fileCoverage)}
	if c.coverageUnmeasured {
		opts = append(opts, recordbaseline.WithUnmeasuredCoverage())
	}
	return opts
}

func (r Reported) CoverageUnmeasured() bool {
	return r.CoverageGap != ""
}
