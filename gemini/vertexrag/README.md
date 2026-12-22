# vertexrag

`llmx.Retriever` backed by a Vertex AI RAG Engine corpus. It finds the passages of the corpus that match a query, so a generation can be grounded in them.

## Setup

The corpus is a full resource name, and the client calls the regional endpoint from it using application default credentials. The caller needs `roles/aiplatform.user` on the corpus's project:

```go
retriever, err := vertexrag.New(ctx, "projects/<project>/locations/<location>/ragCorpora/<corpus>")
if err != nil {
	return err
}
defer retriever.Close()
```

Anything that is not a full corpus resource name returns `ErrCorpusInvalid`. To keep it behind an interface and still close it, store it as `vertexrag.Retriever`, which is `llmx.Retriever` plus `io.Closer`.

## Retrieve

```go
passages, err := retriever.Retrieve(ctx, llmx.RetrieveRequest{Query: "how do I enforce MFA", TopK: 5})
```

Each `Passage` has its `Text`, the `SourceURI` and `SourceName` of the file it came from, and the RAG Engine `Score` when it reports one. Passages with no text are dropped. `TopK` of 0 keeps the corpus's default. A failed request returns `ErrRetrieveFailed`.

Retrieved passages go into the prompt as-is, so only point this at a corpus you trust, or screen each passage with a `Screener` before using it. Screen the query too when it comes from a user.
