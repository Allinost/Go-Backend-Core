package errors

import (
	"net/http"
	"testing"
)

func TestModuleCodeHTTPStatus(t *testing.T) {
	cases := map[int]int{
		20001: http.StatusNotFound,
		20100: http.StatusBadRequest,
		20103: http.StatusConflict,
		30001: http.StatusNotFound,
		30100: http.StatusBadRequest,
		30200: http.StatusBadGateway,
		46601: http.StatusNotFound,
		46614: http.StatusConflict,
		46612: http.StatusBadRequest,
		99999: http.StatusInternalServerError,
	}
	for code, want := range cases {
		if got := CodeHTTPStatus(code); got != want {
			t.Errorf("CodeHTTPStatus(%d)=%d want %d", code, got, want)
		}
	}
}
