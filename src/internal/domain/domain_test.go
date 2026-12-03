package domain

import (
	"errors"
	"math"
	"testing"
	"testing/quick"
)

func TestParseOddsExact(t *testing.T) {
	cases := map[string]Odds{"2.35": 23500, "1.01": 10100, "10": 100000, "3.3333": 33333}
	for in, want := range cases {
		got, err := ParseOdds(in)
		if err != nil || got != want {
			t.Errorf("ParseOdds(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"1.00", "0.5", "-2", "2.12345", "", "abc", "1e3"} {
		if _, err := ParseOdds(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseOdds(%q) should be invalid, got %v", bad, err)
		}
	}
}

func TestPayoutFloorsAndKeepsRemainder(t *testing.T) {
	p, err := Payout(333, 23500) // 333 × 2.35 = 782.55
	if err != nil || p != 782 {
		t.Fatalf("Payout = %d, %v; want 782", p, err)
	}
	f := func(stake uint32, frac uint16) bool {
		s := int64(stake%5_000_000) + 1
		o := Odds(OddsScale + 1 + int64(frac))
		p, err := Payout(s, o)
		exact := float64(s) * float64(o) / OddsScale
		return err == nil && float64(p) <= exact && exact-float64(p) < 1
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestPayoutRejectsOverflow(t *testing.T) {
	if _, err := Payout(math.MaxInt64/2, 30000); !errors.Is(err, ErrOverflow) {
		t.Fatalf("want overflow, got %v", err)
	}
	if _, err := Payout(DefaultLimits.MaxStake, 10000*OddsScale); err != nil {
		t.Fatalf("max stake at odds 10000 must fit, got %v", err)
	}
}

func TestEveryTransactionSumsToZero(t *testing.T) {
	f := func(balance uint32, stake uint32, frac uint16, outcome uint8) bool {
		w := Wallet{UserID: "u1", Currency: "MXN", Balance: int64(balance) + DefaultLimits.MaxStake, Status: "active"}
		r := PlaceRequest{BetID: "b1", UserID: "u1", Currency: "MXN", Stake: DefaultLimits.MinStake + int64(stake%4_000_000),
			Odds: Odds(OddsScale + 1 + int64(frac))}
		d, err := DecidePlacement(w, r, DefaultLimits, "t1")
		if err != nil || d.Txn.Validate() != nil || d.Wallet.Balance != w.Balance-r.Stake || d.Wallet.Seq != 1 {
			return false
		}
		o := []Outcome{Won, Lost, Void}[outcome%3]
		s, err := SettleOpenBet(d.Bet, d.Wallet, o, 1, "t2")
		return err == nil && s.Txn.Validate() == nil
	}
	if err := quick.Check(f, nil); err != nil {
		t.Error(err)
	}
}

func TestPlacementRejections(t *testing.T) {
	w := Wallet{UserID: "u1", Currency: "MXN", Balance: 1000, Status: "active"}
	r := PlaceRequest{BetID: "b1", UserID: "u1", Currency: "MXN", Stake: 500, Odds: 20000}
	if _, err := DecidePlacement(w, PlaceRequest{BetID: "b", UserID: "u1", Currency: "MXN", Stake: 2000, Odds: 20000}, DefaultLimits, "t"); !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("want insufficient funds, got %v", err)
	}
	blocked := w
	blocked.Status = "suspended"
	if _, err := DecidePlacement(blocked, r, DefaultLimits, "t"); !errors.Is(err, ErrAccountBlocked) {
		t.Errorf("want blocked, got %v", err)
	}
	small := r
	small.Stake = 1
	if _, err := DecidePlacement(w, small, DefaultLimits, "t"); !errors.Is(err, ErrStakeLimits) {
		t.Errorf("want stake limits, got %v", err)
	}
}

func TestSettlementEntries(t *testing.T) {
	w := Wallet{UserID: "u1", Currency: "MXN", Balance: 0, Seq: 1, Status: "active"}
	b := Bet{PlaceRequest: PlaceRequest{BetID: "b1", UserID: "u1", Currency: "MXN", Stake: 1000, Odds: 25000}, State: "open", Version: 1}
	won, _ := SettleOpenBet(b, w, Won, 3, "t")
	if won.Wallet == nil || won.Wallet.Balance != 2500 || won.Bet.Version != 2 || won.Bet.SettledResultVersion != 3 {
		t.Errorf("won: %+v", won)
	}
	lost, _ := SettleOpenBet(b, w, Lost, 3, "t")
	if lost.Wallet != nil || lost.Txn.Owner != "B#b1" {
		t.Errorf("lost must not move the wallet: %+v", lost)
	}
	void, _ := SettleOpenBet(b, w, Void, 3, "t")
	if void.Wallet.Balance != 1000 {
		t.Errorf("void refunds the stake: %+v", void)
	}
	if _, err := SettleOpenBet(won.Bet, w, Won, 3, "t"); !errors.Is(err, ErrInvalid) {
		t.Errorf("settling a settled bet again must fail, got %v", err)
	}
}
