package modelarmor

import (
	"context"
	"fmt"
	"io"
	"mime"
	"slices"
	"strings"
	"unicode/utf8"

	armor "cloud.google.com/go/modelarmor/apiv1"
	"cloud.google.com/go/modelarmor/apiv1/modelarmorpb"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/option"

	"github.com/theopenlane/llmx"
	"github.com/theopenlane/llmx/gemini/internal/resourcename"
)

const (
	// templateCollection is the collection a template resource name is in
	templateCollection = "templates"
	// modelarmorendpoint is the regional model armor api endpoint
	modelarmorendpoint = "modelarmor.%s.rep.googleapis.com:443"
	// defaultMaxTextRunes is the most text screened in one call, kept under Model Armor's 65536 token filter limit even for dense text
	defaultMaxTextRunes = 60_000
	// chunkOverlapDivisor sets the overlap between chunks to this fraction of the limit, so a phrase across a cut lands whole in one chunk
	chunkOverlapDivisor = 20
	// minChunkDivisor sets the shortest chunk a line break can end to this fraction of the limit
	minChunkDivisor = 2
	// maxParallelChunks is the most chunks screened at once, to stay inside the project's Model Armor quota
	maxParallelChunks = 4
)

// Client screens parts against one Model Armor template
type Client struct {
	api          *armor.Client
	template     string
	maxTextRunes int
}

// Screener is an llmx.Screener that holds a connection the caller closes when done
type Screener interface {
	llmx.Screener
	io.Closer
}

// ensure the client satisfies the closable screener seam
var _ Screener = (*Client)(nil)

// byteTypes maps the mime types Model Armor can screen to its byte item types
var byteTypes = map[string]modelarmorpb.ByteDataItem_ByteItemType{
	llmx.MIMETypePDF:  modelarmorpb.ByteDataItem_PDF,
	llmx.MIMETypeDOCX: modelarmorpb.ByteDataItem_WORD_DOCUMENT,
	llmx.MIMETypeXLSX: modelarmorpb.ByteDataItem_EXCEL_DOCUMENT,
	llmx.MIMETypePPTX: modelarmorpb.ByteDataItem_POWERPOINT_DOCUMENT,
	llmx.MIMETypeText: modelarmorpb.ByteDataItem_TXT,
	llmx.MIMETypeCSV:  modelarmorpb.ByteDataItem_CSV,
}

// New builds a client for the template, calling its region with application default credentials
func New(ctx context.Context, template string) (*Client, error) {
	_, location, ok := resourcename.Parse(template, templateCollection)
	if !ok {
		return nil, ErrTemplateInvalid
	}

	api, err := armor.NewClient(ctx, option.WithEndpoint(fmt.Sprintf(modelarmorendpoint, location)))
	if err != nil {
		return nil, err
	}

	return &Client{api: api, template: template, maxTextRunes: defaultMaxTextRunes}, nil
}

// NewScreener builds a client for the template when one is configured, an empty template returns a nil Screener
func NewScreener(ctx context.Context, template string) (Screener, error) {
	if template == "" {
		return nil, nil
	}

	// a failed build returns a nil interface rather than a typed nil client
	client, err := New(ctx, template)
	if err != nil {
		return nil, err
	}

	return client, nil
}

// Template returns the template the client screens against
func (c *Client) Template() string {
	return c.template
}

// Close releases the underlying connection
func (c *Client) Close() error {
	return c.api.Close()
}

// Screen submits the part to Model Armor and reports which filters matched, skipped, or only need reporting, screening long text in chunks
func (c *Client) Screen(ctx context.Context, part llmx.Part) (llmx.Verdict, error) {
	if part.Kind == llmx.PartText && c.maxTextRunes > 0 && utf8.RuneCountInString(part.Text) > c.maxTextRunes {
		return c.screenChunks(ctx, chunkText(part.Text, c.maxTextRunes, c.maxTextRunes/chunkOverlapDivisor))
	}

	item, err := dataItem(part)
	if err != nil {
		return llmx.Verdict{}, err
	}

	return c.sanitize(ctx, item)
}

// screenChunks screens the chunks a few at a time and merges their verdicts, a blocked chunk wins over a failed one
func (c *Client) screenChunks(ctx context.Context, chunks []string) (llmx.Verdict, error) {
	verdicts := make([]llmx.Verdict, len(chunks))

	var group errgroup.Group

	group.SetLimit(maxParallelChunks)

	for i, chunk := range chunks {
		group.Go(func() error {
			verdict, err := c.sanitize(ctx, textItem(chunk))
			verdicts[i] = verdict

			return err
		})
	}

	err := group.Wait()
	merged := mergeVerdicts(verdicts)

	if merged.Blocked {
		return merged, nil
	}

	if err != nil {
		return llmx.Verdict{}, err
	}

	return merged, nil
}

// mergeVerdicts blocks when any verdict blocks and lists each filter once, a filter skipped on any chunk stays in Skipped
func mergeVerdicts(verdicts []llmx.Verdict) llmx.Verdict {
	var merged llmx.Verdict

	for _, verdict := range verdicts {
		merged.Blocked = merged.Blocked || verdict.Blocked
		merged.Filters = append(merged.Filters, verdict.Filters...)
		merged.Skipped = append(merged.Skipped, verdict.Skipped...)
		merged.Reported = append(merged.Reported, verdict.Reported...)
	}

	merged.Filters = slices.Compact(slices.Sorted(slices.Values(merged.Filters)))
	merged.Skipped = slices.Compact(slices.Sorted(slices.Values(merged.Skipped)))
	merged.Reported = slices.Compact(slices.Sorted(slices.Values(merged.Reported)))

	return merged
}

// chunkText splits text into overlapping pieces of at most limit runes, ending each at a line break in its second half when it has one
func chunkText(text string, limit, overlap int) []string {
	if limit <= 0 || utf8.RuneCountInString(text) <= limit {
		return []string{text}
	}

	var chunks []string

	for start := 0; ; {
		window := text[start:]
		end := runeOffset(window, limit)

		if end == len(window) {
			return append(chunks, window)
		}

		if cut := strings.LastIndexByte(window[:end], '\n'); cut >= runeOffset(window, limit/minChunkDivisor) {
			end = cut + 1
		}

		chunk := window[:end]
		chunks = append(chunks, chunk)
		start += runeOffset(chunk, max(utf8.RuneCountInString(chunk)-overlap, 1))
	}
}

// runeOffset returns the byte offset just past the first limit runes of text, or its length when it is shorter
func runeOffset(text string, limit int) int {
	count := 0

	for i := range text {
		if count == limit {
			return i
		}

		count++
	}

	return len(text)
}

// sanitize screens one data item and reads its verdict
func (c *Client) sanitize(ctx context.Context, item *modelarmorpb.DataItem) (llmx.Verdict, error) {
	resp, err := c.api.SanitizeUserPrompt(ctx, &modelarmorpb.SanitizeUserPromptRequest{
		Name:           c.template,
		UserPromptData: item,
	})
	if err != nil {
		return llmx.Verdict{}, fmt.Errorf("%w: %w", ErrSanitizeFailed, err)
	}

	return verdictFrom(resp.GetSanitizationResult())
}

// dataItem converts a part to the Model Armor data item that screens it, text as text and bytes by their mime type
func dataItem(part llmx.Part) (*modelarmorpb.DataItem, error) {
	switch part.Kind {
	case llmx.PartText:
		return textItem(part.Text), nil
	case llmx.PartBytes:
		itemType, err := byteType(part.MIMEType)
		if err != nil {
			return nil, err
		}

		return &modelarmorpb.DataItem{
			DataItem: &modelarmorpb.DataItem_ByteItem{
				ByteItem: &modelarmorpb.ByteDataItem{ByteDataType: itemType, ByteData: part.Data},
			},
		}, nil
	default:
		return nil, fmt.Errorf("%w: modelarmor screens text and bytes parts", llmx.ErrUnsupportedPart)
	}
}

// textItem wraps text as a Model Armor data item
func textItem(text string) *modelarmorpb.DataItem {
	return &modelarmorpb.DataItem{DataItem: &modelarmorpb.DataItem_Text{Text: text}}
}

// byteType returns the Model Armor byte item type for a mime type, ignoring parameters such as charset
func byteType(mimeType string) (modelarmorpb.ByteDataItem_ByteItemType, error) {
	mediaType, _, err := mime.ParseMediaType(mimeType)
	if err != nil {
		return modelarmorpb.ByteDataItem_BYTE_ITEM_TYPE_UNSPECIFIED, fmt.Errorf("%w: mime type %q", llmx.ErrUnsupportedPart, mimeType)
	}

	if t, ok := byteTypes[mediaType]; ok {
		return t, nil
	}

	if strings.HasPrefix(mediaType, llmx.MIMETypeImagePrefix) {
		return modelarmorpb.ByteDataItem_IMAGE, nil
	}

	return modelarmorpb.ByteDataItem_BYTE_ITEM_TYPE_UNSPECIFIED, fmt.Errorf("%w: mime type %q", llmx.ErrUnsupportedPart, mimeType)
}

// verdictFrom reads a sanitization result, failing closed unless every filter ran or a partial run still ran a blocking filter
func verdictFrom(result *modelarmorpb.SanitizationResult) (llmx.Verdict, error) {
	invocation := result.GetInvocationResult()

	// a partial run is judged by its filters, a skipped blocking filter lands in Skipped below
	partial := invocation == modelarmorpb.InvocationResult_PARTIAL && lo.SomeBy(lo.Values(result.GetFilterResults()), blockingRan)

	if invocation != modelarmorpb.InvocationResult_SUCCESS && !partial {
		return llmx.Verdict{}, fmt.Errorf("%w: %s", ErrScreenIncomplete, invocation)
	}

	var verdict llmx.Verdict

	// the overall match state is set by any filter, so each filter's own result decides the outcome
	for name, filter := range result.GetFilterResults() {
		switch {
		case blockingMatch(filter):
			verdict.Blocked = true
			verdict.Filters = append(verdict.Filters, name)
		case blockingSkipped(filter):
			verdict.Skipped = append(verdict.Skipped, name)
		case sensitiveDataMatch(filter):
			verdict.Reported = append(verdict.Reported, name)
		}
	}

	slices.Sort(verdict.Filters)
	slices.Sort(verdict.Skipped)
	slices.Sort(verdict.Reported)

	return verdict, nil
}

// blockingMatch reports whether a filter other than sensitive data detection found something unsafe to send
func blockingMatch(filter *modelarmorpb.FilterResult) bool {
	return slices.Contains([]modelarmorpb.FilterMatchState{
		filter.GetPiAndJailbreakFilterResult().GetMatchState(),
		filter.GetRaiFilterResult().GetMatchState(),
		filter.GetMaliciousUriFilterResult().GetMatchState(),
		filter.GetCsamFilterFilterResult().GetMatchState(),
		filter.GetVirusScanFilterResult().GetMatchState(),
	}, modelarmorpb.FilterMatchState_MATCH_FOUND)
}

// blockingRan reports whether a filter that would block the part ran to completion
func blockingRan(filter *modelarmorpb.FilterResult) bool {
	return slices.Contains(blockingExecutionStates(filter), modelarmorpb.FilterExecutionState_EXECUTION_SUCCESS)
}

// blockingExecutionStates are the execution states of the blocking filters a result can hold
func blockingExecutionStates(filter *modelarmorpb.FilterResult) []modelarmorpb.FilterExecutionState {
	return []modelarmorpb.FilterExecutionState{
		filter.GetPiAndJailbreakFilterResult().GetExecutionState(),
		filter.GetRaiFilterResult().GetExecutionState(),
		filter.GetMaliciousUriFilterResult().GetExecutionState(),
		filter.GetCsamFilterFilterResult().GetExecutionState(),
		filter.GetVirusScanFilterResult().GetExecutionState(),
	}
}

// blockingSkipped reports whether a filter that would block the part did not run
func blockingSkipped(filter *modelarmorpb.FilterResult) bool {
	return slices.Contains(blockingExecutionStates(filter), modelarmorpb.FilterExecutionState_EXECUTION_SKIPPED)
}

// sensitiveDataMatch reports whether the filter found sensitive data, which reports legitimately contain
func sensitiveDataMatch(filter *modelarmorpb.FilterResult) bool {
	return slices.Contains([]modelarmorpb.FilterMatchState{
		filter.GetSdpFilterResult().GetInspectResult().GetMatchState(),
		filter.GetSdpFilterResult().GetDeidentifyResult().GetMatchState(),
	}, modelarmorpb.FilterMatchState_MATCH_FOUND)
}
