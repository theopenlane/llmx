[![Build status](https://badge.buildkite.com/b4e79f9d76e5c585fc971ae299106d45e85fd8e7a16241386a.svg)](https://buildkite.com/theopenlane/llmx?branch=main)
[![Go Reference](https://pkg.go.dev/badge/github.com/theopenlane/llmx.svg)](https://pkg.go.dev/github.com/theopenlane/llmx)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache2.0-brightgreen.svg)](https://opensource.org/licenses/Apache-2.0)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=theopenlane_llmx&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=theopenlane_llmx)

# llmx

Provider-neutral seams for talking to model backends, plus the clients that implement them. Callers depend on the interfaces here and pick a backend at setup.

## Packages

| Package | What it does |
| --- | --- |
| `llmx` | `Generator`, `Uploader`, `Cacher`, `Provider`, `Screener`, and `Retriever` interfaces, their request and result types, `Generate`, and the shared helpers below |
| [`llmx/gemini`](gemini/README.md) | `llmx.Provider` backed by Gemini, on the Gemini Developer API or Vertex AI |
| [`llmx/gemini/modelarmor`](gemini/modelarmor/README.md) | `llmx.Screener` backed by Google Cloud Model Armor |
| [`llmx/gemini/vertexrag`](gemini/vertexrag/README.md) | `llmx.Retriever` backed by a Vertex AI RAG Engine corpus |
| [`llmx/cloudflare`](cloudflare/README.md) | `llmx.Generator` backed by Cloudflare Workers AI through its OpenAI compatible endpoint |
| [`llmx/cloudflare/aisearch`](cloudflare/aisearch/README.md) | `llmx.Retriever` backed by a Cloudflare AI Search instance |
| [`llmx/mock`](mock/README.md) | In-memory provider, screener, and retriever that record every call, for tests |

Each subpackage README covers setup and usage.

## Interfaces

Each backend implements only what it supports:

- `Generator` runs generations. `Stream` yields `Chunk`s with text, a `FinishReason` on the last one, and `Usage` when the provider reports it. `Classify` turns an error into a `Disposition`: retry, throttled, the delay the api asked for, or a missing cache
- `Uploader` uploads content of a given mime type and returns a `Document` the caller releases when done
- `Cacher` holds messages on the provider side so repeated generations do not resend them
- `Provider` is all three, for callers that need uploads and caching

`Screener` checks an untrusted part, prompt text or a document, before any provider receives it and returns a `Verdict` of blocking, skipped, and reported filters.

`Retriever` finds the passages of a corpus that match a query, most relevant first, so a generation can be grounded in them. Each `Passage` carries its text, source, and score.

## Retries

Every provider's `Classify` follows the same shared rules:

- `RetryableStatus` marks 408, 429, 500, 502, 503, and 504 as transient
- `ContextDone` reports a cancelled or expired context, which is never retried
- `Permanent` reports an error no retry can fix: a done context, any llmx request error such as `ErrSchemaInvalid`, or one of the provider's own sentinels

## Requests

A `GenerateRequest` is a list of `Message`s, each a role (`RoleUser` or `RoleModel`) and `Part`s. Build parts with `TextPart`, `DocumentPart` for an uploaded `Document`, or `BytesPart` for inline content with a mime type. A provider returns `ErrUnsupportedPart` for a kind it cannot send.

A request can also:

- set a `ResponseSchema` as a json schema document (`json.RawMessage`), or ask for `JSON` without one, and a schema that is not valid json returns `ErrSchemaInvalid`
- override the provider's `SystemInstruction`, `Model`, `Temperature`, `MaxOutputTokens`, and thinking, set as a `ThinkingLevel` or a `ThinkingBudget` but not both
- name a `Cache`, in which case the system instruction comes from the cache and overriding it returns `ErrSystemWithCache`, and `Model` must match the cache's model
- offer `Tools` the model may call, each a name, description, and json schema of its arguments

A provider without thinking returns `ErrThinkingUnsupported` for a thinking level or a nonzero budget. `GenerateRequest.Validate` and `CacheRequest.Validate` run these checks before anything is sent.

`llmx.Generate` runs one generation and collects the stream into a `Response`:

```go
response, err := llmx.Generate(ctx, provider, llmx.GenerateRequest{
	Messages: []llmx.Message{llmx.UserMessage(llmx.TextPart("Summarize this in one line"))},
})
```

### Tool calling

When a request offers tools, the `Response` may carry `ToolCalls` instead of, or alongside, text. Run them, then send the model's turn and the results back until it answers without calling a tool. In this fragment `tools` and `runTool` are the caller's:

```go
messages := []llmx.Message{llmx.UserMessage(llmx.TextPart("How many open risks do we have?"))}

for {
	response, err := llmx.Generate(ctx, provider, llmx.GenerateRequest{Messages: messages, Tools: tools})
	if err != nil {
		return "", err
	}

	if len(response.ToolCalls) == 0 {
		return response.Text, nil
	}

	results := make([]llmx.ToolResult, 0, len(response.ToolCalls))
	for _, call := range response.ToolCalls {
		results = append(results, runTool(ctx, call))
	}

	messages = append(messages, response.Message(), llmx.ToolResultMessage(results...))
}
```

- `response.Message()` keeps each call's `Signature`, which Gemini requires back with the call
- A tool's `Content` is json, and `IsError` marks a failed run so the model can recover
- Tool arguments or results that are not valid json return `ErrToolPayload`
- Tools on a cached request return `ErrToolsWithCache`, set them on `CacheRequest.Tools` instead
- A provider without tool calling returns `ErrToolsUnsupported`

### Helpers

- `MIMEType*` constants for the document types providers accept, such as `MIMETypePDF`
- `Truncate` cuts markdown to a rune limit, closing any code block it cut into
- `ToolCallPart`, `ToolResultPart`, and `ToolResultMessage` build tool turns by hand

## Providers

```go
provider, err := gemini.New(ctx, gemini.Config{Backend: gemini.BackendVertex, Project: "my-project", Location: "global"},
	gemini.WithSystemInstruction("You extract structured data from audit reports"),
)
```

The system instruction is sent when creating a cache and with every uncached generation. Options, defaults, uploads, caching, and retries are in the [gemini README](gemini/README.md).

```go
provider, err := cloudflare.New(cloudflare.Config{Credentials: cloudflare.Credentials{AccountID: accountID, APIKey: token}},
	cloudflare.WithSystemInstruction("Be brief"),
)
```

Workers AI is text only. Its options, defaults, unsupported input, and retries are in the [cloudflare README](cloudflare/README.md).

## Model Armor

```go
screener, err := modelarmor.NewScreener(ctx, "projects/<project>/locations/<location>/templates/<template>")
if err != nil {
	return err
}

if screener != nil {
	defer screener.Close()
}
```

An empty template returns a nil screener, so check for nil before screening, and `Close` the screener when done since it holds a connection. How filter results map to a verdict is in the [modelarmor README](gemini/modelarmor/README.md).
