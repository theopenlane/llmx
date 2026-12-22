package cloudflare

import (
	"testing"

	"gotest.tools/v3/assert"
	is "gotest.tools/v3/assert/cmp"
)

var testCredentials = Credentials{AccountID: "acct", APIKey: "key"}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		config        Config
		opts          []Option
		expectedModel string
		expectedErr   error
	}{
		{name: "defaults the model", config: Config{Credentials: testCredentials}, expectedModel: defaultModel},
		{name: "keeps the configured model", config: Config{Credentials: testCredentials}, opts: []Option{WithModel("@cf/custom")}, expectedModel: "@cf/custom"},
		{name: "empty model keeps the default", config: Config{Credentials: testCredentials}, opts: []Option{WithModel("")}, expectedModel: defaultModel},
		{name: "config model is used", config: Config{Credentials: testCredentials, Model: "@cf/config"}, expectedModel: "@cf/config"},
		{name: "option model overrides the config", config: Config{Credentials: testCredentials, Model: "@cf/config"}, opts: []Option{WithModel("@cf/custom")}, expectedModel: "@cf/custom"},
		{name: "missing account id", config: Config{Credentials: Credentials{APIKey: "key"}}, expectedErr: ErrConfigInvalid},
		{name: "missing api key", config: Config{Credentials: Credentials{AccountID: "acct"}}, expectedErr: ErrConfigInvalid},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			provider, err := New(tt.config, tt.opts...)
			if tt.expectedErr != nil {
				assert.Check(t, is.ErrorIs(err, tt.expectedErr))

				return
			}

			assert.NilError(t, err)
			assert.Check(t, is.Equal(provider.Model(), tt.expectedModel))
		})
	}
}

func TestNewAppliesSystemInstruction(t *testing.T) {
	provider, err := New(Config{Credentials: testCredentials}, WithSystemInstruction("be brief"))

	assert.NilError(t, err)
	assert.Check(t, is.Equal(provider.systemInstruction, "be brief"))
	assert.Check(t, is.Equal(provider.completionsPath(), "accounts/acct/ai/v1/chat/completions"))
}
