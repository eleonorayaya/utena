package session

import (
	"testing"

	"github.com/eleonorayaya/utena/internal/jobs"
	"github.com/stretchr/testify/assert"
)

func TestSessionModule_DoesNotPollPRActivity(t *testing.T) {
	svc := jobs.NewJobService()
	(&SessionModule{}).RegisterJobs(svc)
	assert.Error(t, svc.TriggerJob("session.pr_activity"))
	assert.NoError(t, svc.TriggerJob("session.branches"))
}
