package domain

import "fmt"

// Accounts of the double-entry ledger (docs/domain.md).
const (
	AccountStakesInPlay = "system:stakes_in_play"
	AccountHouse        = "system:house"
	AccountClearing     = "system:payments_clearing"
)

// WalletAccount names a user's wallet account.
func WalletAccount(userID string) string { return "user:" + userID + ":wallet" }

// Entry moves Amount into Account (negative leaves it).
type Entry struct {
	Account string
	Amount  int64
}

// Txn is one immutable ledger transaction. Owner is the aggregate it belongs to: the wallet when the user's
// balance moves, otherwise the bet. Seq is the owner's next contiguous sequence number.
type Txn struct {
	ID           string
	Type         string
	Owner        string
	Seq          int64
	Currency     string
	Entries      []Entry
	BalanceAfter *int64 // set only when Owner is a wallet
	Reason       string // business fact, for example the bet id
}

// Validate checks the ledger invariants: at least two entries that sum to zero, no overflow.
func (t Txn) Validate() error {
	if len(t.Entries) < 2 {
		return fmt.Errorf("%w: %d entries", ErrUnbalanced, len(t.Entries))
	}
	var sum int64
	for _, e := range t.Entries {
		var err error
		if sum, err = AddChecked(sum, e.Amount); err != nil {
			return err
		}
	}
	if sum != 0 {
		return fmt.Errorf("%w: sum %d", ErrUnbalanced, sum)
	}
	return nil
}

// Wallet is the mutable projection of a user's balance in one currency.
type Wallet struct {
	UserID   string
	Currency string
	Balance  int64
	Seq      int64
	Status   string // "active", "suspended", "self_excluded"
}

// Owner returns the wallet's aggregate id.
func (w Wallet) Owner() string { return "W#" + w.UserID + "#" + w.Currency }

// Deposit builds the credit of a confirmed provider deposit.
func Deposit(w Wallet, txnID, providerTxID string, amount int64) (Txn, Wallet, error) {
	if amount <= 0 {
		return Txn{}, w, fmt.Errorf("%w: deposit %d", ErrInvalid, amount)
	}
	bal, err := AddChecked(w.Balance, amount)
	if err != nil {
		return Txn{}, w, err
	}
	next := w
	next.Balance, next.Seq = bal, w.Seq+1
	t := Txn{ID: txnID, Type: "DepositCredited", Owner: w.Owner(), Seq: next.Seq, Currency: w.Currency,
		Entries: []Entry{{AccountClearing, -amount}, {WalletAccount(w.UserID), amount}}, BalanceAfter: &bal,
		Reason: providerTxID}
	return t, next, t.Validate()
}
