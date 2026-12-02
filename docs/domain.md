# Domain model and business rules (working draft)

Technology-agnostic. Stage 2 working document; its content is folded into
`architecture.md` and `data-and-events.md` in stages 5–6.

## Concepts
- **Wallet**: one per user and currency. Its balance is derived from the ledger.
- **Ledger**: immutable, double-entry transactions. Each transaction has ≥ 2 entries that sum to
  zero per currency, a type, a reason (the business fact that caused it) and the id of the
  external input it came from.
- **Bet**: single bet. Stake, requested odds, accepted odds, market, selection, idempotency key.
- **Market**: trading status (open, suspended, closed) and a sequence of **result versions**.
- **Deposit / Withdrawal**: money exchanged with the external payment provider.
- **Hold**: a withdrawal restriction on recent settlement credits. Moves no money.

## Accounts (per currency)
| Account | Holds |
|---|---|
| `user:{id}:wallet` | User cash. Negative only as a result of a correction (debt). |
| `system:stakes_in_play` | Stakes of open bets; entries reference the bet. |
| `system:withdrawals_pending` | Funds reserved for withdrawals awaiting the provider. |
| `system:payments_clearing` | Counterpart of deposits and confirmed withdrawals. |
| `system:house` | House P&L: lost stakes, paid winnings, debt write-offs. |

## Transactions
| Fact | Entries (from → to) |
|---|---|
| Deposit confirmed | clearing → wallet: amount |
| Bet accepted | wallet → stakes_in_play: stake |
| Bet won | stakes_in_play → wallet: stake; house → wallet: payout − stake |
| Bet lost | stakes_in_play → house: stake |
| Bet void | stakes_in_play → wallet: stake |
| Result corrected | full reversal of the previous settlement transaction, then the new outcome's transaction; both reference the result version |
| Withdrawal reserved / confirmed / failed | wallet → pending; pending → clearing; pending → wallet |
| Debt written off | house → wallet: amount to bring the balance to zero |

`payout = floor(stake × accepted_odds)` in minor units; the rounding remainder stays with the house.

## State machines
- **Bet**: `Open` → `Won` | `Lost` | `Void`. A correction moves a settled bet to another final state.
  Rejected placements never become bets.
- **Market result**: a version greater than the applied one replaces it; equal is a duplicate (it only resumes an unfinished settlement)
  (ignored); lower is stale (ignored and recorded).
- **Withdrawal**: `Requested` → `Reserved` → `Sent` → `Confirmed` | `Failed`. A timeout moves it to
  `Unknown`, resolved only by reconciliation with the provider; funds are never released on timeout.
- **Deposit**: credited once per provider transaction id.

## Business rules
1. **Placement**: accepted only if the market is open (suspended always rejects), the stake is within
   limits, the odds rule holds (payout may drop at most the user's tolerance, 0–5%, default 0%; improvements accepted at the new odds)
   and the wallet balance covers the stake.
2. **Idempotency**: same key and same payload returns the original outcome; same key and different
   payload is a conflict; a reconfirmation is a new request with a new key.
3. **Settlement**: every open bet of a market is settled against the highest result version.
4. **Debt** is a negative balance, not a separate entity. Later credits repay it; bets and
   withdrawals are blocked by the funds rule. Crossing zero downwards/upwards emits debt events.
5. **Withdrawable** = `max(0, balance − active_holds)`. Holds cover every settlement credit (full
   payout including stake, and void refunds) for a configurable window (10 min). A correction
   inside the window removes the hold of the reversed credit.
6. **Past-posting** (bets accepted after the event happened) is out of scope; market suspension
   from the odds feed is the only mitigation. Question for Draftea.

## Invariants
1. Every ledger transaction sums to zero per currency: money is never created or destroyed.
2. Wallet balance = sum of its entries; any stored or cached balance is derivable and checkable.
3. Balance ≥ 0 except as the result of a correction.
4. Every external input is applied at most once (deposit id, idempotency key, (bet, result version),
   withdrawal id).
5. A bet's final state is the outcome of its market's highest result version.
6. Entries are immutable and totally ordered per wallet; corrections are new entries.
7. Withdrawal funds are never released without a provider-confirmed failure.
8. A transaction never mixes currencies.

## Decided in stage 2
Double-entry ledger · stake moved to `stakes_in_play` on acceptance · corrections as full reversal
plus re-settlement · debt as negative balance · holds on full settlement credits · no release on
withdrawal timeout · past-posting out of scope.
