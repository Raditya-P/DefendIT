package controller

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"defendit/pkg/attack"
	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/providers"
	"defendit/pkg/providers/provider"
	"defendit/pkg/report"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
)

const (
	attackReadTimeout = 30 * time.Minute
	// Ids offered to the model, so that a later part links to what an earlier one stored.
	attackKnownIDs = 150
)

// ErrAttackReadBusy is returned while the results of the flow are already being read.
var ErrAttackReadBusy = errors.New("the results of this flow are already being read")

// AttackReader reads the stored results of a flow into its attack chain. Its state lives in
// memory: after a restart nothing is being read, and what was stored stays.
type AttackReader interface {
	// Read starts in the background and returns once the flow is marked as being read.
	Read(ctx context.Context, flow database.Flow) error
	// State tells whether the flow is being read and what went wrong the last time.
	State(flowID int64) (reading bool, failure string)
}

type attackReadState struct {
	reading bool
	failure string
}

type attackReader struct {
	db    database.Querier
	provs providers.ProviderController
	subs  subscriptions.SubscriptionsController

	mx     sync.Mutex
	states map[int64]attackReadState
}

func NewAttackReader(
	db database.Querier,
	provs providers.ProviderController,
	subs subscriptions.SubscriptionsController,
) AttackReader {
	return &attackReader{db: db, provs: provs, subs: subs, states: map[int64]attackReadState{}}
}

func (ar *attackReader) State(flowID int64) (bool, string) {
	ar.mx.Lock()
	defer ar.mx.Unlock()
	return ar.states[flowID].reading, ar.states[flowID].failure
}

func (ar *attackReader) set(flowID int64, state attackReadState) {
	ar.mx.Lock()
	defer ar.mx.Unlock()
	ar.states[flowID] = state
}

func (ar *attackReader) Read(ctx context.Context, flow database.Flow) error {
	ar.mx.Lock()
	if ar.states[flow.ID].reading {
		ar.mx.Unlock()
		return ErrAttackReadBusy
	}
	ar.states[flow.ID] = attackReadState{reading: true}
	ar.mx.Unlock()

	pub := ar.subs.NewFlowPublisher(flow.UserID, flow.ID)
	pub.AttackChainChanged(ctx)

	detached := context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(detached, attackReadTimeout)
		defer cancel()

		err := ar.read(ctx, flow, NewAttackRecorder(ar.db, flow.ID, pub))
		if err != nil {
			logrus.WithContext(ctx).WithError(err).WithField("flow_id", flow.ID).
				Warn("failed to read the results into the attack chain")
		}
		ar.set(flow.ID, attackReadState{failure: reportError(err)})
		pub.AttackChainChanged(detached)
	}()
	return nil
}

func (ar *attackReader) read(ctx context.Context, flow database.Flow, recorder *AttackRecorder) error {
	// Findings and scans need no model, so they are in the chain even when the model fails.
	if err := recorder.SyncFindings(ctx); err != nil {
		return err
	}
	outputs, err := ar.outputs(ctx, recorder)
	if err != nil {
		return err
	}
	work, err := (&reportController{db: ar.db}).work(ctx, flow.ID)
	if err != nil {
		return err
	}

	// The written results come last: when there is too much to read, the oldest pieces go.
	pieces := outputs
	for _, item := range work {
		pieces = append(pieces, fmt.Sprintf("## Work: %s [%s]\n%s\nResult: %s",
			report.OneLine(item.Title), item.Status, item.Input, item.Result))
	}
	chunks, dropped := attack.Chunks(pieces)
	if len(chunks) == 0 {
		return errors.New("the flow has no results to read yet")
	}

	prv, err := ar.provs.GetProvider(ctx, provider.ProviderName(flow.ModelProviderName), flow.UserID)
	if err != nil {
		return fmt.Errorf("the model provider %q of the flow is not available: %w", flow.ModelProviderName, err)
	}
	complete := providers.ReportCompleter(ar.db, prv, flow.ID)

	var failures []error
	for i, chunk := range chunks {
		if _, err := ar.db.GetFlow(ctx, flow.ID); err != nil {
			return fmt.Errorf("the flow is gone: %w", err)
		}
		if err := ar.readPart(ctx, complete, recorder, chunk); err != nil {
			failures = append(failures, fmt.Errorf("part %d of %d: %w", i+1, len(chunks), err))
			if ctx.Err() != nil {
				break
			}
		}
	}
	if dropped > 0 {
		failures = append(failures, fmt.Errorf("the results are too long: the oldest %d parts were not read", dropped))
	}
	return errors.Join(failures...)
}

func (ar *attackReader) readPart(
	ctx context.Context,
	complete report.Completer,
	recorder *AttackRecorder,
	chunk string,
) error {
	known, err := ar.db.GetLatestAttackNodes(ctx, database.GetLatestAttackNodesParams{
		FlowID: recorder.flowID, MaxRows: attackKnownIDs,
	})
	if err != nil {
		return fmt.Errorf("failed to get attack nodes: %w", err)
	}
	var user strings.Builder
	user.WriteString("Already known ids:\n")
	for _, node := range known {
		fmt.Fprintf(&user, "%s:%s\n", node.Kind, node.Key)
	}
	fmt.Fprintf(&user, "\n<record>\n%s</record>", chunk)

	answer, err := complete(ctx, attack.ReaderPrompt, user.String())
	if err != nil {
		return err
	}
	facts, err := attack.ParseFacts(answer)
	if err != nil {
		return err
	}
	_, err = recorder.RecordAttackFacts(ctx, facts, nil, nil)
	return err
}

// outputs pages through the raw output of the tools, stores what scans in it say and returns the
// newest pieces of it, as many as a reading can take.
func (ar *attackReader) outputs(ctx context.Context, recorder *AttackRecorder) ([]string, error) {
	const keep = 4 << 20

	page := database.GetFlowEvidenceParams{FlowID: recorder.flowID, PageSize: evidencePageSize}
	// What a search engine returns is about the world, not the target; the browser visits the target.
	page.Tools = []string{tools.BrowserToolName}

	var pieces []string
	size := 0
	for {
		rows, err := ar.db.GetFlowEvidence(ctx, page)
		if err != nil {
			return nil, fmt.Errorf("failed to get the output of the flow: %w", err)
		}
		for _, row := range rows {
			// 3 is the terminal and 5 a tool call; inputs are part of the work, read separately.
			if row.Source != 3 && row.Source != 5 {
				continue
			}
			if attack.HasScan(row.Body) {
				if _, err := recorder.Record(ctx, attack.Build(attack.ParseScan(row.Body)), nil, nil); err != nil {
					return nil, err
				}
			}
			piece := "## Output of a tool\n" + attack.Plain(row.Body)
			pieces = append(pieces, piece)
			size += len(piece)
			for size > keep && len(pieces) > 1 {
				size -= len(pieces[0])
				pieces = pieces[1:]
			}
		}
		if len(rows) < evidencePageSize {
			return pieces, nil
		}
		page.AfterSource, page.AfterID = rows[len(rows)-1].Source, rows[len(rows)-1].ID
	}
}
