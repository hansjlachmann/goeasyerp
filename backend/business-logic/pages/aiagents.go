package pages

import (
	"github.com/hansjlachmann/goeasyerp/backend/business-logic/tables"
	"github.com/hansjlachmann/goeasyerp/backend/foundation/pages"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// Pages 921 AI Agents and 922 AI Agent Card: Cost Today and Runs to Review, read from the runs
// in the agent's company (the agent is global, its runs are the company's)
func init() {
	for _, pageID := range []int{921, 922} {
		pages.OnAfterGetRecord(pageID, func(rec *gtables.AIAgent, page *pages.Control) {
			page.SetValue("cost_today", tables.AIAgentCostToday(rec))
			page.SetValue("runs_to_review", tables.AIAgentRunsToReview(rec))
		})
	}
}
