# modelarmor

`llmx.Screener` backed by Google Cloud Model Armor. It checks untrusted prompt text or a document before any model sees it.

## Setup

The template is a full resource name, and the client calls the regional endpoint from it using application default credentials:

```go
screener, err := modelarmor.NewScreener(ctx, os.Getenv("MODEL_ARMOR_TEMPLATE"))
if err != nil {
	return err
}

if screener != nil {
	defer screener.Close()
}
```

An empty template returns a nil screener, so screening can be left off by config without a separate check. The screener holds a connection, so `Close` it when done. Use `modelarmor.New` instead when a template is required, it returns `ErrTemplateInvalid` for anything that is not `projects/<project>/locations/<location>/templates/<template>`.

Screening fails closed. When Model Armor reports a partial run, as it can for large PDFs, the verdict comes from the filters: a match still blocks, a blocking filter that did not run is listed in `Skipped`, and a skipped sensitive data filter is ignored. A failed run, or a partial run in which no blocking filter ran, returns `ErrScreenIncomplete` rather than a clean verdict.

## Screen a document

```go
data, err := io.ReadAll(pdf)
if err != nil {
	return err
}

verdict, err := screener.Screen(ctx, llmx.BytesPart(data, llmx.MIMETypePDF))
if err != nil {
	return err
}

if verdict.Blocked {
	return fmt.Errorf("document rejected by %v", verdict.Filters)
}

if len(verdict.Skipped) > 0 {
	// a blocking filter did not run, decide whether an unscreened document is acceptable
}

if len(verdict.Reported) > 0 {
	// sensitive data was found, handle it under your own data policy
}
```

- Prompt injection, jailbreak, responsible AI, malicious url, CSAM, and virus filters block the document
- A blocking filter that did not run is listed in `Skipped` rather than treated as clean
- Sensitive data matches are only reported, since reports legitimately contain it
- When Model Armor runs only some filters or none, `Screen` returns `ErrScreenIncomplete` instead of a verdict

## Screen prompt text

A text part is screened as text, with the same blocking, skipped, and reported rules:

```go
verdict, err := screener.Screen(ctx, llmx.TextPart(prompt))
if err != nil {
	return err
}

if verdict.Blocked {
	return fmt.Errorf("prompt rejected by %v", verdict.Filters)
}
```

## Supported parts

| Part | Sent as |
| --- | --- |
| `llmx.TextPart` | text |
| `llmx.BytesPart` with `application/pdf` | PDF |
| `llmx.BytesPart` with a docx, xlsx, or pptx mime type | Word, Excel, or PowerPoint document |
| `llmx.BytesPart` with `text/plain` or `text/csv` | TXT or CSV |
| `llmx.BytesPart` with any `image/*` type | image |

Any other part returns `llmx.ErrUnsupportedPart` without calling Model Armor.
