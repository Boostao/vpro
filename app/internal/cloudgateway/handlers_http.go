package cloudgateway

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/boostao/vpro/app/internal/cloudsync"
)

var sqliteFileMagic = []byte("SQLite format 3\x00")

var errUploadTooLarge = errors.New("uploaded payload exceeds size limit")

func (s *Server) decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) bool {
	if r.Body == nil {
		if allowEmpty {
			return true
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Request body is required.")
		return false
	}
	limited := http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Request body exceeds size limit.")
			return false
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to read request body.")
		return false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return true
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Request JSON body is required.")
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid JSON request body.")
		return false
	}
	return true
}

type streamedMultipartForm struct {
	values map[string][]string
	files  map[string][]string // field name -> spilled temp file path inside s.tempDir
}

func (f *streamedMultipartForm) removeAll() {
	if f == nil {
		return
	}
	for _, paths := range f.files {
		for _, p := range paths {
			_ = os.Remove(p)
		}
	}
}

func (s *Server) parseMultipartRequest(w http.ResponseWriter, r *http.Request, maxBytes int64) (*streamedMultipartForm, func(), bool) {
	if !isMultipartRequest(r) {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Expected multipart/form-data request.")
		return nil, nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Invalid multipart/form-data body.")
		return nil, nil, false
	}

	form := &streamedMultipartForm{
		values: map[string][]string{},
		files:  map[string][]string{},
	}
	cleanup := func() {
		form.removeAll()
	}
	handleReadErr := func(err error) {
		cleanup()
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Multipart upload exceeds size limit.")
			return
		}
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to parse multipart upload.")
	}

	var valueBytesUsed int64
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			handleReadErr(err)
			return nil, nil, false
		}
		name := part.FormName()
		if name == "" {
			_ = part.Close()
			continue
		}
		if part.FileName() == "" {
			remaining := multipartMemLimitBytes - valueBytesUsed
			if remaining < 0 {
				remaining = 0
			}
			raw, readErr := io.ReadAll(io.LimitReader(part, remaining+1))
			_ = part.Close()
			if readErr != nil {
				handleReadErr(readErr)
				return nil, nil, false
			}
			if int64(len(raw)) > remaining {
				cleanup()
				s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, "Multipart metadata field exceeds size limit.")
				return nil, nil, false
			}
			valueBytesUsed += int64(len(raw))
			form.values[name] = append(form.values[name], string(raw))
			continue
		}

		// Spill uploaded file parts directly into s.tempDir instead of os.TempDir().
		tmpFile, tmpErr := os.CreateTemp(s.tempDir, "vpro-mp-*.part")
		if tmpErr != nil {
			_ = part.Close()
			cleanup()
			s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to allocate temporary upload storage.")
			return nil, nil, false
		}
		tmpPath := tmpFile.Name()
		_ = tmpFile.Chmod(0o600)
		form.files[name] = append(form.files[name], tmpPath)

		_, copyErr := io.Copy(tmpFile, part)
		closeErr := tmpFile.Close()
		_ = part.Close()
		if copyErr != nil {
			handleReadErr(copyErr)
			return nil, nil, false
		}
		if closeErr != nil {
			cleanup()
			s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to finalize temporary upload part.")
			return nil, nil, false
		}
	}

	return form, cleanup, true
}

func (s *Server) materializeUploadedSQLite(w http.ResponseWriter, srcPath string, prefix string, maxUncompressed int64) (string, bool) {
	src, err := os.Open(srcPath)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Unable to read uploaded database file.")
		return "", false
	}
	defer src.Close()

	br := bufio.NewReaderSize(src, 64<<10)
	peek, err := br.Peek(2)
	if err != nil && !errors.Is(err, io.EOF) {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database file is empty or unreadable.")
		return "", false
	}
	if len(peek) < 2 {
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database file is empty.")
		return "", false
	}

	var reader io.Reader = br
	var gz *gzip.Reader
	if peek[0] == 0x1f && peek[1] == 0x8b {
		gz, err = gzip.NewReader(br)
		if err != nil {
			s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded file has invalid gzip framing.")
			return "", false
		}
		defer gz.Close()
		reader = gz
	}

	tmpPath, err := s.newTempSQLitePath(prefix)
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to allocate temporary storage for upload.")
		return "", false
	}
	outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to create temporary upload file.")
		return "", false
	}

	header := make([]byte, len(sqliteFileMagic))
	if _, err := io.ReadFull(reader, header); err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database is not a valid SQLite 3 file.")
		return "", false
	}
	if !bytes.Equal(header, sqliteFileMagic) {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database is not a valid SQLite 3 file.")
		return "", false
	}
	if _, err := outFile.Write(header); err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to write temporary upload file.")
		return "", false
	}

	remainingCap := maxUncompressed - int64(len(header))
	written, err := io.Copy(outFile, io.LimitReader(reader, remainingCap+1))
	if err != nil {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusBadRequest, ErrCodeBadRequest, "Uploaded database stream ended unexpectedly or failed decompression.")
		return "", false
	}
	if written > remainingCap {
		_ = outFile.Close()
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusRequestEntityTooLarge, ErrCodePayloadTooLarge, errUploadTooLarge.Error())
		return "", false
	}
	if err := outFile.Close(); err != nil {
		removeSQLiteTempFile(tmpPath)
		s.writeError(w, http.StatusInternalServerError, ErrCodeInternalError, "Unable to finalize temporary upload file.")
		return "", false
	}
	return tmpPath, true
}

func (s *Server) newTempSQLitePath(prefix string) (string, error) {
	f, err := os.CreateTemp(s.tempDir, prefix+"*.db")
	if err != nil {
		return "", err
	}
	p := f.Name()
	_ = f.Chmod(0o600)
	if err := f.Close(); err != nil {
		_ = os.Remove(p)
		return "", err
	}
	return p, nil
}

func removeSQLiteTempFile(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
}

func setStandardsHeaders(w http.ResponseWriter, info cloudsync.StandardsCurrentInfo) {
	if info.VListsSHA256 != "" {
		w.Header().Set("ETag", fmt.Sprintf("%q", info.VListsSHA256))
		w.Header().Set("X-VPro-SHA256", info.VListsSHA256)
	}
	if info.ReleaseID != "" {
		w.Header().Set("X-VPro-Release-Id", info.ReleaseID)
	}
	if info.BECVersion != "" {
		w.Header().Set("X-VPro-BEC-Version", info.BECVersion)
	}
	if info.TaxonomyVersion != "" {
		w.Header().Set("X-VPro-Taxonomy-Version", info.TaxonomyVersion)
	}
}

func ifNoneMatchMatches(headerVal, sha256Hex string) bool {
	sha := strings.TrimSpace(sha256Hex)
	raw := strings.TrimSpace(headerVal)
	if sha == "" || raw == "" {
		return false
	}
	for _, token := range strings.Split(raw, ",") {
		t := strings.TrimSpace(token)
		if t == "*" {
			return true
		}
		t = strings.TrimPrefix(t, "W/")
		t = strings.Trim(t, `"`)
		if strings.EqualFold(t, sha) {
			return true
		}
	}
	return false
}

func isMultipartRequest(r *http.Request) bool {
	ct := strings.TrimSpace(r.Header.Get("Content-Type"))
	if ct == "" {
		return false
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return false
	}
	return strings.EqualFold(mediaType, "multipart/form-data")
}

func firstFormValue(form *streamedMultipartForm, key string) string {
	if form == nil {
		return ""
	}
	vals := form.values[key]
	if len(vals) == 0 {
		return ""
	}
	return vals[0]
}

func firstFormFile(form *streamedMultipartForm, key string) string {
	if form == nil {
		return ""
	}
	files := form.files[key]
	if len(files) == 0 {
		return ""
	}
	return files[0]
}

func parseOptionalLimit(w http.ResponseWriter, raw string, defaultVal, maxVal int) (int, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultVal, true
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 0 {
		// Delegate formatting to standard error shape without leaking internals.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(errorEnvelope{
			Error: "Query parameter 'limit' must be a non-negative integer.",
			Code:  ErrCodeBadRequest,
		})
		return 0, false
	}
	if maxVal > 0 && n > maxVal {
		n = maxVal
	}
	return n, true
}

func sanitizeFilenameToken(name string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(name) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "subset"
	}
	return b.String()
}
