import type { MonthlyFinanceSummary } from "../../types";
import {
  financeAmount,
  financeQuantity,
  type FinanceMode,
} from "./financePresentation";

export default function MonthlyPerformance({
  mode,
  month,
  current,
  row,
  loading,
  error,
  busy,
  onChange,
}: {
  mode: FinanceMode;
  month: string;
  current: string;
  row?: MonthlyFinanceSummary;
  loading: boolean;
  error: string;
  busy: boolean;
  onChange: (value: string) => void;
}) {
  const output = mode === "output";
  const period = month === current ? "本月" : month + " ";
  const waiting = loading ? "读取中…" : error ? "未读取" : "";
  const year = month.slice(0, 4);
  const cards = output
    ? [
        {
          title: "接单产值",
          value: row?.order_amount,
          note:
            row && row.order_count == null
              ? "订单数量暂不可用"
              : financeQuantity(row?.order_count ?? 0) +
                " 笔订单 · " +
                financeQuantity(row?.order_quantity ?? 0) +
                " 件",
          warning: row?.unpriced_items
            ? `${row.unpriced_items} 项（${row.unpriced_quantity ?? "待核对"} 件）待补价，已计数量，金额待补`
            : "",
        },
        {
          title: "完工产值",
          value: row?.output_value,
          note:
            "已确认合格 " +
            financeQuantity(row?.qualified_quantity ?? 0) +
            " 件 · 备用 " +
            financeQuantity(row?.reserve_quantity ?? 0) +
            " 件",
          warning: row?.pending_pricing_count
            ? `其中 ${row.pending_pricing_quantity} 件待补价，暂未计入金额`
            : "",
        },
      ]
    : [
        {
          title: "完工产值",
          value: row?.output_value,
          note: "按合格完工日期统计",
        },
        {
          title: "生产花费",
          value: row?.production_cost,
          note: "已计入完工记录的费用",
        },
        {
          title: "其他经营花费",
          value: row?.period_expense,
          note: "按费用发生月份统计",
        },
        {
          title: "预计结余",
          value: row?.operating_profit,
          note:
            row?.closing_status === "closed"
              ? "已核对并锁定"
              : "费用未核对，结果为暂估",
        },
      ];
  return (
    <section className="erp-card p-4" aria-label="所选月份金额对比">
      <div className="flex gap-3 items-center flex-wrap">
        <label className="flex gap-2 items-center text-sm">
          统计月份
          <input
            type="month"
            aria-label={output ? "产值统计月份" : "财务报表月份"}
            className="erp-input !w-auto"
            value={month}
            min={year + "-01"}
            max={year + "-12"}
            disabled={busy || loading}
            onChange={(e) => {
              if (e.target.value.startsWith(year + "-"))
                onChange(e.target.value);
            }}
          />
        </label>
        {month !== current && (
          <button
            type="button"
            className="erp-btn"
            disabled={busy || loading}
            onClick={() => onChange(current)}
          >
            回到本月
          </button>
        )}
      </div>
      <div
        className={
          "grid gap-3 mt-3 sm:grid-cols-2 " + (output ? "" : "xl:grid-cols-4")
        }
      >
        {cards.map((card, i) => (
          <article
            className={
              "rounded-xl p-4 min-w-0 " +
              (output && i === 0 ? "bg-blue-50" : "bg-slate-50")
            }
            key={card.title}
          >
            <h3 className="text-sm font-semibold">
              {period}
              {card.title}
            </h3>
            <p
              className={
                "text-2xl font-bold my-1 break-all tabular-nums " +
                (Number(card.value) < 0 ? "text-rose-700" : "text-blue-800")
              }
            >
              {waiting || financeAmount(card.value)}
            </p>
            {!waiting && (
              <>
                <p className="text-sm text-slate-600">{card.note}</p>
                {"warning" in card && card.warning && (
                  <p className="text-xs text-amber-800 mt-1">{card.warning}</p>
                )}
              </>
            )}
          </article>
        ))}
      </div>
      <p className="text-xs text-slate-600 mt-3 leading-5">
        {output
          ? "接单产值按零件下单日期统计，未填时用订单日期。订单数量 × 单价，含未开工、加工中和已交货零件。完工产值按实际合格完工日期统计，备用件不计价。两项金额不相加。"
          : "预计结余 = 完工产值 − 生产花费 − 其他经营花费。接单金额和订单预填费用不参与计算。"}
      </p>
    </section>
  );
}
