package testsupport

import "github.com/eleonorayaya/utena/internal/api"

// Clients made in tests send no Utena-User header, so the server sees the legacy owner whatever user
// runs the tests. A test that needs a person says so with api.Client.AsUser.
func init() {
	api.CurrentUser = func() string { return "" }
}
