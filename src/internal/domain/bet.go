package domain

import "fmt"

// Limits bound a stake (contracts/items-and-config.md).
type Limits struct{ MinStake, MaxStake int64 }

// DefaultLimits are the specs' defaults.
var DefaultLimits = Limits{MinStake: 100, MaxStake: 5_000_000}

// PlaceRequest is a validated placement. The bucket is part of the bet's identity (bet_id embeds it).
type PlaceRequest struct {
	BetID, UserID, MarketID, SelectionID, Currency string
	Bucket                                         int
	Stake                                          int64
	Odds                                           Odds
}

// Bet is a single bet.
type Bet struct {
	PlaceRequest
	State                string // "open", "won", "lost", "void"
	Version              int64  // the bet aggregate's own contiguous seq
	SettledResultVersion int64  // provider version that settled it, 0 if open
	Payout               int64
}

// PlaceDecision is the outcome of a placement: the stake transaction and the wallet after it.
type PlaceDecision struct {
	Txn    Txn
	Wallet Wallet
	Bet    Bet
}

// DecidePlacement checks limits, account status and funds, and builds the stake transaction
// (wallet → stakes_in_play). The store re-checks funds and status inside the transaction.
func DecidePlacement(w Wallet, r PlaceRequest, l Limits, txnID string) (PlaceDecision, error) {
	if r.Currency != w.Currency {
		return PlaceDecision{}, fmt.Errorf("%w: currency %s for a %s wallet", ErrInvalid, r.Currency, w.Currency)
	}
	if r.Stake < l.MinStake || r.Stake > l.MaxStake {
		return PlaceDecision{}, ErrStakeLimits
	}
	if _, err := Payout(r.Stake, r.Odds); err != nil {
		return PlaceDecision{}, err
	}
	if w.Status != "active" {
		return PlaceDecision{}, ErrAccountBlocked
	}
	if w.Balance < r.Stake {
		return PlaceDecision{}, ErrInsufficientFunds
	}
	next := w
	next.Balance, next.Seq = w.Balance-r.Stake, w.Seq+1
	bal := next.Balance
	t := Txn{ID: txnID, Type: "BetPlaced", Owner: w.Owner(), Seq: next.Seq, Currency: w.Currency,
		Entries:      []Entry{{WalletAccount(w.UserID), -r.Stake}, {AccountStakesInPlay, r.Stake}},
		BalanceAfter: &bal, Reason: r.BetID}
	return PlaceDecision{Txn: t, Wallet: next, Bet: Bet{PlaceRequest: r, State: "open", Version: 1}}, t.Validate()
}

// Outcome of a selection in a result.
type Outcome string

const (
	Won  Outcome = "won"
	Lost Outcome = "lost"
	Void Outcome = "void"
)

// SettleDecision is the settlement of one open bet. Wallet is nil for a lost bet: its transaction belongs to
// the bet and the user's balance does not move.
type SettleDecision struct {
	Txn    Txn
	Wallet *Wallet
	Bet    Bet
}

// SettleOpenBet settles an open bet at a result version. Corrections of settled bets are out of this slice.
func SettleOpenBet(b Bet, w Wallet, o Outcome, resultVersion int64, txnID string) (SettleDecision, error) {
	if b.State != "open" || resultVersion <= b.SettledResultVersion {
		return SettleDecision{}, fmt.Errorf("%w: bet %s is %s at v%d", ErrInvalid, b.BetID, b.State, b.SettledResultVersion)
	}
	next := b
	next.Version, next.SettledResultVersion = b.Version+1, resultVersion
	switch o {
	case Lost:
		next.State = "lost"
		t := Txn{ID: txnID, Type: "BetLost", Owner: "B#" + b.BetID, Seq: 1, Currency: b.Currency, Reason: b.BetID,
			Entries: []Entry{{AccountStakesInPlay, -b.Stake}, {AccountHouse, b.Stake}}}
		return SettleDecision{Txn: t, Bet: next}, t.Validate()
	case Won, Void:
		credit, typ := b.Stake, "BetVoided"
		entries := []Entry{{AccountStakesInPlay, -b.Stake}}
		if o == Won {
			p, err := Payout(b.Stake, b.Odds)
			if err != nil {
				return SettleDecision{}, err
			}
			credit, typ = p, "BetWon"
			entries = append(entries, Entry{AccountHouse, -(p - b.Stake)})
		}
		entries = append(entries, Entry{WalletAccount(b.UserID), credit})
		bal, err := AddChecked(w.Balance, credit)
		if err != nil {
			return SettleDecision{}, err
		}
		nw := w
		nw.Balance, nw.Seq = bal, w.Seq+1
		next.State, next.Payout = string(o), credit
		t := Txn{ID: txnID, Type: typ, Owner: w.Owner(), Seq: nw.Seq, Currency: b.Currency, Entries: entries,
			BalanceAfter: &bal, Reason: b.BetID}
		return SettleDecision{Txn: t, Wallet: &nw, Bet: next}, t.Validate()
	}
	return SettleDecision{}, fmt.Errorf("%w: outcome %q", ErrInvalid, o)
}
