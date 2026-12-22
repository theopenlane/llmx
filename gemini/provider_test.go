package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/theopenlane/httpsling"
	"google.golang.org/genai"
	"google.golang.org/genproto/googleapis/rpc/code"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

var errTransport = errors.New("connection reset")

type fakeGemini struct {
	mu         sync.Mutex
	fileStates []string
	missing    bool
	calls      map[string]int
	lastBody   string
}

func (f *fakeGemini) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.calls == nil {
		f.calls = map[string]int{}
	}

	f.calls[r.Method+" "+r.URL.Path]++

	body, _ := io.ReadAll(r.Body)
	f.lastBody = string(body)

	w.Header().Set(httpsling.HeaderContentType, httpsling.ContentTypeJSON)

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/upload/v1beta/files":
		w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/upload-session/1")
		_, _ = io.WriteString(w, `{}`)
	case r.Method == http.MethodPost && r.URL.Path == "/upload-session/1":
		w.Header().Set("X-Goog-Upload-Status", "final")
		_, _ = io.WriteString(w, `{"file":{"name":"files/abc","state":"PROCESSING","mimeType":"application/pdf"}}`)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1beta/files/"):
		state := string(genai.FileStateActive)
		if len(f.fileStates) > 0 {
			state, f.fileStates = f.fileStates[0], f.fileStates[1:]
		}

		_, _ = fmt.Fprintf(w, `{"name":"files/abc","state":%q,"uri":"https://example.com/files/abc","mimeType":"application/pdf"}`, state)
	case r.Method == http.MethodDelete && f.missing:
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"code":404,"message":"not found","status":"NOT_FOUND"}}`)
	case r.Method == http.MethodPost && r.URL.Path == "/v1beta/cachedContents":
		_, _ = io.WriteString(w, `{"name":"cachedContents/1"}`)
	default:
		_, _ = io.WriteString(w, `{}`)
	}
}

func (f *fakeGemini) count(call string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[call]
}

func newFakeProvider(t *testing.T, api *fakeGemini) *Provider {
	t.Helper()

	server := httptest.NewServer(api)
	t.Cleanup(server.Close)

	client, err := genai.NewClient(t.Context(), &genai.ClientConfig{
		APIKey:      "key",
		Backend:     genai.BackendGeminiAPI,
		HTTPClient:  server.Client(),
		HTTPOptions: genai.HTTPOptions{BaseURL: server.URL + "/", APIVersion: "v1beta"},
	})
	assert.NilError(t, err)

	return &Provider{
		client:           client,
		backend:          genai.BackendGeminiAPI,
		model:            defaultModel,
		maxInlineBytes:   defaultMaxInlineBytes,
		filePollInterval: time.Millisecond,
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                 string
		err                  error
		expectedRetry        bool
		expectedThrottled    bool
		expectedAfter        time.Duration
		expectedCacheMissing bool
	}{
		{
			name:              "quota rejection is throttled",
			err:               genai.APIError{Status: code.Code_RESOURCE_EXHAUSTED.String()},
			expectedRetry:     true,
			expectedThrottled: true,
		},
		{
			name:          "transient status is not throttled",
			err:           genai.APIError{Status: code.Code_UNAVAILABLE.String()},
			expectedRetry: true,
		},
		{
			name: "unretryable status",
			err:  genai.APIError{Status: "INVALID_ARGUMENT"},
		},
		{
			name:          "reason phrase body still retries on 503",
			err:           genai.APIError{Code: http.StatusServiceUnavailable, Status: "503 Service Unavailable"},
			expectedRetry: true,
		},
		{
			name:          "reason phrase body still retries on 500",
			err:           genai.APIError{Code: http.StatusInternalServerError, Status: "500 Internal Server Error"},
			expectedRetry: true,
		},
		{
			name:          "bad gateway retries",
			err:           genai.APIError{Code: http.StatusBadGateway, Status: "502 Bad Gateway"},
			expectedRetry: true,
		},
		{
			name:          "gateway timeout retries",
			err:           genai.APIError{Code: http.StatusGatewayTimeout, Status: "504 Gateway Timeout"},
			expectedRetry: true,
		},
		{
			name:              "reason phrase body still throttles on 429",
			err:               genai.APIError{Code: http.StatusTooManyRequests, Status: "429 Too Many Requests"},
			expectedRetry:     true,
			expectedThrottled: true,
		},
		{
			name: "unretryable status and code",
			err:  genai.APIError{Code: http.StatusBadRequest, Status: "INVALID_ARGUMENT"},
		},
		{
			name:                 "not found means the cache is gone",
			err:                  genai.APIError{Status: "NOT_FOUND", Code: http.StatusNotFound},
			expectedCacheMissing: true,
		},
		{
			name:          "transport failure with no api error is retried",
			err:           errTransport,
			expectedRetry: true,
		},
		{
			name: "cancelled context is not retried",
			err:  fmt.Errorf("stream: %w", context.Canceled),
		},
		{
			name: "expired context is not retried",
			err:  context.DeadlineExceeded,
		},
		{
			name: "blocked prompt is not retried",
			err:  fmt.Errorf("%w: SAFETY", ErrPromptBlocked),
		},
		{
			name: "foreign document is not retried",
			err:  ErrForeignDocument,
		},
		{
			name: "unsupported part is not retried",
			err:  llmx.ErrUnsupportedPart,
		},
		{
			name: "system override on a cached request is not retried",
			err:  llmx.ErrSystemWithCache,
		},
		{
			name: "tools on a cached request are not retried",
			err:  llmx.ErrToolsWithCache,
		},
		{
			name: "malformed tool payload is not retried",
			err:  fmt.Errorf("call: %w", llmx.ErrToolPayload),
		},
		{
			name: "malformed schema is not retried",
			err:  llmx.ErrSchemaInvalid,
		},
		{
			name: "oversized inline document is not retried",
			err:  ErrDocumentTooLarge,
		},
		{
			name: "failed file processing is not retried",
			err:  ErrUploadFailed,
		},
		{
			name: "retry info supplies the delay",
			err: genai.APIError{
				Status: code.Code_RESOURCE_EXHAUSTED.String(),
				Details: []map[string]any{
					{"@type": "type.googleapis.com/google.rpc.Help"},
					{"@type": retryInfoType, "retryDelay": "42s"},
				},
			},
			expectedRetry:     true,
			expectedThrottled: true,
			expectedAfter:     42 * time.Second,
		},
		{
			name: "malformed retry info is ignored",
			err: genai.APIError{
				Status:  code.Code_RESOURCE_EXHAUSTED.String(),
				Details: []map[string]any{{"@type": retryInfoType, "retryDelay": "soon"}},
			},
			expectedRetry:     true,
			expectedThrottled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Check(t, is.DeepEqual((&Provider{}).Classify(tt.err), llmx.Disposition{
				Retry:        tt.expectedRetry,
				Throttled:    tt.expectedThrottled,
				After:        tt.expectedAfter,
				CacheMissing: tt.expectedCacheMissing,
			}))
		})
	}
}

func TestPromptBlocked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		resp     *genai.GenerateContentResponse
		expected error
	}{
		{name: "no feedback", resp: &genai.GenerateContentResponse{}},
		{name: "feedback without a block", resp: &genai.GenerateContentResponse{PromptFeedback: &genai.GenerateContentResponsePromptFeedback{}}},
		{
			name:     "blocked",
			resp:     &genai.GenerateContentResponse{PromptFeedback: &genai.GenerateContentResponsePromptFeedback{BlockReason: genai.BlockedReasonSafety}},
			expected: ErrPromptBlocked,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := promptBlocked(tt.resp)
			if tt.expected == nil {
				assert.NilError(t, err)

				return
			}

			assert.Check(t, is.ErrorIs(err, tt.expected))
		})
	}
}

func TestIsNotFound(t *testing.T) {
	t.Parallel()

	assert.Check(t, isNotFound(fmt.Errorf("delete: %w", genai.APIError{Code: http.StatusNotFound})))
	assert.Check(t, !isNotFound(genai.APIError{Code: http.StatusForbidden}))
	assert.Check(t, !isNotFound(errTransport))
}

func TestStreamRejectsInvalidRequests(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  llmx.GenerateRequest
		want error
	}{
		{name: "system override on a cache", req: llmx.GenerateRequest{Cache: "cachedContents/1", SystemInstruction: "summarize"}, want: llmx.ErrSystemWithCache},
		{name: "tools on a cache", req: llmx.GenerateRequest{Cache: "cachedContents/1", Tools: []llmx.Tool{{Name: "lookup"}}}, want: llmx.ErrToolsWithCache},
		{name: "malformed schema", req: llmx.GenerateRequest{ResponseSchema: json.RawMessage(`{`)}, want: llmx.ErrSchemaInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var err error

			for _, streamErr := range (&Provider{}).Stream(context.Background(), tt.req) {
				err = streamErr
			}

			assert.Check(t, is.ErrorIs(err, tt.want))
		})
	}
}

func TestModelFor(t *testing.T) {
	t.Parallel()

	provider := &Provider{model: defaultModel}

	assert.Check(t, is.Equal(provider.modelFor(""), defaultModel))
	assert.Check(t, is.Equal(provider.modelFor("gemini-custom"), "gemini-custom"))
}

func TestUploadInlineOnVertex(t *testing.T) {
	t.Parallel()

	provider := &Provider{backend: genai.BackendVertexAI, maxInlineBytes: 4}

	doc, err := provider.Upload(t.Context(), strings.NewReader("%PDF"), llmx.MIMETypePDF)
	assert.NilError(t, err)

	inline, ok := doc.(*document)
	assert.Assert(t, ok)
	assert.Check(t, is.DeepEqual(inline.part.InlineData, &genai.Blob{Data: []byte("%PDF"), MIMEType: llmx.MIMETypePDF}))
	assert.Check(t, is.Nil(inline.file))

	_, err = provider.Upload(t.Context(), strings.NewReader("%PDF-1"), llmx.MIMETypePDF)
	assert.Check(t, is.ErrorIs(err, ErrDocumentTooLarge))
}

func TestWaitActive(t *testing.T) {
	tests := []struct {
		name   string
		states []string
		want   error
		gets   int
	}{
		{name: "already active", states: nil},
		{name: "processing then active", states: []string{"PROCESSING", "ACTIVE"}, gets: 2},
		{name: "processing then failed", states: []string{"FAILED"}, want: ErrUploadFailed, gets: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &fakeGemini{fileStates: tt.states}
			provider := newFakeProvider(t, api)

			state := genai.FileStateActive
			if len(tt.states) > 0 {
				state = genai.FileStateProcessing
			}

			file, err := provider.waitActive(t.Context(), &genai.File{Name: "files/abc", State: state})

			assert.Check(t, is.Equal(api.count("GET /v1beta/files/abc"), tt.gets))

			if tt.want != nil {
				assert.Check(t, is.ErrorIs(err, tt.want))

				return
			}

			assert.NilError(t, err)
			assert.Check(t, is.Equal(file.State, genai.FileStateActive))
		})
	}
}

func TestUploadReleasesFailedFile(t *testing.T) {
	api := &fakeGemini{fileStates: []string{"FAILED"}}
	provider := newFakeProvider(t, api)

	_, err := provider.Upload(t.Context(), strings.NewReader("%PDF"), llmx.MIMETypePDF)

	assert.Check(t, is.ErrorIs(err, ErrUploadFailed))
	assert.Check(t, is.Equal(api.count("DELETE /v1beta/files/abc"), 1))
}

func TestWaitActiveStopsOnCancel(t *testing.T) {
	provider := newFakeProvider(t, &fakeGemini{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := provider.waitActive(ctx, &genai.File{Name: "files/abc", State: genai.FileStateProcessing})

	assert.Check(t, is.ErrorIs(err, context.Canceled))
}

func TestRelease(t *testing.T) {
	api := &fakeGemini{}
	provider := newFakeProvider(t, api)

	(&document{client: provider.client, file: &genai.File{Name: "files/abc"}}).Release(t.Context())
	(&document{client: provider.client}).Release(t.Context())

	assert.Check(t, is.Equal(api.count("DELETE /v1beta/files/abc"), 1))
}

func TestCreateCache(t *testing.T) {
	api := &fakeGemini{}
	provider := newFakeProvider(t, api)

	name, err := provider.CreateCache(t.Context(), llmx.CacheRequest{
		Messages: []llmx.Message{llmx.UserMessage(llmx.TextPart("document text"))},
		Tools:    []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`{"type":"object"}`)}},
	})

	assert.NilError(t, err)
	assert.Check(t, is.Equal(name, "cachedContents/1"))
	assert.Check(t, is.Equal(api.count("POST /v1beta/cachedContents"), 1))
	assert.Check(t, strings.Contains(api.lastBody, `"functionDeclarations"`))

	_, err = provider.CreateCache(t.Context(), llmx.CacheRequest{Tools: []llmx.Tool{{Name: "lookup", Parameters: json.RawMessage(`{`)}}})
	assert.Check(t, is.ErrorIs(err, llmx.ErrSchemaInvalid))
}

func TestDeleteCache(t *testing.T) {
	api := &fakeGemini{missing: true}
	provider := newFakeProvider(t, api)

	assert.NilError(t, provider.DeleteCache(t.Context(), ""))
	assert.NilError(t, provider.DeleteCache(t.Context(), "cachedContents/gone"))
	assert.Check(t, is.Equal(api.count("DELETE /v1beta/cachedContents/gone"), 1))
}
