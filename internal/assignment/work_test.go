package assignment_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/host"
	"github.com/eleonorayaya/utena/internal/model"
	"github.com/eleonorayaya/utena/internal/person"
	"github.com/eleonorayaya/utena/internal/project"
	"github.com/eleonorayaya/utena/internal/repo"
	"github.com/eleonorayaya/utena/internal/roster"
)

func workItem(id, typ, assignee string, labels ...string) string {
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = fmt.Sprintf("%q", l)
	}
	s := fmt.Sprintf(`{"id":%q,"title":"T","status":"open","issue_type":%q,"labels":[%s]`, id, typ, strings.Join(quoted, ","))
	if assignee != "" {
		s += fmt.Sprintf(`,"assignee":%q`, assignee)
	}
	return s + "}"
}

func items(list ...string) string { return "[" + strings.Join(list, ",") + "]" }

func (w *world) agent(ws, name string, tags ...string) {
	w.t.Helper()
	id := "c-" + name
	_, err := w.c.AddAgent(context.Background(), ws, api.CreateAgentRequest{Name: name, Kind: "claude", ConversationID: &id, Tags: tags})
	require.NoError(w.t, err)
}

func (w *world) actors() []string {
	var out []string
	for _, c := range w.utena.Work.Shim.Calls() {
		out = append(out, c.Args[1])
	}
	return out
}

func TestWorkCaller_NoHeaderIsTheOwnerAndAHeaderNamesTheRosterAgent(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl", "role:impl")
	w.utena.Work.Shim.Reply("[]", "", 0)

	_, err := w.c.ListWork(context.Background(), api.WorkQuery{})
	require.NoError(t, err)
	_, err = w.c.As("ws-a", "impl").ListWork(context.Background(), api.WorkQuery{Mine: true})
	require.NoError(t, err)

	assert.Equal(t, []string{"owner", "ws-a.impl"}, w.actors())
}

func TestWorkCaller_AnAgentSeesOnlyItsWorkspacesGoals(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()

	list, err := w.c.As("ws-a", "impl").ListWork(ctx, api.WorkQuery{})
	require.NoError(t, err)
	assert.True(t, list.NoGoals)
	assert.Empty(t, w.utena.Work.Shim.Calls())

	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	w.utena.Work.Shim.ReplyFor("list", items(workItem("ut-1", "epic", "", "project:alpha"), workItem("ut-2", "epic", "", "project:alpha")), "", 0)
	list, err = w.c.As("ws-a", "impl").ListWork(ctx, api.WorkQuery{})
	require.NoError(t, err)
	assert.False(t, list.NoGoals)
	require.Len(t, list.Items, 1)
	assert.Equal(t, "ut-1", list.Items[0].ID)
	assert.Equal(t, "goal", list.Items[0].Type)
}

func TestWorkCaller_RefusalsAreInvalidOrNotFoundWithNoBdCall(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	tests := map[string]struct {
		header string
		want   apperror.Category
		msg    string
	}{
		"no dot":             {"impl", apperror.Invalid, "WORKSPACE.AGENT"},
		"bad characters":     {"WS-A.impl", apperror.Invalid, "WORKSPACE.AGENT"},
		"an unknown agent":   {"ws-a.ghost", apperror.NotFound, "agent ghost is not in workspace ws-a on the utena server"},
		"an unknown ws":      {"nows.impl", apperror.NotFound, "agent impl is not in workspace nows on the utena server"},
		"an extra dot":       {"ws-a.impl.x", apperror.Invalid, "WORKSPACE.AGENT"},
		"an empty workspace": {".impl", apperror.Invalid, "WORKSPACE.AGENT"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, w.utena.URL+"/work", nil)
			require.NoError(t, err)
			req.Header.Set(api.CallerHeader, tc.header)
			resp, err := w.utena.HTTP.Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			var body apperror.Body
			require.NoError(t, jsonDecode(resp, &body))

			assert.Equal(t, apperror.Status(tc.want), resp.StatusCode)
			assert.Contains(t, body.Error.Message, tc.msg)
		})
	}
	assert.Empty(t, w.utena.Work.Shim.Calls())
}

func TestWorkEdit_RoutesMapRefusalsToTheirStatuses(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)

	require.NoError(t, w.c.RetitleWork(ctx, "ut-1.1", "New"))
	require.NoError(t, w.c.AddWorkAfter(ctx, "ut-1.1", []string{"ut-2"}))
	require.NoError(t, w.c.RemoveWorkAfter(ctx, "ut-1.1", "ut-3"))
	var calls [][]string
	for _, c := range shim.Calls() {
		calls = append(calls, c.Args[4:])
	}
	assert.Equal(t, [][]string{{"update", "ut-1.1", "--title=New"}, {"show", "ut-1.1", "--json", "--readonly"}, {"dep", "add", "ut-1.1", "ut-2"}, {"dep", "rm", "ut-1.1", "ut-3"}}, calls)

	shim.ReplyFor("dep", "", "Error: adding dependency would create a cycle", 1)
	var apiErr *api.Error
	require.ErrorAs(t, w.c.AddWorkAfter(ctx, "ut-1.1", []string{"ut-2"}), &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.Status)

	shim.ReplyFor("show", items(workItem("ut-1", "gate", "", "project:alpha")), "", 0)
	require.ErrorAs(t, w.c.AddWorkAfter(ctx, "ut-1", []string{"ut-2"}), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)

	require.ErrorAs(t, w.c.RetitleWork(ctx, "ut-1", ""), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
}

func TestWorkClose_ForceIsTheOwnersAndTheClaimsListOnlyInProgressItems(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "ws-a.impl", "project:alpha")), "", 0)

	var apiErr *api.Error
	require.ErrorAs(t, w.c.As("ws-a", "impl").CloseWork(ctx, "ut-1.1", "x", true), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
	assert.Empty(t, shim.Calls())

	require.NoError(t, w.c.CloseWork(ctx, "ut-1.1", "cancelled", true))
	shim.ReplyFor("list", "[]", "", 0)
	claims, err := w.c.WorkspaceClaims(ctx, "ws-a")
	require.NoError(t, err)
	assert.Empty(t, claims.Held["ws-a.impl"])

	calls := shim.Calls()
	require.Len(t, calls, 3)
	assert.Equal(t, []string{"close", "ut-1.1", "--force", "--reason=cancelled"}, calls[1].Args[4:])
	assert.Contains(t, calls[2].Args, "in_progress")
}

func TestWorkAssign_SendsNoCallerAndNeedsNoHostOfTheCaller(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	w.utena.Work.Shim.ReplyFor("show", items(workItem("ut-7", "epic", "", "project:alpha")), "", 0)

	require.NoError(t, w.c.AssignWork(ctx, "ut-7", "ws-far", ""))

	goals, err := w.c.ListGoals(ctx, "ws-far")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-7", Project: "alpha"}}, goals)
	assert.Equal(t, []string{"owner"}, w.actors())
}

func newService(w *world) *assignment.Service {
	db := w.utena.DB
	hosts := host.NewService(host.NewStore(db))
	repos := repo.NewService(repo.NewStore(db), repo.NewCheckoutStore(db))
	rosters := roster.NewService(roster.NewStore(db), hosts)
	projects := project.NewService(project.NewStore(db), hosts, repos, w.utena.Work.Client)
	return assignment.NewService(assignment.NewStore(db), hosts, rosters, projects, w.utena.Work.Client, person.NewService(person.NewStore(db), func() time.Time { return time.Now().UTC() }))
}

func TestWorkMove_ARequestThatIsCancelledStillFinishesTheWholeMove(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	shim := w.utena.Work.Shim
	shim.ReplyWhen([]string{"show", "ut-1"}, items(workItem("ut-1", "epic", "", "project:alpha")), "", 0)
	shim.ReplyWhen([]string{"children", "ut-1"}, items(workItem("ut-1.1", "task", "", "project:alpha"), workItem("ut-1.2", "task", "", "project:alpha")), "", 0)
	shim.ReplyWhen([]string{"children", "ut-1.1"}, "[]", "", 0)
	shim.ReplyWhen([]string{"children", "ut-1.2"}, "[]", "", 0)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()

	require.NoError(t, newService(w).Move(cancelled, assignment.Owner, "ut-1", "beta"))

	var adds, removes []string
	for _, c := range shim.Calls() {
		if len(c.Args) > 6 && c.Args[4] == "label" {
			if c.Args[5] == "add" {
				adds = append(adds, c.Args[6])
			} else {
				removes = append(removes, c.Args[6])
			}
		}
	}
	assert.Equal(t, []string{"ut-1", "ut-1.1", "ut-1.2"}, adds)
	assert.Equal(t, []string{"ut-1", "ut-1.1", "ut-1.2"}, removes)
	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Equal(t, []api.Goal{{ID: "ut-1", Project: "beta"}}, goals)
}

func TestWorkClaims_HeldPerAgentAndReadyToMergeScopedToTheGoals(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-pj", "alpha"))
	shim := w.utena.Work.Shim
	shim.ReplyWhen([]string{"list", "--status", "in_progress"}, items(
		workItem("ut-pj.2", "task", "ws-a.b"), workItem("ut-pj.10", "task", "ws-a.a"), workItem("ut-pj.3", "task", "ws-a.a"), workItem("ut-9.1", "task", "ws-b.a"), workItem("ut-9.2", "task", "owner"),
	), "", 0)
	shim.ReplyWhen([]string{"list", "-l", "ready-to-merge"}, items(workItem("ut-pj.4", "task", ""), workItem("ut-pjx.1", "task", "")), "", 0)

	got, err := w.c.WorkspaceClaims(ctx, "ws-a")

	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"a": {"ut-pj.10", "ut-pj.3"}, "b": {"ut-pj.2"}}, got.Held)
	assert.Equal(t, []string{"ut-pj.4"}, got.ReadyToMerge)

	got, err = w.c.WorkspaceClaims(ctx, "ws-b")
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{"a": {"ut-9.1"}}, got.Held)
	assert.Empty(t, got.ReadyToMerge, "no goals, no ready-to-merge read")
}

func TestWorkRelease_AgentAndWorkspaceHandBackAndStuckMarking(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	w.agent("ws-a", "a1")
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-pj", "alpha"))
	shim := w.utena.Work.Shim
	shim.ReplyWhen([]string{"list", "--status", "in_progress", "--assignee", "ws-a.a1"}, items(workItem("ut-pj.1", "task", "ws-a.a1", "stuck"), workItem("ut-pj.2", "task", "ws-a.a1")), "", 0)
	shim.ReplyWhen([]string{"list", "--status", "in_progress"}, items(workItem("ut-pj.1", "task", "ws-a.a1"), workItem("ut-9.1", "task", "ws-b.a1")), "", 0)
	shim.ReplyWhen([]string{"show", "ut-pj"}, items(workItem("ut-pj", "epic", "", "project:alpha")), "", 0)

	tagged, err := w.c.MarkStuck(ctx, "ws-a", "a1", "needs help")
	require.NoError(t, err)
	assert.Equal(t, []string{"ut-pj.2"}, tagged)

	require.NoError(t, w.c.ReleaseAgent(ctx, "ws-a", "a1"))
	require.NoError(t, w.c.ReleaseWorkspace(ctx, "ws-a"))

	var unclaims []string
	for _, c := range shim.Calls() {
		if c.Args[4] == "unclaim" {
			unclaims = append(unclaims, c.Args[1]+":"+c.Args[5])
		}
	}
	assert.Equal(t, []string{"ws-a.a1:ut-pj.1", "ws-a.a1:ut-pj.2", "ws-a.a1:ut-pj.1"}, unclaims)
	goals, err := w.c.ListGoals(ctx, "ws-a")
	require.NoError(t, err)
	assert.Empty(t, goals)
}

func jsonDecode(resp *http.Response, into any) error { return json.NewDecoder(resp.Body).Decode(into) }

func TestWorkListReadyMine_AnAgentAsksItsGoalsWithItsTagsAndTheQueryTags(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl", "role:impl", "area:x")
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	w.utena.Work.Shim.Reply(items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)
	query := []string{"extra"}

	list, err := w.c.As("ws-a", "impl").ListWork(ctx, api.WorkQuery{Ready: true, Mine: true, Tags: query})

	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	calls := w.utena.Work.Shim.Calls()
	require.Len(t, calls, 1)
	assert.Equal(t, []string{"ready", "--parent", "ut-1", "-t", "task", "--json", "--limit", "100", "-l", "extra", "-l", "area:x", "-l", "role:impl", "--readonly"}, calls[0].Args[4:])
	assert.Equal(t, []string{"extra"}, query)
}

func TestWorkListReadyMine_AnAgentWithNoGoalsGetsNoGoals(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl", "role:impl")

	list, err := w.c.As("ws-a", "impl").ListWork(context.Background(), api.WorkQuery{Ready: true, Mine: true})

	require.NoError(t, err)
	assert.True(t, list.NoGoals)
	assert.Empty(t, w.utena.Work.Shim.Calls())
}

func TestWorkListReadyMine_RefusalsUseTakesWording(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "untagged")
	tests := map[string]struct {
		client *api.Client
		msg    string
	}{
		"the owner":             {w.c, "without an ID the caller must be an agent: set UTENA_WORKSPACE and UTENA_AGENT"},
		"an agent with no tags": {w.c.As("ws-a", "untagged"), "this agent has no tags; give it --tag at agent new, or pass an ID"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := tc.client.ListWork(context.Background(), api.WorkQuery{Ready: true, Mine: true})

			var apiErr *api.Error
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, apperror.Invalid, apiErr.Category)
			assert.Contains(t, apiErr.Message, tc.msg)
		})
	}
	assert.Empty(t, w.utena.Work.Shim.Calls())
}

func TestWorkList_ItemsCarryTheCreatorBdReports(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.utena.Work.Shim.Reply(`[{"id":"ut-1","title":"T","status":"open","issue_type":"epic","created_by":"ws-a.impl","labels":[]},{"id":"ut-2","title":"T","status":"open","issue_type":"epic","labels":[]}]`, "", 0)

	list, err := w.c.ListWork(context.Background(), api.WorkQuery{})

	require.NoError(t, err)
	require.Len(t, list.Items, 2)
	assert.Equal(t, "ws-a.impl", list.Items[0].Creator)
	assert.Empty(t, list.Items[1].Creator)
}

func (w *world) subcommands() []string {
	var out []string
	for _, c := range w.utena.Work.Shim.Calls() {
		out = append(out, c.Args[4])
	}
	return out
}

func TestWorkList_TheDefaultListIsOneBdCallAndWaitingOnComesFromIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	dep := `{"depends_on_id":"ut-9.1","type":"blocks","status":"open"}`
	gate := `{"depends_on_id":"ut-g1","type":"blocks","status":"open"}`
	listedTask := strings.Replace(workItem("ut-1.1", "task", "", "project:alpha"), `"labels"`, `"dependencies":[`+dep+`,`+gate+`],"labels"`, 1)
	w.utena.Work.Shim.ReplyFor("list", items(listedTask, workItem("ut-9.1", "task", "", "project:beta"), `{"id":"ut-g1","title":"Legal","status":"open","issue_type":"gate"}`), "", 0)

	list, err := w.c.ListWork(context.Background(), api.WorkQuery{Project: "alpha"})

	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	require.Len(t, list.WaitingOn, 2)
	assert.Equal(t, []string{"ut-9.1", "ut-g1"}, []string{list.WaitingOn[0].ID, list.WaitingOn[1].ID})
	assert.Equal(t, []string{"list"}, w.subcommands())
}

func TestWorkList_AllKeepsTheCappedListWithoutGates(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.utena.Work.Shim.ReplyFor("list", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)

	_, err := w.c.ListWork(context.Background(), api.WorkQuery{All: true})

	require.NoError(t, err)
	assert.Equal(t, []string{"list"}, w.subcommands())
	assert.Contains(t, w.utena.Work.Shim.Calls()[0].Args, "--all")
	assert.NotContains(t, w.utena.Work.Shim.Calls()[0].Args, "--include-gates")
}

func TestWorkList_AnAgentsDefaultListIsOneBdCallForAllItsProjects(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-1", "alpha"))
	require.NoError(t, w.c.AssignGoal(ctx, "ws-a", "ut-2", "beta"))
	w.utena.Work.Shim.ReplyFor("list", items(workItem("ut-2.1", "task", "", "project:beta"), workItem("ut-1.1", "task", "", "project:alpha"), workItem("ut-3.1", "task", "", "project:alpha")), "", 0)

	list, err := w.c.As("ws-a", "impl").ListWork(ctx, api.WorkQuery{})

	require.NoError(t, err)
	require.Len(t, list.Items, 2)
	assert.Equal(t, []string{"ut-1.1", "ut-2.1"}, []string{list.Items[0].ID, list.Items[1].ID})
	assert.Equal(t, []string{"list"}, w.subcommands())
}

func TestWorkShow_ShowAndChildrenRunSideBySide(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.Rendezvous(2, 10*time.Second)
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)
	shim.ReplyFor("children", items(workItem("ut-1.1.1", "task", "", "project:alpha")), "", 0)

	got, err := w.c.ShowWork(context.Background(), "ut-1.1")

	require.NoError(t, err)
	assert.Equal(t, "ut-1.1", got.Item.ID)
	require.Len(t, got.Tasks, 1)
	assert.Equal(t, 2, shim.MaxOverlap())
}

func TestWorkShow_TheShowErrorWinsOverTheChildrenError(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", "", "Issue ut-9 not found", 1)
	shim.ReplyFor("children", "", "database is down", 1)

	_, err := w.c.ShowWork(context.Background(), "ut-9")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.NotContains(t, err.Error(), "database is down")
}

func TestWorkShow_AChildrenErrorIsReturnedWhenShowWorks(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)
	shim.ReplyFor("children", "", "database is down", 1)

	_, err := w.c.ShowWork(context.Background(), "ut-1.1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "database is down")
}

func taskAfter(id, dep string) string {
	return strings.Replace(workItem(id, "task", "", "project:alpha"), `"labels"`, `"dependencies":[{"depends_on_id":"`+dep+`","type":"blocks","status":"open"}],"labels"`, 1)
}

func TestWorkShow_ATaskWithADependencyReturnsItWaitingOnWithThreeCalls(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyWhen([]string{"show", "ut-1.1"}, items(taskAfter("ut-1.1", "ut-9")), "", 0)
	shim.ReplyWhen([]string{"show", "ut-9"}, items(workItem("ut-9", "task", "", "project:beta")), "", 0)
	shim.ReplyFor("children", "[]", "", 0)

	got, err := w.c.ShowWork(context.Background(), "ut-1.1")

	require.NoError(t, err)
	require.Len(t, got.WaitingOn, 1)
	assert.Equal(t, "ut-9", got.WaitingOn[0].ID)
	assert.Len(t, shim.Calls(), 3)
}

func TestWorkShow_AChildrenErrorWinsOverTheDependencyReadError(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	shim := w.utena.Work.Shim
	shim.ReplyWhen([]string{"show", "ut-1.1"}, items(taskAfter("ut-1.1", "ut-9")), "", 0)
	shim.ReplyWhen([]string{"show", "ut-9"}, "", "dependency read broke", 1)
	shim.ReplyFor("children", "", "children broke", 1)

	_, err := w.c.ShowWork(context.Background(), "ut-1.1")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "children broke")
	assert.NotContains(t, err.Error(), "dependency read broke")
}

func TestWorkClose_AnyCallerMayAnswerASignOffAndByRecordsWho(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.agent("ws-a", "impl")
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", `[{"id":"ut-g1","issue_type":"gate","status":"open","labels":["sign-off"]}]`, "", 0)

	require.NoError(t, w.c.As("ws-a", "impl").AnswerWork(ctx, "ut-g1", "approved", ""))

	calls := shim.Calls()
	require.Len(t, calls, 3)
	assert.Equal(t, []string{"update", "ut-g1", "--metadata", `{"signoff":{"answer":"approved","by":"ws-a.impl"}}`}, calls[1].Args[4:])
}

func TestWorkClose_AnAnswerRefusesAnOrdinaryTaskAndForce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ctx := context.Background()
	shim := w.utena.Work.Shim
	shim.ReplyFor("show", items(workItem("ut-1.1", "task", "", "project:alpha")), "", 0)

	var apiErr *api.Error
	require.ErrorAs(t, w.c.AnswerWork(ctx, "ut-1.1", "approved", ""), &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.Status)
	require.ErrorAs(t, w.c.AnswerWork(ctx, "ut-1.1", "maybe", ""), &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Status)
}

func TestWorkCaller_AHandedOverServerReadsTheOwnerAsThePersonAndAssignsToThem(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.utena.Work.Client.WithOwnerAlias("person:ann")
	w.utena.Work.Shim.Reply(items(workItem("ut-1.2", "task", "")), "", 0)
	ctx := context.Background()
	require.NoError(t, w.utena.DB.Gorm().Create(&model.Person{Name: "bob", FirstSeen: time.Now(), LastSeen: time.Now()}).Error)

	require.NoError(t, w.c.AssignWorkToPerson(ctx, "ut-1.2", "owner"))
	require.NoError(t, w.c.AsUser("ann").AssignWorkToPerson(ctx, "ut-1.2", "me"))
	require.NoError(t, w.c.AsUser("").AssignWorkToPerson(ctx, "ut-1.2", "bob"))

	var claims []string
	for _, c := range w.utena.Work.Shim.Calls() {
		if len(c.Args) > 4 && c.Args[4] == "update" {
			claims = append(claims, c.Args[1])
		}
	}
	assert.Equal(t, []string{"person:ann", "person:ann", "person:bob"}, claims)
}
