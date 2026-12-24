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

An empty template returns a nil screener, so screening can be left off by config, and callers check for nil before using it. The screener holds a connection, so `Close` it when done. Use `modelarmor.New` instead when a template is required, it returns `ErrTemplateInvalid` for anything that is not `projects/<project>/locations/<location>/templates/<template>`.

Screening fails closed. The verdict comes from each filter's result:

| Filter result | Verdict |
| --- | --- |
| A blocking filter matched | `Blocked`, with the filter in `Filters` |
| A blocking filter did not run | the filter in `Skipped` |
| The sensitive data filter matched | the filter in `Reported` |
| The run failed, or no blocking filter ran | `ErrScreenIncomplete` |

The blocking filters are prompt injection and jailbreak, responsible AI, malicious URIs, CSAM, and virus scan.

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

## Screen prompt text

A text part is screened as text, with the same blocking, skipped, and reported rules.

Model Armor skips the prompt injection and jailbreak, responsible AI, and CSAM filters on input over 65,536 tokens. So a text part over 60,000 runes (Unicode code points) is split into chunks:

- Each chunk ends at a line break in its second half when it has one.
- Neighbouring chunks overlap by a twentieth of the limit, so a phrase across a cut is still screened whole.
- Up to 4 chunks are screened at once.

The verdicts are merged:

- The text is blocked when any chunk is blocked, even if another chunk failed.
- Otherwise screening fails when any chunk fails.
- `Filters`, `Skipped`, and `Reported` list each filter once across all chunks. A filter skipped on any chunk stays in `Skipped`, since part of the text went unscreened.

Only text parts are chunked. A bytes part, including `text/plain` and `text/csv`, is sent whole. A document too large to screen as bytes can be screened by its text this way:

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
