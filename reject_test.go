package tap

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	didcomm "github.com/notabene-id/go-didcomm"
)

func TestNewRejectMessage(t *testing.T) {
	body := &RejectBody{Reason: "Beneficiary name mismatch"}
	msg, err := NewRejectMessage("did:web:beneficiary.vasp", []string{"did:web:originator.vasp"}, "1234567890", body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg.Type != TypeReject {
		t.Errorf("Type: got %q", msg.Type)
	}
}

func TestNewRejectMessage_NoReasonOptional(t *testing.T) {
	body := &RejectBody{}
	_, err := NewRejectMessage("from", []string{"to"}, "thid", body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRejectBody_JSONRoundTrip(t *testing.T) {
	body := RejectBody{
		Context: TAPContext,
		Type:    TypeReject,
		Reason:  "Compliance check failed",
	}

	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got RejectBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Reason != body.Reason {
		t.Errorf("mismatch: %+v", got)
	}
}

func TestReject_TestVectorValid(t *testing.T) {
	data, err := os.ReadFile("TAIPs/test-vectors/reject/valid.json")
	if err != nil {
		t.Skipf("test vector not available: %v", err)
	}

	var tv struct {
		Message struct {
			Body json.RawMessage `json:"body"`
		} `json:"message"`
	}
	if err := json.Unmarshal(data, &tv); err != nil {
		t.Fatalf("unmarshal test vector: %v", err)
	}

	var body RejectBody
	if err := json.Unmarshal(tv.Message.Body, &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}

	if body.Reason != "Beneficiary name mismatch" {
		t.Errorf("Reason: got %q", body.Reason)
	}
}

func TestRejectBody_ParseBody(t *testing.T) {
	body := &RejectBody{Reason: "test"}
	msg, err := NewRejectMessage("from", []string{"to"}, "thid", body)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	parsed, err := ParseBody(msg)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	rb, ok := parsed.(*RejectBody)
	if !ok {
		t.Fatalf("expected *RejectBody, got %T", parsed)
	}
	if rb.Reason != "test" {
		t.Errorf("Reason: got %q", rb.Reason)
	}
}

// Codes carry the ISO 20022 status reasons next to the free-text reason, and
// are left out entirely when unset so a Reject without one reads as before.
func TestRejectBody_CodesOnTheWire(t *testing.T) {
	cases := []struct {
		name     string
		body     RejectBody
		wantJSON string
	}{
		{
			name:     "one_code_round_trips",
			body:     RejectBody{Reason: "Blockchain address is not ours", Codes: []RejectCode{RejectCodeInvalidCreditorAccountNumber}},
			wantJSON: `"codes":["AC03"]`,
		},
		{
			name:     "several_codes_round_trip_in_order",
			body:     RejectBody{Codes: []RejectCode{RejectCodeInconsistentWithEndCustomer, RejectCodeNotAllowedCurrency}},
			wantJSON: `"codes":["BE01","AM03"]`,
		},
		{
			name: "no_codes_are_omitted",
			body: RejectBody{Reason: "Compliance check failed"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg, err := NewRejectMessage("from", []string{"to"}, "thid", &tc.body)
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			raw := string(msg.Body)
			if strings.Contains(raw, `"code"`) {
				t.Fatalf("code is no longer sent, got %s", raw)
			}
			if tc.wantJSON == "" && strings.Contains(raw, `"codes"`) {
				t.Fatalf("empty codes must be omitted, got %s", raw)
			}
			if tc.wantJSON != "" && !strings.Contains(raw, tc.wantJSON) {
				t.Fatalf("body %s does not contain %s", raw, tc.wantJSON)
			}
			parsed, err := ParseBody(msg)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			rb, ok := parsed.(*RejectBody)
			if !ok {
				t.Fatalf("expected *RejectBody, got %T", parsed)
			}
			if !slices.Equal(rb.Codes, tc.body.Codes) {
				t.Errorf("Codes: got %v, want %v", rb.Codes, tc.body.Codes)
			}
		})
	}
}

// Sending is strict: only a code this library defines goes out, so a typo or an
// invented code fails at construction. Reading is lenient: an unknown code from
// another implementation is kept for the receiver to ignore, not a parse error.
func TestRejectCode_SendStrictReadLenient(t *testing.T) {
	cases := []struct {
		name    string
		code    RejectCode
		wantErr bool
	}{
		{name: "known_code_is_sent", code: RejectCodeInvalidCreditorAccountNumber},
		{name: "name_mismatch_code_is_sent", code: RejectCodeInconsistentWithEndCustomer},
		{name: "source_address_code_is_sent", code: RejectCodeInvalidDebtorAccountNumber},
		{name: "closed_account_code_is_sent", code: RejectCodeClosedAccountNumber},
		{name: "incorrect_agent_code_is_sent", code: RejectCodeIncorrectAgent},
		{name: "currency_code_is_sent", code: RejectCodeNotAllowedCurrency},
		{name: "customer_request_code_is_sent", code: RejectCodeRequestedByCustomer},
		{name: "unspecified_code_is_sent", code: RejectCodeNotSpecifiedReasonAgentGenerated},
		{name: "agent_timeout_code_is_sent", code: RejectCodeTimeoutInstructedAgent},
		{name: "regulatory_code_is_sent", code: RejectCodeRegulatoryReason},
		{name: "unknown_code_is_refused", code: "AC99", wantErr: true},
		{name: "lowercase_known_code_is_refused", code: "ac03", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewRejectMessage("from", []string{"to"}, "thid", &RejectBody{Reason: "r", Codes: []RejectCode{tc.code}})
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidBody) {
					t.Fatalf("want ErrInvalidBody, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	t.Run("unknown_code_is_kept_on_read", func(t *testing.T) {
		msg := &didcomm.Message{
			Type: TypeReject,
			Body: json.RawMessage(`{"@context":"https://tap.rsvp/schema/1.0",` +
				`"@type":"https://tap.rsvp/schema/1.0#Reject","reason":"r","codes":["ZZ99"]}`),
		}
		parsed, err := ParseBody(msg)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if got := parsed.(*RejectBody).Codes; !slices.Equal(got, []RejectCode{"ZZ99"}) {
			t.Errorf("Codes: got %v, want [ZZ99]", got)
		}
	})
}

// A repeated code is refused; an empty one is not a code.
func TestRejectBody_CodesRefused(t *testing.T) {
	cases := []struct {
		name  string
		codes []RejectCode
	}{
		{name: "repeated_code", codes: []RejectCode{RejectCodeRegulatoryReason, RejectCodeRegulatoryReason}},
		{name: "empty_code", codes: []RejectCode{RejectCodeNotAllowedCurrency, ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewRejectMessage("from", []string{"to"}, "thid", &RejectBody{Codes: tc.codes})
			if !errors.Is(err, ErrInvalidBody) {
				t.Fatalf("want ErrInvalidBody, got %v", err)
			}
		})
	}
}

// A sender on an earlier TAIP-4 sent one code in "code"; it reads as a Reject
// with that one code. A body with both is invalid.
func TestRejectBody_ReadsEarlierCode(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    []RejectCode
		wantErr bool
	}{
		{name: "code_alone", body: `"code":"AC03"`, want: []RejectCode{RejectCodeInvalidCreditorAccountNumber}},
		{name: "codes_alone", body: `"codes":["AC03"]`, want: []RejectCode{RejectCodeInvalidCreditorAccountNumber}},
		{name: "code_and_codes", body: `"code":"BE01","codes":["BE01","AC03"]`, wantErr: true},
		{name: "neither", body: `"reason":"r"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			msg := &didcomm.Message{
				Type: TypeReject,
				Body: json.RawMessage(`{"@context":"https://tap.rsvp/schema/1.0",` +
					`"@type":"https://tap.rsvp/schema/1.0#Reject",` + tc.body + `}`),
			}
			parsed, err := ParseBody(msg)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidBody) {
					t.Fatalf("want ErrInvalidBody, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if got := parsed.(*RejectBody).Codes; !slices.Equal(got, tc.want) {
				t.Errorf("Codes: got %v, want %v", got, tc.want)
			}
		})
	}
}
