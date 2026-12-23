package graph

import (
	"defendit/pkg/config"
	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/database/knowledge"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/providers"
	"defendit/pkg/server/auth"
	"defendit/pkg/server/update"
	"defendit/pkg/templates"
	"defendit/pkg/timezone"

	"github.com/sirupsen/logrus"
	"github.com/vxcontrol/cloud/anonymizer"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	DB              database.Querier
	Config          *config.Config
	Logger          *logrus.Entry
	TokenCache      *auth.TokenCache
	DefaultPrompter templates.Prompter
	ProvidersCtrl   providers.ProviderController
	Controller      controller.FlowController
	Reports         controller.ReportController
	AttackReader    controller.AttackReader
	Subscriptions   subscriptions.SubscriptionsController
	Knowledge       knowledge.KnowledgeStore
	Replacer        anonymizer.Replacer
	Updates         *update.Service
	Timezones       *timezone.Catalog
}
