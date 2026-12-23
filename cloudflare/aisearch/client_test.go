package aisearch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/cloudflare/cloudflare-go/v7/option"
	"github.com/theopenlane/httpsling"
	"github.com/theopenlane/utils/jsonx"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/cloudflare"
)

const searchResponse = `{"success":true,"errors":[],"messages":[],"result":{"query_kind":"text","chunks":[
	{"id":"1","score":0.9,"text":"Map a control once.","type":"text","item":{"key":"https://docs.example/mapping","metadata":{"title":"Control &amp; Mapping | Openlane"}}},
	{"id":"2","score":0.8,"text":"tag page","type":"text","item":{"key":"https://docs.example/docs/tags/mapping"}},
	{"id":"3","score":0.7,"text":"Import controls.","type":"text","item":{"key":"https://docs.example/import","metadata":{"title":"Import | Openlane"}}},
	{"id":"4","score":0.5,"text":"","type":"text","item":{"key":"https://docs.example/empty"}}
]}}`

func testConfig(baseURL string) Config {
	return Config{AccountID: "acct", APIKey: "key", BaseURL: baseURL, Instance: "docs"}
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		config            Config
		expectedNamespace string
		expectedErr       error
	}{
		{name: "defaults the namespace", config: testConfig(""), expectedNamespace: defaultNamespace},
		{name: "keeps the configured namespace", config: Config{Credentials: cloudflare.Credentials{AccountID: "acct", APIKey: "key"}, Namespace: "public", Instance: "docs"}, expectedNamespace: "public"},
		{name: "missing account id", config: Config{Credentials: cloudflare.Credentials{APIKey: "key"}, Instance: "docs"}, expectedErr: ErrConfigInvalid},
		{name: "missing api key", config: Config{Credentials: cloudflare.Credentials{AccountID: "acct"}, Instance: "docs"}, expectedErr: ErrConfigInvalid},
		{name: "missing instance", config: Config{Credentials: cloudflare.Credentials{AccountID: "acct", APIKey: "key"}}, expectedErr: ErrConfigInvalid},
		{name: "negative match threshold", config: Config{Credentials: cloudflare.Credentials{AccountID: "acct", APIKey: "key"}, Instance: "docs", MatchThreshold: -0.1}, expectedErr: ErrMatchThresholdInvalid},
		{name: "match threshold over 1", config: Config{Credentials: cloudflare.Credentials{AccountID: "acct", APIKey: "key"}, Instance: "docs", MatchThreshold: 1.5}, expectedErr: ErrMatchThresholdInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := New(tt.config)
			if tt.expectedErr != nil {
				assert.Check(t, is.ErrorIs(err, tt.expectedErr))

				return
			}

			assert.NilError(t, err)
			assert.Check(t, is.Equal(client.namespace, tt.expectedNamespace))
		})
	}
}

type searchRecorder struct {
	mu        sync.Mutex
	path      string
	userAgent string
	body      map[string]any
}

func (s *searchRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)

	s.mu.Lock()
	s.path, s.userAgent = r.URL.Path, r.UserAgent()
	s.body, _ = jsonx.Decode[map[string]any](raw)
	s.mu.Unlock()

	w.Header().Set(httpsling.HeaderContentType, httpsling.ContentTypeJSON)
	_, _ = w.Write([]byte(searchResponse))
}

func (s *searchRecorder) maxResults() any {
	return s.retrieval("max_num_results")
}

func (s *searchRecorder) retrieval(key string) any {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.body["ai_search_options"].(map[string]any)["retrieval"].(map[string]any)[key]
}

func (s *searchRecorder) hasSearchOptions() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.body["ai_search_options"]

	return ok
}

func newSearchServer(t *testing.T) (*searchRecorder, string) {
	t.Helper()

	recorder := &searchRecorder{}
	server := httptest.NewServer(recorder)
	t.Cleanup(server.Close)

	return recorder, server.URL
}

func TestRetrieve(t *testing.T) {
	t.Parallel()

	recorder, url := newSearchServer(t)

	client, err := New(testConfig(url), WithClientOptions(option.WithHeader(httpsling.HeaderUserAgent, "test-agent")))
	assert.NilError(t, err)

	got, err := client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "map controls", TopK: 2})
	assert.NilError(t, err)
	assert.Assert(t, is.Len(got, 2))
	assert.Check(t, is.Equal(got[0].Text, "Map a control once."))
	assert.Check(t, is.Equal(got[0].SourceURI, "https://docs.example/mapping"))
	assert.Check(t, is.Equal(got[0].SourceName, "Control & Mapping | Openlane"))
	assert.Check(t, is.Equal(*got[0].Score, 0.9))
	assert.Check(t, is.Equal(got[1].SourceURI, "https://docs.example/docs/tags/mapping"))
	assert.Check(t, is.Equal(recorder.maxResults(), float64(2)))

	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	assert.Check(t, is.Equal(recorder.path, "/accounts/acct/ai-search/namespaces/default/instances/docs/search"))
	assert.Check(t, is.Equal(recorder.userAgent, "test-agent"))
	assert.Check(t, is.Equal(recorder.body["query"], "map controls"))
}

func TestRetrieveWithCleanup(t *testing.T) {
	t.Parallel()

	recorder, url := newSearchServer(t)

	client, err := New(testConfig(url), WithCleanup(Cleanup{TitleSuffix: " | Openlane"}))
	assert.NilError(t, err)

	got, err := client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "map controls", TopK: 3})
	assert.NilError(t, err)
	assert.Assert(t, is.Len(got, 3))
	assert.Check(t, is.Equal(got[0].SourceName, "Control & Mapping"))
	assert.Check(t, is.Equal(got[2].SourceName, "Import"))
	assert.Check(t, is.Equal(recorder.maxResults(), float64(3+cleanupExtraResults)))
}

func TestRetrieveMatchThreshold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		threshold         float64
		topK              int
		expectedOptions   bool
		expectedThreshold any
		expectedMax       any
	}{
		{name: "threshold with top k", threshold: 0.2, topK: 2, expectedOptions: true, expectedThreshold: 0.2, expectedMax: float64(2)},
		{name: "threshold without top k", threshold: 0.2, expectedOptions: true, expectedThreshold: 0.2},
		{name: "no threshold and no top k", expectedOptions: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			recorder, url := newSearchServer(t)

			config := testConfig(url)
			config.MatchThreshold = tt.threshold

			client, err := New(config)
			assert.NilError(t, err)

			_, err = client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "controls overview", TopK: tt.topK})
			assert.NilError(t, err)

			assert.Check(t, is.Equal(recorder.hasSearchOptions(), tt.expectedOptions))

			if !tt.expectedOptions {
				return
			}

			assert.Check(t, is.Equal(recorder.retrieval("match_threshold"), tt.expectedThreshold))
			assert.Check(t, is.Equal(recorder.retrieval("max_num_results"), tt.expectedMax))
		})
	}
}

func TestRetrieveFailed(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	client, err := New(testConfig(server.URL))
	assert.NilError(t, err)

	_, err = client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "anything"})
	assert.Check(t, is.ErrorIs(err, ErrRetrieveFailed))
}
