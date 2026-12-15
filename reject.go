package tap

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
	didcomm "github.com/notabene-id/go-didcomm"
)

// RejectBody represents the body of a TAP Reject message (TAIP-4).
//
// Reason is free text for people. Code is a machine-readable reason drawn from
// the ISO 20022 ExternalStatusReason1Code list — the codes TAIP-19 maps a Reject
// onto (pacs.002 RJCT) — so a receiver can act on why without parsing Reason.
// Codes lists every reason when there is more than one, most important first;
// Code is then its first entry, so a receiver that reads only Code still gets
// the main reason.
//
// All are optional. NewRejectMessage sends only the codes defined below;
// ParseBody keeps any code, so a receiver ignores one it does not know rather
// than dropping the message.
type RejectBody struct {
	Context string       `json:"@context"`
	Type    string       `json:"@type"`
	Reason  string       `json:"reason,omitempty"`
	Code    RejectCode   `json:"code,omitempty"`
	Codes   []RejectCode `json:"codes,omitempty"`
}

// RejectCode is an ISO 20022 ExternalStatusReason1Code value on a Reject.
type RejectCode string

// Reject codes this library sends. Add a value here to allow sending it.
const (
	// RejectCodeInvalidCreditorAccountNumber (AC03, "Creditor account number
	// invalid or missing"): the beneficiary side does not hold the settlement
	// address the transfer names.
	RejectCodeInvalidCreditorAccountNumber RejectCode = "AC03"
	// RejectCodeInconsistentWithEndCustomer (BE01, "Identification of end
	// customer is not consistent with associated account number, organisation
	// ID or private ID"): the party details do not match the rejecting side's
	// customer, such as a beneficiary name that does not match the account
	// holder.
	RejectCodeInconsistentWithEndCustomer RejectCode = "BE01"
	// RejectCodeInvalidDebtorAccountNumber (AC02, "Debtor account number invalid
	// or missing"): the originator side does not hold the source address the
	// transfer names.
	RejectCodeInvalidDebtorAccountNumber RejectCode = "AC02"
	// RejectCodeClosedAccountNumber (AC04, "Account number specified has been
	// closed on the bank of account's books"): the address is no longer in use.
	RejectCodeClosedAccountNumber RejectCode = "AC04"
	// RejectCodeIncorrectAgent (AGNT, "Agent in the payment workflow is
	// incorrect"): the rejecting side is not a participant in this transaction.
	RejectCodeIncorrectAgent RejectCode = "AGNT"
	// RejectCodeNotAllowedCurrency (AM03, "Specified message amount is in a non
	// processable currency outside of existing agreement"): the asset is not
	// accepted.
	RejectCodeNotAllowedCurrency RejectCode = "AM03"
	// RejectCodeRequestedByCustomer (CUST, "Cancellation requested by the
	// debtor"): the originator's customer asked to stop the transfer.
	RejectCodeRequestedByCustomer RejectCode = "CUST"
	// RejectCodeNotSpecifiedReasonAgentGenerated (MS03, "Reason has not been
	// specified by agent"): the rejecting side gives no reason.
	RejectCodeNotSpecifiedReasonAgentGenerated RejectCode = "MS03"
	// RejectCodeNoAnswerFromCustomer (NOAS, "No response from beneficiary"): the
	// counterparty did not answer in time.
	RejectCodeNoAnswerFromCustomer RejectCode = "NOAS"
	// RejectCodeRegulatoryReason (RR04, "Regulatory reason"): a regulatory or
	// compliance reason the rejecting side does not describe further.
	RejectCodeRegulatoryReason RejectCode = "RR04"
)

// Known reports whether c is a code this library sends; the empty code (no
// code) counts as known.
func (c RejectCode) Known() bool {
	switch c {
	case "", RejectCodeInvalidCreditorAccountNumber, RejectCodeInconsistentWithEndCustomer,
		RejectCodeInvalidDebtorAccountNumber, RejectCodeClosedAccountNumber, RejectCodeIncorrectAgent,
		RejectCodeNotAllowedCurrency, RejectCodeRequestedByCustomer, RejectCodeNotSpecifiedReasonAgentGenerated,
		RejectCodeNoAnswerFromCustomer, RejectCodeRegulatoryReason:
		return true
	}
	return false
}

func (b *RejectBody) TAPType() string { return TypeReject }

// AllCodes is every reason code on a received Reject: Codes when it has any,
// otherwise Code alone. Unknown codes are kept for the caller to skip.
func (b *RejectBody) AllCodes() []RejectCode {
	switch {
	case len(b.Codes) > 0:
		return b.Codes
	case b.Code != "":
		return []RejectCode{b.Code}
	}
	return nil
}

// NewRejectMessage creates a new DIDComm message with a Reject body. When body
// has Codes and no Code, it sets Code to the first entry of Codes.
func NewRejectMessage(from string, to []string, thid string, body *RejectBody) (*didcomm.Message, error) {
	if err := body.checkCodes(); err != nil {
		return nil, err
	}
	body.Context = TAPContext
	body.Type = TypeReject

	rawBody, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal body: %w", err)
	}

	return &didcomm.Message{
		ID:   uuid.New().String(),
		Type: TypeReject,
		From: from,
		To:   to,
		Thid: thid,
		Body: rawBody,
	}, nil
}

func (b *RejectBody) checkCodes() error {
	if !b.Code.Known() {
		return fmt.Errorf("%w: unknown reject code %q", ErrInvalidBody, b.Code)
	}
	if len(b.Codes) == 0 {
		return nil
	}
	for i, c := range b.Codes {
		if c == "" || !c.Known() {
			return fmt.Errorf("%w: unknown reject code %q in codes", ErrInvalidBody, c)
		}
		if slices.Contains(b.Codes[:i], c) {
			return fmt.Errorf("%w: reject code %q twice in codes", ErrInvalidBody, c)
		}
	}
	if b.Code == "" {
		b.Code = b.Codes[0]
	}
	if b.Code != b.Codes[0] {
		return fmt.Errorf("%w: reject code %q is not the first of codes", ErrInvalidBody, b.Code)
	}
	return nil
}
