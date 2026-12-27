package sendtoserver_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

const (
	projectID  = "550e8400-e29b-41d4-a716-446655440000"
	caseFileID = "660e8400-e29b-41d4-a716-446655440000"
)

var startedAt = time.Date(2026, time.June, 1, 10, 30, 0, 0, time.UTC)

var errServer = errors.New("server unavailable")

type fakeServer struct {
	mu            sync.Mutex
	calls         []string
	found         bool
	defaultBranch string
	hasGate       bool
	failAt        map[string]error
	judgement     sendtoserver.Judgement
	created       []string
	adopted       []sendtoserver.Gate
	ingested      []evidencedto.Evidence
	reported      []sendtoserver.Report
	uploaded      [][]sendtoserver.SourceFile
	uploadedTo    []string
	uploadFails   map[int]error
	uploadFailed  [][]sendtoserver.SourceFile
	filings       []sendtoserver.PleadingFiling
	opened        []string
	scopes        []*sendtoserver.RunScope
}

func newFakeServer() *fakeServer {
	return &fakeServer{
		found:         true,
		defaultBranch: "main",
		failAt:        map[string]error{},
		judgement:     sendtoserver.Judgement{Verdict: sendtoserver.Verdict{Outcome: "pass"}},
	}
}

func (s *fakeServer) record(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
	return s.failAt[name]
}

func (s *fakeServer) FindProject(_ context.Context, key string) (sendtoserver.ProjectInfo, error) {
	if err := s.record("find"); err != nil {
		return sendtoserver.ProjectInfo{}, err
	}
	if !s.found {
		return sendtoserver.ProjectInfo{}, fmt.Errorf("project %s: %w", key, sendtoserver.ErrProjectNotFound)
	}
	return sendtoserver.ProjectInfo{ID: projectID, DefaultBranch: s.defaultBranch, HasGate: s.hasGate}, nil
}

func (s *fakeServer) CreateProject(_ context.Context, key, name, targetPattern, defaultBranch string) (sendtoserver.ProjectInfo, error) {
	if err := s.record("create"); err != nil {
		if errors.Is(err, sendtoserver.ErrProjectAlreadyExists) {
			s.found = true
		}
		return sendtoserver.ProjectInfo{}, err
	}
	s.mu.Lock()
	s.created = append(s.created, key+"|"+name+"|"+targetPattern+"|"+defaultBranch)
	s.mu.Unlock()
	return sendtoserver.ProjectInfo{ID: projectID, DefaultBranch: defaultBranch}, nil
}

func (s *fakeServer) AdoptGate(_ context.Context, _ string, gate sendtoserver.Gate) error {
	if err := s.record("adopt"); err != nil {
		return err
	}
	s.mu.Lock()
	s.adopted = append(s.adopted, gate)
	s.mu.Unlock()
	return nil
}

func (s *fakeServer) OpenCaseFile(_ context.Context, projectID, commitSHA, branch string, startedAt time.Time, fresh bool, scope *sendtoserver.RunScope) (string, error) {
	if err := s.record("open"); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.scopes = append(s.scopes, scope)
	s.opened = append(s.opened, fmt.Sprintf("%s|%s|%s|%s|%t", projectID, commitSHA, branch, startedAt.Format(time.RFC3339), fresh))
	s.mu.Unlock()
	return caseFileID, nil
}

func (s *fakeServer) IngestEvidence(_ context.Context, _ string, evidence evidencedto.Evidence) error {
	if err := s.record("ingest"); err != nil {
		return err
	}
	s.mu.Lock()
	s.ingested = append(s.ingested, evidence)
	s.mu.Unlock()
	return nil
}

func (s *fakeServer) Finalize(_ context.Context, _ string, report sendtoserver.Report) (sendtoserver.Judgement, error) {
	if err := s.record("finalize"); err != nil {
		return sendtoserver.Judgement{}, err
	}
	s.mu.Lock()
	s.reported = append(s.reported, report)
	s.mu.Unlock()
	return s.judgement, nil
}

func (s *fakeServer) UploadSource(_ context.Context, caseFile string, files []sendtoserver.SourceFile) error {
	if err := s.record("upload"); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	attempt := len(s.uploaded) + len(s.uploadFailed)
	if err, fails := s.uploadFails[attempt]; fails {
		s.uploadFailed = append(s.uploadFailed, files)
		return err
	}
	s.uploaded = append(s.uploaded, files)
	s.uploadedTo = append(s.uploadedTo, caseFile)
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

type directoryReader struct{}

func (directoryReader) ReadSource(workspace, path string) ([]byte, error) {
	content, err := os.ReadFile(filepath.Join(workspace, path))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return content, nil
}
