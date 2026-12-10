package youtube

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRadioSendsTheNormalTuner has every radio ask with the tuner value
// Google documents, whatever Autoplay plays says (#593).
func TestRadioSendsTheNormalTuner(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := New()
	c.BaseURL = srv.URL
	if _, err := c.Radio(t.Context(), "abcdefghijk"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"tunerSettingValue":"AUTOMIX_SETTING_NORMAL"`) || TunerValue != "AUTOMIX_SETTING_NORMAL" {
		t.Errorf("the request was %s", body)
	}
}
