package providers

import (
	"context"
	"testing"

	"defendit/pkg/database"
	"defendit/pkg/providers/pconfig"
	"defendit/pkg/providers/provider"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/vxcontrol/langchaingo/llms"
	"github.com/vxcontrol/langchaingo/llms/streaming"
)

type reportWriter struct {
	provider.Provider
	agent pconfig.ProviderOptionsType
	chain []llms.MessageContent
}

func (w *reportWriter) CallEx(
	ctx context.Context, agent pconfig.ProviderOptionsType, chain []llms.MessageContent, _ streaming.Callback,
) (*llms.ContentResponse, error) {
	w.agent, w.chain = agent, chain
	return &llms.ContentResponse{Choices: []*llms.ContentChoice{{Content: "The shop is exposed."}}}, ctx.Err()
}

func (w *reportWriter) Model(pconfig.ProviderOptionsType) string { return "writer" }
func (w *reportWriter) Type() provider.ProviderType              { return provider.ProviderCustom }
func (w *reportWriter) GetUsage(map[string]any) pconfig.CallUsage {
	return pconfig.CallUsage{Input: 11, Output: 5}
}
func (w *reportWriter) GetPriceInfo(pconfig.ProviderOptionsType) *pconfig.PriceInfo {
	return &pconfig.PriceInfo{Input: 1_000_000, Output: 2_000_000}
}

type reportChainDB struct {
	database.Querier
	chains []database.CreateMsgChainParams
}

func (q *reportChainDB) CreateMsgChain(ctx context.Context, arg database.CreateMsgChainParams) (database.Msgchain, error) {
	q.chains = append(q.chains, arg)
	return database.Msgchain{}, ctx.Err()
}

func TestPerformers_ReportCompleter_ChargesTheCallToTheFlowAsReporterWork(t *testing.T) {
	db, writer := &reportChainDB{}, &reportWriter{}

	answer, err := ReportCompleter(db, writer, 42)(t.Context(), "You write reports", "Summarize")

	require.NoError(t, err)
	assert.Equal(t, "The shop is exposed.", answer)
	assert.Equal(t, []llms.MessageContent{
		llms.TextParts(llms.ChatMessageTypeSystem, "You write reports"),
		llms.TextParts(llms.ChatMessageTypeHuman, "Summarize"),
	}, writer.chain)
	require.Len(t, db.chains, 1)
	chain := db.chains[0]
	assert.Equal(t, database.MsgchainType("reporter"), chain.Type)
	assert.Equal(t, int64(42), chain.FlowID)
	assert.False(t, chain.TaskID.Valid || chain.SubtaskID.Valid)
	assert.Equal(t, []int64{11, 5}, []int64{chain.UsageIn, chain.UsageOut})
	assert.InDelta(t, 11, chain.UsageCostIn, 0.001)
	assert.InDelta(t, 10, chain.UsageCostOut, 0.001)
}
