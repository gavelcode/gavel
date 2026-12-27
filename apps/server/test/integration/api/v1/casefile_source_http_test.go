package v1integration_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func upload(files ...string) string {
	entries := make([]string, 0, len(files)/2)
	for index := 0; index+1 < len(files); index += 2 {
		entries = append(entries, fmt.Sprintf(`{"path":%q,"content":%q}`, files[index], files[index+1]))
	}
	return `{"files":[` + strings.Join(entries, ",") + `]}`
}

func TestTheSourceOfARunIsStoredAndReadBack(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")

	stored := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload("./src/main.go", "package main\n"))
	read := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=src/main.go", "")

	require.Equal(t, http.StatusNoContent, stored.Code, stored.Body.String())
	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	assert.JSONEq(t, `{"content":"package main\n","coverage":null}`, read.Body.String())
}

func TestTheSourceOfARunKeepsTheLastUploadOfAFile(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")
	for _, content := range []string{"first judging", "second judging"} {
		stored := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload("a.go", content))
		require.Equal(t, http.StatusNoContent, stored.Code, stored.Body.String())
	}

	read := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=a.go", "")

	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	assert.Contains(t, read.Body.String(), "second judging")
}

func TestUploadingSourceRefusesTheWholeRequestWhenOnePathIsNotAcceptable(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")

	refused := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload("ok.go", "x", "../escape.go", "y"))
	read := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=ok.go", "")

	require.Equal(t, http.StatusBadRequest, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "../escape.go")
	assert.Equal(t, http.StatusNotFound, read.Code)
}

func TestUploadingSourceRefusesNoFilesAndMoreThanFiveHundred(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")
	many := make([]string, 0, 1202)
	for index := range 601 {
		many = append(many, fmt.Sprintf("f%03d.go", index), "x")
	}

	none := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", `{"files":[]}`)
	tooMany := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload(many...))
	limit := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload(many[:1000]...))

	assert.Equal(t, http.StatusBadRequest, none.Code, none.Body.String())
	assert.Equal(t, http.StatusBadRequest, tooMany.Code, tooMany.Body.String())
	assert.Equal(t, http.StatusNoContent, limit.Code, limit.Body.String())
}

func TestTheSourceOfACaseFileThatDoesNotExistIsNotFound(t *testing.T) {
	server := serverOverPostgres(t)
	missing := uuid.NewString()

	stored := server.send(t, http.MethodPost, "/casefiles/"+missing+"/source", upload("a.go", "x"))
	read := server.send(t, http.MethodGet, "/casefiles/"+missing+"/source?path=a.go", "")

	assert.Equal(t, http.StatusNotFound, stored.Code, stored.Body.String())
	assert.Equal(t, http.StatusNotFound, read.Code, read.Body.String())
}

func TestReadingSourceNeedsAPathThatIsAcceptableAndAFileThatWasStored(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")

	noPath := server.send(t, http.MethodGet, "/casefiles/"+run+"/source", "")
	outside := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=/etc/passwd", "")
	notStored := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=a.go", "")

	assert.Equal(t, http.StatusBadRequest, noPath.Code)
	assert.Equal(t, http.StatusBadRequest, outside.Code)
	assert.Equal(t, http.StatusNotFound, notStored.Code)
}

func TestTheOldRoutesOfTheSourceAreGone(t *testing.T) {
	server := serverOverPostgres(t)

	read := server.send(t, http.MethodGet, "/projects/p/source?commit=abc&path=a.go", "")
	stored := server.send(t, http.MethodPost, "/projects/p/source", `{"commit":"abc","files":[{"path":"a.go","content":"x"}]}`)

	assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, read.Code)
	assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, stored.Code)
}

func TestTheSourceOfARunNeedsASession(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")

	read := server.sendWithoutASession(t, http.MethodGet, "/casefiles/"+run+"/source?path=a.go")

	assert.Equal(t, http.StatusUnauthorized, read.Code, read.Body.String())
}

func TestTheSourceOfAJudgedRunIsNotChanged(t *testing.T) {
	server := serverOverPostgres(t)
	run := server.openRun(t, "abc123")
	stored := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload("a.go", "judged with this"))
	require.Equal(t, http.StatusNoContent, stored.Code, stored.Body.String())
	evidence := server.send(t, http.MethodPost, "/casefiles/"+run+"/evidence", `{"subtype":"code_quality","source":"golangci-lint","collected_at":"2026-06-06T09:00:00Z","findings":[]}`)
	require.Equal(t, http.StatusCreated, evidence.Code, evidence.Body.String())
	judged := server.send(t, http.MethodPost, "/casefiles/"+run+"/finalize", `{"tests":"passed"}`)
	require.Equal(t, http.StatusOK, judged.Code, judged.Body.String())

	refused := server.send(t, http.MethodPost, "/casefiles/"+run+"/source", upload("a.go", "changed after", "b.go", "added after"))
	read := server.send(t, http.MethodGet, "/casefiles/"+run+"/source?path=a.go", "")

	require.Equal(t, http.StatusConflict, refused.Code, refused.Body.String())
	assert.Contains(t, refused.Body.String(), "already judged")
	assert.Contains(t, read.Body.String(), "judged with this")
}
