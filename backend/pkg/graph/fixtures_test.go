package graph

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"defendit/pkg/database"
)

// errStoppedBeforeTokenCache ends CreateAPIToken at its insert: the token cache after it needs gorm.
var errStoppedBeforeTokenCache = errors.New("the token cache is not wired in this test")

// graphWrite records a write only on a live context, the way the real write fails on a done one.
func graphWrite(ctx context.Context, record func()) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	record()
	return nil
}

// graphDB records the writes a test asserts on, so a test tells a refused mutation from one that reached the database.
type graphDB struct {
	database.Querier

	flowOwner       int64
	flowSettings    database.Flow
	settingsWrites  []database.UpdateFlowRunSettingsParams
	resources       []database.UserResource
	provider        database.Provider
	promptFound     bool
	templateMissing bool

	promptDeletes    int
	createdTokens    []database.CreateAPITokenParams
	updatedTokens    []database.UpdateUserAPITokenParams
	createdTemplates []database.CreateFlowTemplateParams
	updatedTemplates []database.UpdateFlowTemplateParams
	favorites        []database.AddFavoriteFlowParams
	droppedFavorites []database.DeleteFavoriteFlowParams
	deletedFlows     []int64
	flowTitles       []string
	knowledgeRenames []database.UpdateKnowledgeDocumentMetadataParams

	mcpServers []database.McpServer
	plugins    []database.Plugin

	findings    []database.Finding
	attackNodes []database.AttackNode
	attackEdges []database.AttackEdge
}

func (db *graphDB) GetFlowFindings(ctx context.Context, _ int64) ([]database.Finding, error) {
	return db.findings, ctx.Err()
}

func (db *graphDB) GetFlowAttackNodes(ctx context.Context, _ int64) ([]database.AttackNode, error) {
	return db.attackNodes, ctx.Err()
}

func (db *graphDB) GetFlowAttackEdges(ctx context.Context, _ int64) ([]database.AttackEdge, error) {
	return db.attackEdges, ctx.Err()
}

func (db *graphDB) GetFindingAttackNode(ctx context.Context, _ database.GetFindingAttackNodeParams) (database.AttackNode, error) {
	return database.AttackNode{}, errors.Join(sql.ErrNoRows, ctx.Err())
}

func (db *graphDB) GetAttackNodesByRefs(ctx context.Context, _ database.GetAttackNodesByRefsParams) ([]database.AttackNode, error) {
	return nil, ctx.Err()
}

func (db *graphDB) CountFlowAttackChain(ctx context.Context, _ int64) (database.CountFlowAttackChainRow, error) {
	return database.CountFlowAttackChainRow{}, ctx.Err()
}

func (db *graphDB) UpsertAttackNode(ctx context.Context, arg database.UpsertAttackNodeParams) (database.AttackNode, error) {
	node := database.AttackNode{ID: int64(len(db.attackNodes) + 1), Kind: arg.Kind, Key: arg.Key, Properties: arg.Properties}
	return node, graphWrite(ctx, func() { db.attackNodes = append(db.attackNodes, node) })
}

func (db *graphDB) GetAttackEdgesFrom(ctx context.Context, _ database.GetAttackEdgesFromParams) ([]database.AttackEdge, error) {
	return nil, ctx.Err()
}

func (db *graphDB) UpsertAttackEdge(ctx context.Context, arg database.UpsertAttackEdgeParams) (database.AttackEdge, error) {
	edge := database.AttackEdge{FromID: arg.FromID, ToID: arg.ToID, Kind: arg.Kind}
	return edge, graphWrite(ctx, func() { db.attackEdges = append(db.attackEdges, edge) })
}

func ownedRow[T any](ctx context.Context, rows []T, owned func(T) bool) (T, error) {
	for _, row := range rows {
		if owned(row) {
			return row, ctx.Err()
		}
	}
	var none T
	return none, sql.ErrNoRows
}

func (db *graphDB) GetUserMcpServers(ctx context.Context, userID int64) ([]database.McpServer, error) {
	return slices.DeleteFunc(slices.Clone(db.mcpServers), func(s database.McpServer) bool { return s.UserID != userID }), ctx.Err()
}

func (db *graphDB) GetUserMcpServer(ctx context.Context, arg database.GetUserMcpServerParams) (database.McpServer, error) {
	return ownedRow(ctx, db.mcpServers, func(s database.McpServer) bool { return s.ID == arg.ID && s.UserID == arg.UserID })
}

func (db *graphDB) DeleteMcpServer(ctx context.Context, arg database.DeleteMcpServerParams) (database.McpServer, error) {
	return ownedRow(ctx, db.mcpServers, func(s database.McpServer) bool { return s.ID == arg.ID && s.UserID == arg.UserID })
}

func (db *graphDB) GetUserPlugins(ctx context.Context, userID int64) ([]database.Plugin, error) {
	return slices.DeleteFunc(slices.Clone(db.plugins), func(p database.Plugin) bool { return p.UserID != userID }), ctx.Err()
}

func (db *graphDB) GetUserPluginSkills(ctx context.Context, _ int64) ([]database.GetUserPluginSkillsRow, error) {
	return []database.GetUserPluginSkillsRow{{ID: 9, Name: "subdomains", FileNames: json.RawMessage(`[]`), PluginID: 5}}, ctx.Err()
}

func (db *graphDB) SetPluginEnabled(ctx context.Context, arg database.SetPluginEnabledParams) (database.Plugin, error) {
	plugin, err := ownedRow(ctx, db.plugins, func(p database.Plugin) bool { return p.ID == arg.ID && p.UserID == arg.UserID })
	plugin.Enabled = arg.Enabled
	return plugin, err
}

func (db *graphDB) DeletePlugin(ctx context.Context, arg database.DeletePluginParams) (database.Plugin, error) {
	return ownedRow(ctx, db.plugins, func(p database.Plugin) bool { return p.ID == arg.ID && p.UserID == arg.UserID })
}

func (db *graphDB) GetUserKnowledgeDocument(
	_ context.Context, arg database.GetUserKnowledgeDocumentParams,
) (database.GetUserKnowledgeDocumentRow, error) {
	return database.GetUserKnowledgeDocumentRow{
		ID:        arg.Uuid,
		Document:  "nmap reports 22 and 443",
		Cmetadata: sql.NullString{String: `{"doc_type":"answer","answer_type":"other","user_id":1,"question":"old"}`, Valid: true},
	}, nil
}

func (db *graphDB) UpdateKnowledgeDocumentMetadata(
	ctx context.Context, arg database.UpdateKnowledgeDocumentMetadataParams,
) (database.UpdateKnowledgeDocumentMetadataRow, error) {
	row := database.UpdateKnowledgeDocumentMetadataRow{
		ID: arg.Uuid.String, Document: "nmap reports 22 and 443",
		Cmetadata: sql.NullString{String: string(arg.Cmetadata.RawMessage), Valid: true},
	}
	return row, graphWrite(ctx, func() { db.knowledgeRenames = append(db.knowledgeRenames, arg) })
}

func (db *graphDB) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	flow := db.flowSettings
	flow.ID, flow.UserID = id, db.flowOwner
	return flow, ctx.Err()
}

func (db *graphDB) UpdateFlowRunSettings(
	ctx context.Context, arg database.UpdateFlowRunSettingsParams,
) (database.Flow, error) {
	err := graphWrite(ctx, func() { db.settingsWrites = append(db.settingsWrites, arg) })
	return database.Flow{ID: arg.ID, UserID: db.flowOwner}, err
}

func (db *graphDB) GetFlowContainers(ctx context.Context, _ int64) ([]database.Container, error) {
	return nil, ctx.Err()
}

func (db *graphDB) GetAssistant(ctx context.Context, id int64) (database.Assistant, error) {
	return database.Assistant{ID: id}, ctx.Err()
}

func (db *graphDB) GetUserResourcesByIDs(context.Context, []int64) ([]database.UserResource, error) {
	return db.resources, nil
}

func (db *graphDB) GetAllResourcesRoot(context.Context) ([]database.UserResource, error) {
	return db.resources, nil
}

func (db *graphDB) GetUserProvider(context.Context, database.GetUserProviderParams) (database.Provider, error) {
	return db.provider, nil
}

func (db *graphDB) GetUserProviders(context.Context, int64) ([]database.Provider, error) {
	return nil, nil
}

func (db *graphDB) GetUser(_ context.Context, id int64) (database.GetUserRow, error) {
	return database.GetUserRow{ID: id, Hash: "user-hash", RoleID: 2}, nil
}

func (db *graphDB) GetUserPrompt(context.Context, database.GetUserPromptParams) (database.Prompt, error) {
	if !db.promptFound {
		return database.Prompt{}, sql.ErrNoRows
	}
	return database.Prompt{ID: 1, UserID: 1}, nil
}

func (db *graphDB) DeleteUserPrompt(ctx context.Context, _ database.DeleteUserPromptParams) error {
	return graphWrite(ctx, func() { db.promptDeletes++ })
}

func (db *graphDB) CreateAPIToken(ctx context.Context, arg database.CreateAPITokenParams) (database.ApiToken, error) {
	err := graphWrite(ctx, func() { db.createdTokens = append(db.createdTokens, arg) })
	return database.ApiToken{}, cmp.Or(err, errStoppedBeforeTokenCache)
}

func (db *graphDB) GetUserAPITokenByTokenID(
	_ context.Context, arg database.GetUserAPITokenByTokenIDParams,
) (database.ApiToken, error) {
	return database.ApiToken{
		ID:      5,
		TokenID: arg.TokenID,
		UserID:  arg.UserID,
		Name:    sql.NullString{String: "stored name", Valid: true},
		Status:  database.TokenStatusActive,
	}, nil
}

func (db *graphDB) UpdateUserAPIToken(ctx context.Context, arg database.UpdateUserAPITokenParams) (database.ApiToken, error) {
	err := graphWrite(ctx, func() { db.updatedTokens = append(db.updatedTokens, arg) })
	return database.ApiToken{ID: arg.ID, UserID: arg.UserID, Name: arg.Name, Status: arg.Status}, err
}

func (db *graphDB) CreateFlowTemplate(
	ctx context.Context, arg database.CreateFlowTemplateParams,
) (database.FlowTemplate, error) {
	err := graphWrite(ctx, func() { db.createdTemplates = append(db.createdTemplates, arg) })
	return database.FlowTemplate{ID: 1, UserID: arg.UserID, Title: arg.Title, Text: arg.Text}, err
}

func (db *graphDB) GetFlowTemplate(_ context.Context, arg database.GetFlowTemplateParams) (database.FlowTemplate, error) {
	if db.templateMissing {
		return database.FlowTemplate{}, sql.ErrNoRows
	}
	return database.FlowTemplate{ID: arg.ID, UserID: arg.UserID, Title: "stored title", Text: "stored text"}, nil
}

func (db *graphDB) UpdateFlowTemplate(
	ctx context.Context, arg database.UpdateFlowTemplateParams,
) (database.FlowTemplate, error) {
	err := graphWrite(ctx, func() { db.updatedTemplates = append(db.updatedTemplates, arg) })
	return database.FlowTemplate{ID: arg.ID, UserID: arg.UserID, Title: arg.Title, Text: arg.Text}, err
}

func (db *graphDB) AddFavoriteFlow(ctx context.Context, arg database.AddFavoriteFlowParams) (database.UserPreference, error) {
	err := graphWrite(ctx, func() { db.favorites = append(db.favorites, arg) })
	return database.UserPreference{UserID: arg.UserID}, err
}

func (db *graphDB) DeleteFlow(ctx context.Context, id int64) (database.Flow, error) {
	err := graphWrite(ctx, func() { db.deletedFlows = append(db.deletedFlows, id) })
	return database.Flow{ID: id, UserID: db.flowOwner}, err
}

func (db *graphDB) DeleteFlowMemoryDocuments(ctx context.Context, _ sql.NullString) error {
	return ctx.Err()
}

func (db *graphDB) DeleteFavoriteFlow(
	ctx context.Context, arg database.DeleteFavoriteFlowParams,
) (database.UserPreference, error) {
	err := graphWrite(ctx, func() { db.droppedFavorites = append(db.droppedFavorites, arg) })
	return database.UserPreference{UserID: arg.UserID}, err
}

func (db *graphDB) UpdateFlowTitle(ctx context.Context, arg database.UpdateFlowTitleParams) (database.Flow, error) {
	err := graphWrite(ctx, func() { db.flowTitles = append(db.flowTitles, arg.Title) })
	return database.Flow{ID: arg.ID, UserID: db.flowOwner, Title: arg.Title}, err
}

func graphUserContext(uid uint64, perms ...string) context.Context {
	return SetUserPermissions(SetUserID(context.Background(), uid), perms)
}

func strPtr(s string) *string {
	return &s
}

func (db *graphDB) GetUserPluginProfiles(context.Context, int64) ([]database.GetUserPluginProfilesRow, error) {
	return nil, nil
}
