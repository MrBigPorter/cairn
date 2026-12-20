package contract_test

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/MrBigPorter/cairn/go/internal/platform/apperror"
)

type errorCodeFile struct {
	Envelope struct {
		Required []string `json:"required"`
		Optional []string `json:"optional"`
	} `json:"envelope"`
	Codes []struct {
		Code       string `json:"code"`
		HTTPStatus int    `json:"http_status"`
		Retryable  bool   `json:"retryable"`
		Message    string `json:"message"`
	} `json:"codes"`
}

// Req: IM 纯 Go 契约与测试基线
// Type: positive
func TestErrorCodes_ContractMatchesRuntimeSpecs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "contracts", "error-codes.json"))
	if err != nil {
		t.Fatalf("read error-codes.json: %v", err)
	}
	var contract errorCodeFile
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("parse error-codes.json: %v", err)
	}
	if len(contract.Codes) != len(apperror.Codes()) {
		t.Fatalf("contract has %d codes, runtime has %d", len(contract.Codes), len(apperror.Codes()))
	}
	for _, want := range contract.Codes {
		spec, ok := apperror.Spec(apperror.Code(want.Code))
		if !ok {
			t.Errorf("code %s missing from runtime specs", want.Code)
			continue
		}
		if spec.HTTPStatus != want.HTTPStatus || spec.Retryable != want.Retryable || spec.Message != want.Message {
			t.Errorf("code %s spec = %+v, want status=%d retryable=%v message=%q",
				want.Code, spec, want.HTTPStatus, want.Retryable, want.Message)
		}
		rec := httptest.NewRecorder()
		apperror.WriteHTTP(rec, "req-contract", apperror.New(apperror.Code(want.Code)))
		if rec.Code != want.HTTPStatus {
			t.Errorf("code %s HTTP status = %d, want %d", want.Code, rec.Code, want.HTTPStatus)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("code %s response JSON invalid: %v", want.Code, err)
			continue
		}
		for _, field := range contract.Envelope.Required {
			if _, ok := body[field]; !ok {
				t.Errorf("code %s response missing required field %s", want.Code, field)
			}
		}
		if _, ok := body["stack"]; ok {
			t.Errorf("code %s response contains stack", want.Code)
		}
	}
}
