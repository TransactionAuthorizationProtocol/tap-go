package tap

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	didcomm "github.com/notabene-id/go-didcomm"
)

// RejectBody represents the body of a TAP Reject message (TAIP-4).
//
// Reason is free text for people. Codes are machine-readable reasons, most
// important first, drawn from the ISO 20022 ExternalStatusReason1Code list —
// the codes TAIP-19 maps a Reject onto (pacs.002 RJCT) — so a receiver can act
// on why without parsing Reason. Both are optional. NewRejectMessage sends only
// the codes defined below; ParseBody keeps any code, so a receiver ignores one
// it does not know rather than dropping the message.
type RejectBody struct {
	Context string       `json:"@context"`
	Type    string       `json:"@type"`
	Reason  string       `json:"reason,omitempty"`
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
	// RejectCodeTimeoutInstructedAgent (AB06, "Transaction stopped due to timeout
	// at the Instructed Agent"): another agent did not answer the rejecting side
	// in time.
	RejectCodeTimeoutInstructedAgent RejectCode = "AB06"
	// RejectCodeRegulatoryReason (RR04, "Regulatory reason"): a regulatory or
	// compliance reason the rejecting side does not describe further.
	RejectCodeRegulatoryReason RejectCode = "RR04"
)

// Known reports whether c is a code this library sends.
func (c RejectCode) Known() bool {
	switch c {
	case RejectCodeInvalidCreditorAccountNumber, RejectCodeInconsistentWithEndCustomer,
		RejectCodeInvalidDebtorAccountNumber, RejectCodeClosedAccountNumber, RejectCodeIncorrectAgent,
		RejectCodeNotAllowedCurrency, RejectCodeRequestedByCustomer, RejectCodeNotSpecifiedReasonAgentGenerated,
		RejectCodeTimeoutInstructedAgent, RejectCodeRegulatoryReason:
		return true
	}
	return false
}

func (b *RejectBody) TAPType() string { return TypeReject }

// UnmarshalJSON reads a Reject from a sender on an earlier TAIP-4, which sent
// one reason code in "code" and no "codes", as a Reject with that one code.
// TAIP-4 makes a body with both invalid.
func (b *RejectBody) UnmarshalJSON(data []byte) error {
	type plain RejectBody
	var wire struct {
		plain
		Code *RejectCode `json:"code"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Code != nil && wire.Codes != nil {
		return errors.New("reject has both code and codes")
	}
	*b = RejectBody(wire.plain)
	if wire.Code != nil && *wire.Code != "" {
		b.Codes = []RejectCode{*wire.Code}
	}
	return nil
}

// NewRejectMessage creates a new DIDComm message with a Reject body.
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
	for i, c := range b.Codes {
		if !c.Known() {
			return fmt.Errorf("%w: unknown reject code %q", ErrInvalidBody, c)
		}
		if slices.Contains(b.Codes[:i], c) {
			return fmt.Errorf("%w: reject code %q twice", ErrInvalidBody, c)
		}
	}
	return nil
}
