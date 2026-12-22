package aisearch

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/cloudflare/cloudflare-go/v7/option"
	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"

	"github.com/theopenlane/llmx"
)

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		config            Config
		expectedNamespace string
		expectedErr       error
	}{
		{name: "defaults the namespace", config: Config{AccountID: "acct", APIKey: "key", Instance: "docs"}, expectedNamespace: defaultNamespace},
		{name: "keeps the configured namespace", config: Config{AccountID: "acct", APIKey: "key", Namespace: "public", Instance: "docs"}, expectedNamespace: "public"},
		{name: "missing account id", config: Config{APIKey: "key", Instance: "docs"}, expectedErr: ErrConfigInvalid},
		{name: "missing api key", config: Config{AccountID: "acct", Instance: "docs"}, expectedErr: ErrConfigInvalid},
		{name: "missing instance", config: Config{AccountID: "acct", APIKey: "key"}, expectedErr: ErrConfigInvalid},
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

func TestRetrieve(t *testing.T) {
	var (
		mu        sync.Mutex
		path      string
		userAgent string
		body      map[string]any
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		mu.Lock()
		path, userAgent = r.URL.Path, r.UserAgent()
		_ = json.Unmarshal(raw, &body)
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"errors":[],"messages":[],"result":{"query_kind":"text","chunks":[
			{"id":"1","score":0.9,"text":"Map a control once.","type":"text","item":{"key":"https://docs.example/mapping","metadata":{"title":"Control Mapping"}}},
			{"id":"2","score":0.5,"text":"","type":"text","item":{"key":"https://docs.example/empty"}}
		]}}`))
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{AccountID: "acct", APIKey: "key", BaseURL: server.URL, Instance: "docs"}, WithClientOptions(option.WithHeader("User-Agent", "test-agent")))
	assert.NilError(t, err)

	got, err := client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "map controls", TopK: 3})
	assert.NilError(t, err)
	assert.Assert(t, is.Len(got, 1))
	assert.Check(t, is.Equal(got[0].Text, "Map a control once."))
	assert.Check(t, is.Equal(got[0].SourceURI, "https://docs.example/mapping"))
	assert.Check(t, is.Equal(got[0].SourceName, "Control Mapping"))
	assert.Check(t, is.Equal(*got[0].Score, 0.9))

	mu.Lock()
	defer mu.Unlock()

	assert.Check(t, is.Equal(path, "/accounts/acct/ai-search/namespaces/default/instances/docs/search"))
	assert.Check(t, is.Equal(userAgent, "test-agent"))
	assert.Check(t, is.Equal(body["query"], "map controls"))
	assert.Check(t, is.DeepEqual(body["ai_search_options"], map[string]any{"retrieval": map[string]any{"max_num_results": float64(3)}}))
}

func TestRetrieveFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{AccountID: "acct", APIKey: "key", BaseURL: server.URL, Instance: "docs"})
	assert.NilError(t, err)

	_, err = client.Retrieve(t.Context(), llmx.RetrieveRequest{Query: "anything"})
	assert.Check(t, is.ErrorIs(err, ErrRetrieveFailed))
}
