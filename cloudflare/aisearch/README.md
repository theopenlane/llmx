# aisearch

`llmx.Retriever` backed by a Cloudflare AI Search instance. It finds the passages of the instance's indexed content that match a query, so a generation can be grounded in them.

## Setup

The client needs the account ID, an API token with AI Search read access, and the instance name. `Config` embeds `cloudflare.Config`, so the account, token, and endpoint settings are the same keys as the Workers AI provider's. The namespace is `default` when it's left empty:

```go
retriever, err := aisearch.New(aisearch.Config{
	Config:   cloudflare.Config{AccountID: "<account id>", APIKey: "<api token>"},
	Instance: "<instance>",
})
```

A config without the account ID, API key, or instance returns `ErrConfigInvalid`. Pass Cloudflare SDK request options, such as a `User-Agent` header, with `WithClientOptions`.

## Retrieve

```go
passages, err := retriever.Retrieve(ctx, llmx.RetrieveRequest{Query: "how do I map a control to several frameworks", TopK: 5})
```

Each `Passage` has its `Text`, the `SourceURI` of the item it came from (a page URL for a website instance), the unescaped page `title` metadata as `SourceName` when the item has one, and the AI Search `Score`. Passages with no text are dropped. At most `TopK` passages come back, and `TopK` of 0 keeps the instance's default. A failed request returns `ErrRetrieveFailed`.

## Cleanup

For a website instance, `WithCleanup` tidies each passage as a crawled page. It always strips frontmatter, schema.org JSON-LD, lines that are only a Cloudflare `/cdn-cgi/` link, and empty heading permalinks, and makes site-relative links absolute. The `Cleanup` fields add site rules:

```go
retriever, err := aisearch.New(config, aisearch.WithCleanup(aisearch.Cleanup{
	SkipPaths:        []string{"/docs/tags/"},
	TitleSuffix:      " | Openlane",
	DropLinePrefixes: []string{"On this page"},
	MaxRunes:         2000,
}))
```

Passages left empty, or whose URL contains a `SkipPaths` entry, are dropped. With cleanup on, the search asks for a few extra results so it can still return `TopK` passages after dropping some. `MaxRunes` cuts long text with `llmx.Truncate`, which closes a code block it cuts into.

The SDK's retries are off, the same as the Workers AI provider, so the caller decides whether to retry.

Retrieved passages go into the prompt as-is, so only point this at an instance you trust, or screen each passage with a `Screener` before using it. Screen the query too when it comes from a user.
