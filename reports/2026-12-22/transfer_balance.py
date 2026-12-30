"""Read-only price-band stress test. Run in backend's Python 3.12 environment."""
import asyncio
from decimal import Decimal as D
from statistics import median
from release_balance import SEEDS, sample, pct, _quantize
from app.services.transfer_service import _LEAGUE_FACTOR


async def main():
    rows = []
    for seed in SEEDS:
        rows.extend(await sample(seed))
    for r in rows:
        # Scale comparison only. Current price includes hidden inputs, not a production quote.
        r.base = _quantize(r.value / _LEAGUE_FACTOR[r.level])
    print("N", len(rows))
    for level in range(1, 5):
        group = [r for r in rows if r.level == level]
        print("level, n, median seller valuation, median neutral, median neutral/income, % above opening cash",
              level, len(group), median(r.value for r in group), median(r.base for r in group),
              round(median(r.base/r.income for r in group), 3), pct(group, lambda r:r.base > r.cash))
    print("For illustration, assume price paid at each upper limit, with sufficient buyer funds.")
    for hi in ('1.2','1.3','1.5','2','3'):
        f = D(hi)
        extra = [_quantize(r.base*f) - _quantize(r.base*f*D('.05')) -
                 (r.base - _quantize(r.base*D('.05'))) for r in rows]
        print("upper, median additional net for seller, pct additional net > one season base income",hi,
              median(extra),round(100*sum(x>r.income for x,r in zip(extra, rows))/len(rows),2))
    for lo in ('.3','.5','.7','.8','.9'):
        f = D(lo)
        print("lower, median buyer discount, pct discount > one season base income",
              lo,median(r.base - _quantize(r.base*f) for r in rows),
              pct(rows, lambda r:r.base-_quantize(r.base*f)>r.income))
    # Reference rule: measure benefit vs selling at the neutral value, for review only.
    # The economic size of the receiving club is illustrated with the player's own level.
    for factor in (".8", ".9", "1.05", "1.10", "1.2", "1.3"):
        def advantage(r):
            p = _quantize(D(factor)*r.base)
            if p < r.base:
                return r.base-p
            return (p-_quantize(p*D(".05")))-(r.base-_quantize(r.base*D(".05")))
        print("price factor, pct benefit >= 25% of one season base income",factor,
              pct(rows, lambda r: advantage(r) >= r.income / 4))
    print("low/high raw valuation ratio",_LEAGUE_FACTOR[4]/_LEAGUE_FACTOR[1])
    print("same nominal valuation, low-to-high league and 5% selling tax, before signing costs",
          _LEAGUE_FACTOR[1]*D('.95')/_LEAGUE_FACTOR[4]-1)
    for n in (1, 2, 3):
        # A sale price 20% above reference. All monetary values in ten thousands.
        print("n, net excess vs 100 at 120 each", n, D(n)*20*D('.95'))
    assert len(rows)==11520


if __name__ == '__main__':
    asyncio.run(main())
