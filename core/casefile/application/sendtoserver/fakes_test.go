package sendtoserver_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

const (
	projectID  = "550e8400-e29b-41d4-a716-446655440000"
	caseFileID = "660e8400-e29b-41d4-a716-446655440000"
)

var errServer = errors.New("server unavailable")

type fakeServer struct {
	mu          sync.Mutex
	calls       []string
	found       bool
	failAt      map[string]error
	failSubtype map[string]error
	created     []string
	ingested    []evidencedto.Evidence
	finalized   []sendtoserver.Verdict
	counters    []sendtoserver.Counters
	uploaded    [][]sendtoserver.SourceFile
	filings     []sendtoserver.PleadingFiling
	opened      []string
}

func newFakeServer() *fakeServer {
	return &fakeServer{found: true, failAt: map[string]error{}, failSubtype: map[string]error{}}
}

func (s *fakeServer) record(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
	return s.failAt[name]
}

func (s *fakeServer) FindProject(_ context.Context, key string) (string, error) {
	if err := s.record("find"); err != nil {
		return "", err
	}
	if !s.found {
		return "", fmt.Errorf("project %s: not found", key)
	}
	return projectID, nil
}

func (s *fakeServer) CreateProject(_ context.Context, key, name, targetPattern string) (string, error) {
	if err := s.record("create"); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.created = append(s.created, key+"|"+name+"|"+targetPattern)
	s.mu.Unlock()
	return projectID, nil
}

func (s *fakeServer) OpenCaseFile(_ context.Context, id, commitSHA, branch string) (string, error) {
	if err := s.record("open"); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.opened = append(s.opened, id+"|"+commitSHA+"|"+branch)
	s.mu.Unlock()
	return caseFileID, nil
}

func (s *fakeServer) IngestEvidence(_ context.Context, id string, evidence evidencedto.Evidence) error {
	if err := s.record("ingest"); err != nil {
		return err
	}
	s.mu.Lock()
	s.ingested = append(s.ingested, evidence)
	s.mu.Unlock()
	return s.failSubtype[evidence.Subtype]
}

func (s *fakeServer) Finalize(_ context.Context, _ string, verdict sendtoserver.Verdict, counters sendtoserver.Counters) error {
	if err := s.record("finalize"); err != nil {
		return err
	}
	s.mu.Lock()
	s.finalized = append(s.finalized, verdict)
	s.counters = append(s.counters, counters)
	s.mu.Unlock()
	return nil
}

func (s *fakeServer) UploadSource(_ context.Context, _, _ string, files []sendtoserver.SourceFile) error {
	if err := s.record("upload"); err != nil {
		return err
	}
	s.mu.Lock()
	s.uploaded = append(s.uploaded, files)
	s.mu.Unlock()
	return nil
}

func (s *fakeServer) FilePleading(_ context.Context, filing sendtoserver.PleadingFiling) error {
	if err := s.record("pleading"); err != nil {
		return err
	}
	s.mu.Lock()
	s.filings = append(s.filings, filing)
	s.mu.Unlock()
	return nil
}

type recordingFindingsParser struct {
	data    [][]byte
	results []parsefind.Parsed
	err     error
}

func (p *recordingFindingsParser) Parse(_ context.Context, data []byte) ([]parsefind.Parsed, error) {
	p.data = append(p.data, data)
	return p.results, p.err
}

type recordingCoverageParser struct {
	data [][]byte
	err  error
}

func (p *recordingCoverageParser) Parse(_ context.Context, data []byte) (parsecov.Parsed, error) {
	p.data = append(p.data, data)
	return parsecov.Parsed{TotalLines: 10, CoveredLines: 5}, p.err
}

type directoryReader struct{}

func (directoryReader) ReadSource(workspace, path string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(workspace, path))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return content, nil
}
