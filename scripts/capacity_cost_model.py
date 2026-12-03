#!/usr/bin/env python3
"""Capacity and monthly cost model behind docs/operations.md (stage 7R).

Run: python3 scripts/capacity_cost_model.py
Prices: AWS Price List offer files for mx-central-1 (versions of 2026-11), USD.
Every input marked [A] is an assumption to replace with load-test measurements.
"""
import math

# ---- Operations: request units per operation, per table -------------------------------
# [A] items <= 1 KB; 2 WRU per transactional item write; strong read <= 4 KB = 1 RRU;
# GSI1 KEYS_ONLY (1 WRU on bet insert only); the bucket ConditionCheck billed like a
# transactional write (2 WRU) [V]; 45% of bets won or void; 10% of placements rejected.
WON, REJ, BAL_READS = 0.45, 0.10, 20
T = ["ledger", "betting", "gsi1", "control", "events"]


def z():
    return {k: 0.0 for k in T}


def add(d, **kw):
    for k, v in kw.items():
        d[k] += v


def publish(w, r, n):
    """Per event: query (events, 1 RRU), cursor read and write (control), TTL set after
    the event is confirmed in S3 (events, 1 WRU)."""
    add(w, events=n, control=n)
    add(r, events=n, control=n)


pw, pr = z(), z()                       # accepted placement: 7-item transaction
add(pw, ledger=4, betting=2 + 2, gsi1=1, control=2, events=4)
add(pr, ledger=1, control=1)            # batch get: wallet + idempotency record
publish(pw, pr, 2)
rw, rr = z(), z()                       # rejected placement: idempotency record + event
add(rw, control=2, events=2)
add(rr, ledger=1, control=1)
publish(rw, rr, 1)
ww, wr = z(), z()                       # settlement, won or void
add(ww, ledger=4, betting=2, events=4)
add(wr, betting=0.1, ledger=1)
publish(ww, wr, 2)
lw, lr = z(), z()                       # settlement, lost
add(lw, ledger=2, betting=2, events=2)
add(lr, betting=0.1)
publish(lw, lr, 1)
sw = {k: WON * ww[k] + (1 - WON) * lw[k] for k in T}
sr = {k: WON * wr[k] + (1 - WON) * lr[k] for k in T}
EV_PLACE, EV_SETTLE = 2, WON * 2 + (1 - WON)


def load(p, s):
    w = {k: p * pw[k] + p * REJ * rw[k] + s * sw[k] for k in T}
    r = {k: p * pr[k] + p * REJ * rr[k] + s * sr[k] for k in T}
    r["ledger"] += p * BAL_READS
    return w, r, p * EV_PLACE + p * REJ + s * EV_SETTLE


def fmt(d):
    return " ".join(f"{k}={v / 1000:,.0f}k" for k, v in d.items()) + f" total={sum(d.values()) / 1000:,.0f}k"


print(f"Accepted placement WRU {sum(pw.values()):.1f} {pw}")
print(f"Average settlement WRU {sum(sw.values()):.1f}")
for name, (p, s) in {"Peak": (4000, 0), "S1 burst": (12000, 0), "S2": (12000, 7900),
                     "S3 1M": (12000, 15800), "S3 2M": (12000, 31700),
                     "10x S3": (120000, 317000)}.items():
    w, r, ev = load(p, s)
    print(f"{name:8} W {fmt(w)} | R {fmt(r)} | events {ev / 1000:,.1f}k/s")

# ---- Monthly cost --------------------------------------------------------------------
H, SEC = 730, 2.628e6
P = dict(wru=0.655e-6, rru=0.1315e-6, gb=0.2625, pitr=0.21, export=0.105,
         msk_h=0.787425, part_h=0.00157485, msk_in=0.10499, msk_out=0.052495, msk_store=0.105,
         firehose=0.05775, s3=0.02415, gda=0.00104, rtc=0.015, xregion=0.02,  # gda, xregion [A]
         valkey_h=0.18396, vcpu_h=0.033999, gb_h=0.003738, lam_gbs=0.000014, lam_req=0.21e-6,
         sqs=0.42e-6, log_gb=0.50, metric=0.30, backup=0.105, backup_x=0.04,
         alb_h=0.023625, lcu_h=0.0084)
rows = {}


def row(name, b, v):
    rows.setdefault(name, {})[b] = v


for b in (100, 200, 300):
    n = b * SEC
    w_req = sum(n * (pw[k] + REJ * rw[k] + sw[k]) for k in T)
    r_req = sum(n * (pr[k] + REJ * rr[k] + sr[k]) for k in T) + n * BAL_READS
    ev_tb = b * (EV_PLACE + REJ + EV_SETTLE) * 1e3 * SEC / 1e12          # 1 KB per event [A]
    bets_day = b * 86400
    hot_tb = bets_day * (90 * 1.8 + 7 * 4.1) * 1e3 / 1e12                 # KB per bet hot [A]
    change_tb = bets_day * 30 * 6.8e3 / 1e12
    recon_tb = bets_day * 30 * 3.0e3 / 1e12
    row("DynamoDB requests", b, w_req * P["wru"] + r_req * P["rru"])
    row("DynamoDB storage, PITR, export", b, hot_tb * 1e3 * (P["gb"] + P["pitr"]) + recon_tb * 1e3 * P["export"])
    comp = ev_tb * 1e3 / 3                                                 # producer compression 3x [A]
    events = ev_tb * 1e12 / 1e3
    row("MSK, Firehose, Lambda (publisher, S3 ack)", b,
        P["msk_h"] * H + 120 * P["part_h"] * H + comp * (P["msk_in"] + 5 * P["msk_out"] + P["msk_store"])
        + ev_tb * 1e3 * P["firehose"] + 2 * (events * 0.005 * P["lam_gbs"] + events / 100 * P["lam_req"])
        + 256 * 220 * 0.5 * 3600 * 0.0000042)          # provisioned concurrency in live windows [A, V]; 1 s batching window
    monthly_tb = ev_tb / 5 + bets_day * 30 * 1.8e3 / 4 / 1e12 + recon_tb / 4     # gzip [A], batched objects
    s3 = monthly_tb * 1e3 * (3 * P["s3"] + 57 * P["gda"])                       # year 5
    row("S3 archive (year 5) + regional recovery", b,
        s3 + hot_tb * 1.25 * 1e3 * P["backup"] + change_tb * 1e3 * P["backup_x"]
        + monthly_tb * 1e3 * (P["rtc"] + P["xregion"]) + s3)
    # Fleet [A]: off-live 510 h at b/2, live 220 h; wallet-api floor of 141 tasks in live windows
    # (4k/s sustained peak with N+1 AZ), 420 tasks for 8 flagged matches x 3 h.
    r_live = (b * 730 - (b / 2) * 510) / 220
    live = max(141, math.ceil((r_live * 20 / 1000 + r_live * 1.1 / 300) * 1.3))
    wallet = 6 * 510 + live * 220 + (420 - live) * 24
    others = 2 * 510 + 15 * 220 + 25 * 8 + 2920 + 12 * 24 + 1460 + 730 + 730 + 150   # settlement 15 in live windows (N+1 AZ)
    vcpu = wallet + others
    lcu = b * 21.1 * 2e3 * 3600 / 1e9                                       # 2 KB per request [A]
    row("Fargate + ALB", b, vcpu * (P["vcpu_h"] + 2 * P["gb_h"]) + P["alb_h"] * H + lcu * P["lcu_h"] * H
        + 8 * 4 * 1000 * P["lcu_h"])
    row("ElastiCache Valkey (2 x r7g.large)", b, 2 * P["valkey_h"] * H)
    row("CloudWatch, network, SQS, Athena", b, b / 10 * 30 * P["log_gb"] + 1000 * P["metric"]
        + {100: 400, 200: 500, 300: 600}[b] + 10e6 * P["sqs"] + 50)
infra = {b: sum(v[b] for v in rows.values()) for b in (100, 200, 300)}
for b in (100, 200, 300):
    row("Staging and load environment (10%) [A]", b, 0.10 * infra[b])
sub = {b: sum(v[b] for v in rows.values()) for b in (100, 200, 300)}
for b in (100, 200, 300):
    support = 0.10 * min(sub[b], 10000) + 0.07 * max(0, min(sub[b], 80000) - 10000)   # Business tiers [V]
    row("AWS Business Support", b, support)

print(f"\n{'Service':42} {'100/s':>8} {'200/s':>8} {'300/s':>8}")
total = {b: 0 for b in (100, 200, 300)}
for k, v in rows.items():
    print(f"{k:42} " + " ".join(f"{v[b]:8,.0f}" for b in (100, 200, 300)))
    for b in total:
        total[b] += v[b]
print(f"{'TOTAL (±25% [A])':42} " + " ".join(f"{total[b]:8,.0f}" for b in (100, 200, 300)))
