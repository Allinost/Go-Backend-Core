package retirement

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBindOptionalJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name    string
		body    string
		chunked bool
		wantErr bool
	}{
		{"空请求体", "", false, false},
		{"正常请求体", `{"save_run":true}`, false, false},
		{"chunked 请求体", `{"save_run":true}`, true, false},
		{"非法 JSON", `{bad`, false, true},
		{"空 chunked 请求体", "", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/simulate", bytes.NewBufferString(tc.body))
			if tc.chunked {
				req.ContentLength = -1
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = req
			var dst SimulateReq
			err := bindOptionalJSON(c, &dst)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tc.body != "" {
				require.True(t, dst.SaveRun)
			}
		})
	}
}

func TestListPlansRejectsInvalidStatus(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.ListPlans(context.Background(), AccessScope{UserID: 1, All: true}, nil, "unknown")
	require.Error(t, err)
	var re *RetirementError
	require.ErrorAs(t, err, &re)
	require.Equal(t, ErrInvalidParams, re.Code)
}
