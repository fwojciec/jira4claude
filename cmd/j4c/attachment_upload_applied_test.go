package main_test

import (
	"encoding/json"
	"testing"

	"github.com/fwojciec/jira4claude"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// jir-0z1l: an upload that Jira applied but whose answer could not be read
// is printed with what is known (the file's name and the bytes sent; no
// attachment ID or MIME type, which only the answer held) and fails with the
// answer's code and a message saying the write was applied, as issue create
// and issue comment do (jir-dqbz).

func unreadableUpload() error {
	return &jira4claude.UnreadableAnswerError{Err: &jira4claude.Error{
		Code:    jira4claude.EInternal,
		Message: `Jira accepted "a.txt" (HTTP 200), but its answer does not name the one attachment created`,
	}}
}

const appliedUpload = `attached "a.txt" to TEST-1, but Jira's answer could not be read, so its attachment ID is unknown ` +
	"(attachment list TEST-1 lists it); the write was applied, do not repeat it: " +
	`Jira accepted "a.txt" (HTTP 200), but its answer does not name the one attachment created`

func TestRun_AttachmentUploadAnswerUnreadable(t *testing.T) {
	t.Parallel()

	t.Run("one file: text prints its line without an ID and exits 7", func(t *testing.T) {
		t.Parallel()

		u := &uploader{fails: map[string]error{"a.txt": unreadableUpload()}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", localFile(t, t.TempDir(), "a.txt", "alpha"))

		assert.Equal(t, 7, res.code)
		assert.Equal(t, "\t5\t\ta.txt\n", res.stdout)
		assert.Equal(t, "[error] "+appliedUpload+"\n", res.stderr)
		assert.Equal(t, []string{"a.txt"}, u.names(), "sent once")
	})

	t.Run("one file: --json prints the result without an ID and exits 7", func(t *testing.T) {
		t.Parallel()

		u := &uploader{fails: map[string]error{"a.txt": unreadableUpload()}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "--json", "attachment", "upload", "TEST-1", localFile(t, t.TempDir(), "a.txt", "alpha"))

		assert.Equal(t, 7, res.code)
		assert.JSONEq(t, `{"key":"TEST-1","url":"https://test.atlassian.net/browse/TEST-1",
			"action":"attachment_added","changes":{},"attachments":[{"filename":"a.txt","size":5}]}`, res.stdout)
		var line map[string]any
		require.NoError(t, json.Unmarshal([]byte(res.stderr), &line), "stderr: %q", res.stderr)
		assert.Equal(t, map[string]any{"level": "error", "error": true, "code": "internal", "message": appliedUpload}, line)
	})

	t.Run("several files: the applied one is printed in its place and the others still sent", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		u := &uploader{fails: map[string]error{"a.txt": unreadableUpload()}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", a, b)

		assert.Equal(t, 7, res.code)
		assert.Equal(t, "\t5\t\ta.txt\n10002\t5\ttext/plain\tb.txt\n", res.stdout)
		assert.Equal(t,
			"[error] file \""+a+"\": "+appliedUpload+"\n"+
				"[error] 1 of 2 files was attached, but Jira's answer could not be read: \""+a+"\"; "+
				"the write was applied, do not repeat it\n",
			res.stderr)
		assert.Equal(t, []string{"a.txt", "b.txt"}, u.names())
	})

	t.Run("several files: --json lists the applied one without an ID", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		u := &uploader{fails: map[string]error{"a.txt": unreadableUpload()}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "--json", "attachment", "upload", "TEST-1", a, b)

		assert.Equal(t, 7, res.code)
		assert.JSONEq(t, `{"key":"TEST-1","url":"https://test.atlassian.net/browse/TEST-1",
			"action":"attachment_added","changes":{},"attachments":[
				{"filename":"a.txt","size":5},
				{"id":"10002","filename":"b.txt","mimeType":"text/plain","size":5}
			]}`, res.stdout)
		lines := stderrLines(t, res.stderr)
		require.Len(t, lines, 2)
		assert.Equal(t, "file \""+a+"\": "+appliedUpload, lines[0]["message"])
		assert.Equal(t, "1 of 2 files was attached, but Jira's answer could not be read: \""+a+"\"; "+
			"the write was applied, do not repeat it", lines[1]["message"])
	})

	t.Run("several files: an applied one and a failed one are told apart, the first outcome's code wins", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		c := localFile(t, dir, "c.txt", "charlie")
		u := &uploader{fails: map[string]error{
			"a.txt": &jira4claude.Error{Code: jira4claude.EValidation, Message: "too large"},
			"b.txt": unreadableUpload(),
		}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", a, b, c)

		assert.Equal(t, 1, res.code, "the code of the first failure, the validation error")
		assert.Equal(t, "\t5\t\tb.txt\n10003\t7\ttext/plain\tc.txt\n", res.stdout)
		assert.Equal(t,
			"[error] file \""+a+"\": too large\n"+
				"[error] file \""+b+"\": attached \"b.txt\" to TEST-1, but Jira's answer could not be read, so its attachment ID is unknown "+
				"(attachment list TEST-1 lists it); the write was applied, do not repeat it: "+
				"Jira accepted \"a.txt\" (HTTP 200), but its answer does not name the one attachment created\n"+
				"[error] could not upload 1 of 3 files: \""+a+"\"; "+
				"1 of 3 files was attached, but Jira's answer could not be read: \""+b+"\"; "+
				"the write was applied, do not repeat it\n",
			res.stderr)
	})

	t.Run("several files: an applied one first gives exit 7 before a later failure's code", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		u := &uploader{fails: map[string]error{
			"a.txt": unreadableUpload(),
			"b.txt": &jira4claude.Error{Code: jira4claude.EValidation, Message: "too large"},
		}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", a, b)

		assert.Equal(t, 7, res.code)
		assert.Equal(t, "\t5\t\ta.txt\n", res.stdout)
		assert.Contains(t, res.stderr, "[error] could not upload 1 of 2 files: \""+b+"\"; "+
			"1 of 2 files was attached, but Jira's answer could not be read: \""+a+"\"; the write was applied, do not repeat it\n")
	})

	t.Run("several files, all applied without an answer: the summary is plural", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		u := &uploader{fails: map[string]error{"a.txt": unreadableUpload(), "b.txt": unreadableUpload()}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", a, b)

		assert.Equal(t, 7, res.code)
		assert.Equal(t, "\t5\t\ta.txt\n\t5\t\tb.txt\n", res.stdout)
		assert.Contains(t, res.stderr, "[error] 2 of 2 files were attached, but Jira's answer could not be read: \""+a+"\", \""+b+"\"; "+
			"the writes were applied, do not repeat them\n")
	})

	// jir-zs5y: the status arrived, then the answer timed out. The file is
	// attached; the timeout still stops the run.
	t.Run("several files: an applied one whose answer timed out stops the run and is reported as attached", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		a := localFile(t, dir, "a.txt", "alpha")
		b := localFile(t, dir, "b.txt", "bravo")
		c := localFile(t, dir, "c.txt", "charlie")
		u := &uploader{fails: map[string]error{"a.txt": &jira4claude.UnreadableAnswerError{Err: &jira4claude.TimeoutError{Err: &jira4claude.Error{
			Code:    jira4claude.EInternal,
			Message: "the transfer stalled",
		}}}}}

		res := runCLI(t, attachmentDeps(t, u.service(t)), "attachment", "upload", "TEST-1", a, b, c)

		assert.Equal(t, 7, res.code)
		assert.Equal(t, "\t5\t\ta.txt\n", res.stdout)
		assert.Equal(t,
			"[error] file \""+a+"\": attached \"a.txt\" to TEST-1, but Jira's answer could not be read, so its attachment ID is unknown "+
				"(attachment list TEST-1 lists it); the write was applied, do not repeat it: the transfer stalled\n"+
				"[error] could not upload 2 of 3 files; stopped after a timeout, not tried: \""+b+"\", \""+c+"\"; "+
				"1 of 3 files was attached, but Jira's answer could not be read: \""+a+"\"; the write was applied, do not repeat it\n",
			res.stderr)
		assert.Equal(t, []string{"a.txt"}, u.names())
	})
}
