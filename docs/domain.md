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
| `system:house` | House P&L: lost stakes, paid winnings, debt write-offs, approved adjustments. |
| `system:migration` | Opening balances moved from a previous wallet system (G14); reconciled to zero against it. |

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
| Manual adjustment | house ↔ wallet, with reason code, requester and a second approver (four eyes) |
| Migration in / out | migration → wallet / wallet → migration, at a quiescent point (G14) |

`payout = floor(stake × accepted_odds)` in minor units; the rounding remainder stays with the house.

## State machines
- **Bet**: `Open` → `Won` | `Lost` | `Void`. A correction moves a settled bet to another final state.
  Rejected placements never become bets.
- **Market result**: each result is a full snapshot of the market. A higher version replaces the applied
  one; the same version with the same content is a duplicate (it only resumes an unfinished settlement);
  the same version with different content is a conflict (alarm, manual review); a lower one is stale.
- **Market admission**: each bucket of a market is `open` until settlement closes it; a closed bucket
  rejects new bets, so every accepted bet is visible to the sweep that follows.
- **Withdrawal**: `Reserved` → `Sending` (claimed before calling the provider) → `Sent` → `Confirmed` |
  `Failed`. No answer moves it to `Unknown`. A `Sending` claim older than 2 min [A] is orphaned and becomes
  `Unknown`. `Unknown` is resolved only by evidence: the provider's status for `withdrawal_id` (paid →
  `Confirmed`, failed → `Failed` with refund, pending → `Sent`), or the provider statement. It is re-sent only
  if the provider deduplicates that key; "not found" never proves it was not paid. Funds are never released
  on a timeout or on "not found"; after the provider's settlement period, an operator with a second approver
  decides from the statement.
- **Withdrawal request**: idempotent on the client's key; one transaction reserves the funds and writes the
  withdrawal and the key, so a retry returns the same `withdrawal_id`.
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
6. **Admission boundary**: a bet is eligible for settlement if it committed before its bucket was closed;
   after the close it is rejected. Bets committed between the result's arrival and the close are settled,
   and that window is measured. External past-posting is out of scope (G11).
7. **Manual adjustments** need a reason code and a second approver, and are posted like any other
   transaction. Late corrections on archived markets do not use them: their bets are rehydrated and
   settled by the normal flow, so each bet keeps a correct state and version.

## Invariants
1. Every ledger transaction sums to zero per currency: money is never created or destroyed.
2. Wallet balance = sum of its entries; any stored or cached balance is derivable and checkable.
3. Balance ≥ 0 except as the result of a correction.
4. Every external input is applied at most once (deposit id, idempotency key, (bet, result version),
   withdrawal id), and a withdrawal is sent to the provider under one stable key.
5. A bet's final state is the outcome of its market's highest result version.
6. Entries are immutable and totally ordered per wallet; corrections are new entries. Only the archiver
   removes a hot copy, after its locked archive copy is verified.
7. Withdrawal funds are never released without a provider-confirmed failure.
8. A transaction never mixes currencies.

## Decided in stage 2
Double-entry ledger · stake moved to `stakes_in_play` on acceptance · corrections as full reversal
plus re-settlement · debt as negative balance · holds on full settlement credits · no release on
withdrawal timeout · external past-posting out of scope. Stage 7R: bucket admission, internal late-bet
void, withdrawal claim and provider key, audited manual adjustments, full-snapshot results.
