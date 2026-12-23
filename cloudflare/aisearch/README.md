# aisearch

`llmx.Retriever` backed by a Cloudflare AI Search instance. It finds the passages of the instance's indexed content that match a query, so a generation can be grounded in them.

## Setup

The client needs the account ID, an API token with AI Search read access, and the instance name. `Config` embeds `cloudflare.Credentials`, so the account, token, and endpoint settings are the same keys as the Workers AI provider's. The namespace is `default` when it's left empty:

```go
retriever, err := aisearch.New(aisearch.Config{
	Credentials: cloudflare.Credentials{AccountID: "<account id>", APIKey: "<api token>"},
	Instance:    "<instance>",
})
```

A config without the account ID, API key, or instance returns `ErrConfigInvalid`. Pass Cloudflare SDK request options, such as a `User-Agent` header, with `WithClientOptions`.

## Retrieve

```go
passages, err := retriever.Retrieve(ctx, llmx.RetrieveRequest{Query: "how do I map a control to several frameworks", TopK: 5})
```

AI Search drops results that score below the instance's match threshold, so a short, general query such as "controls overview" can come back empty. Set `MatchThreshold`, from 0 to 1, to lower it for every search. Leaving it at 0 keeps the instance's default, and a value outside 0 to 1 returns `ErrMatchThresholdInvalid`.

Each `Passage` has its `Text`, the `SourceURI` of the item it came from (a page URL for a website instance), the unescaped page `title` metadata as `SourceName` when the item has one, and the AI Search `Score`. Passages with no text are dropped. At most `TopK` passages come back, and `TopK` of 0 keeps the instance's default. A failed request returns `ErrRetrieveFailed`.

## Website instances

For a website instance, `WithCleanup` tidies each passage as a crawled page. It always strips frontmatter, schema.org JSON-LD, lines that are only a Cloudflare `/cdn-cgi/` link, and empty heading permalinks, and makes site-relative links absolute. The `Cleanup` fields add site rules:

```go
retriever, err := aisearch.New(config, aisearch.WithCleanup(aisearch.Cleanup{TitleSuffix: " | Openlane", MaxRunes: 2000}))
```

Passages left empty are dropped, and the search asks for a few extra results so it can still return `TopK` passages. `MaxRunes` cuts long text with `llmx.Truncate`, which closes a code block it cuts into.

Keep index pages and site navigation out at the source: set the instance's path filter exclude rules (e.g. `**/docs/tags/**`) and a content selector for the page body (e.g. `.theme-doc-markdown` for Docusaurus), then fully re-index.

The SDK's retries are off, the same as the Workers AI provider, so the caller decides whether to retry.

Retrieved passages go into the prompt as-is, so only point this at an instance you trust, or screen each passage with a `Screener` before using it. Screen the query too when it comes from a user.
