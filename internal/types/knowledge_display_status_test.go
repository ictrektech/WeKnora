package types

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKnowledgeDisplayStatusJSON(t *testing.T) {
	for _, tt := range []struct {
		name, parse, summary, display string
	}{
		{"summary failed", ParseStatusCompleted, SummaryStatusFailed, KnowledgeDisplayStatusPartial},
		{"summary completed", ParseStatusCompleted, SummaryStatusCompleted, ParseStatusCompleted},
		{"summary disabled", ParseStatusCompleted, SummaryStatusNone, ParseStatusCompleted},
		{"legacy row", ParseStatusCompleted, "", ParseStatusCompleted},
		{"summary retry in flight", ParseStatusCompleted, SummaryStatusProcessing, ParseStatusCompleted},
		{"pending", ParseStatusPending, SummaryStatusFailed, ParseStatusPending},
		{"processing", ParseStatusProcessing, SummaryStatusFailed, ParseStatusProcessing},
		{"finalizing", ParseStatusFinalizing, SummaryStatusFailed, ParseStatusFinalizing},
		{"parse failed", ParseStatusFailed, SummaryStatusFailed, ParseStatusFailed},
		{"cancelled", ParseStatusCancelled, SummaryStatusFailed, ParseStatusCancelled},
		{"manual draft", ManualKnowledgeStatusDraft, SummaryStatusNone, ManualKnowledgeStatusDraft},
		{"deleting", ParseStatusDeleting, SummaryStatusFailed, ParseStatusDeleting},
	} {
		t.Run(tt.name, func(t *testing.T) {
			knowledge := Knowledge{ParseStatus: tt.parse, SummaryStatus: tt.summary}
			body, err := json.Marshal(knowledge)
			require.NoError(t, err)

			var response map[string]any
			require.NoError(t, json.Unmarshal(body, &response))
			require.Equal(t, tt.display, response["display_status"])
			require.Equal(t, tt.parse, response["parse_status"])
			require.Equal(t, tt.summary, response["summary_status"])
		})
	}
}
