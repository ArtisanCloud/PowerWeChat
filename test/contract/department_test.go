package contract_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/ArtisanCloud/PowerLibs/v3/http/contract"
	"github.com/ArtisanCloud/PowerLibs/v3/http/helper"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/kernel"
	"github.com/ArtisanCloud/PowerWeChat/v3/src/work/department"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDepartmentSimpleList(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    int
		query url.Values
	}{
		{"omit zero", 0, url.Values{}},
		{"specified department", 42, url.Values{"id": {"42"}}},
		{"preserve negative", -1, url.Values{"id": {"-1"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, "/cgi-bin/department/simplelist", r.URL.Path)
				assert.Equal(t, tc.query, r.URL.Query())
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"errcode":0,"department_id":[{"id":7}]}`)
			}))
			defer server.Close()

			h, err := helper.NewRequestHelper(&helper.Config{BaseUrl: server.URL + "/", ClientConfig: &contract.ClientConfig{}})
			require.NoError(t, err)
			client := department.Client{BaseClient: &kernel.BaseClient{HttpHelper: h, App: testApp{}}}

			result, err := client.SimpleList(context.Background(), tc.id)
			require.NoError(t, err)
			require.Len(t, result.DepartmentIDs, 1)
			assert.Equal(t, 7, result.DepartmentIDs[0].ID)
		})
	}
}
