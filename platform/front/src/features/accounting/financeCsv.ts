import type { MonthlyFinanceSummary } from "../../types";
import type { FinanceMode } from "./financePresentation";

type Column = [
  string,
  (m: MonthlyFinanceSummary) => string | number | undefined,
];
const month: Column = ["月份", (m) => m.month];
const orders: Column[] = [
  ["接单笔数", (m) => m.order_count],
  ["订单件数", (m) => m.order_quantity],
];
const pending: Column[] = [
  ["未定价件数", (m) => m.unpriced_quantity],
  ["合格待补价件数", (m) => m.pending_pricing_quantity || 0],
];
const columns: Record<FinanceMode, Column[]> = {
  output: [
    month,
    ...orders,
    ["接单产值", (m) => m.order_amount],
    ["未定价项数", (m) => m.unpriced_items],
    ...pending,
    ["完工产值金额", (m) => m.output_value],
    ["合格件数", (m) => m.qualified_quantity],
    ["计价件数", (m) => m.billable_quantity],
    ["备用件数", (m) => m.reserve_quantity],
  ],
  overview: [
    month,
    ["接单产值（仅供参考）", (m) => m.order_amount],
    ...orders,
    ...pending,
    ["完成金额", (m) => m.output_value],
    ["材料花费", (m) => m.material_cost],
    ["外协花费", (m) => m.outsourcing_cost],
    ["其他生产花费", (m) => m.other_production_cost],
    ["生产花费合计", (m) => m.production_cost],
    ["其他经营花费", (m) => m.period_expense],
    ["预计结余", (m) => m.operating_profit],
    [
      "核对状态",
      (m) => (m.closing_status === "closed" ? "已核对并锁定" : "可继续补充"),
    ],
    ["订单填写材料费", (m) => m.order_costs?.material],
    ["订单填写外协费", (m) => m.order_costs?.outsourcing],
    ["订单填写刀具费", (m) => m.order_costs?.tool],
    ["订单填写工装费", (m) => m.order_costs?.fixture],
    ["订单填写其他费", (m) => m.order_costs?.other],
  ],
};
export function financeCsv(mode: FinanceMode, months: MonthlyFinanceSummary[]) {
  const fields = columns[mode];
  const header = fields.map(([label]) => label);
  const rows = months.map((m) => fields.map(([, value]) => value(m)));
  return (
    "\ufeff" +
    [header, ...rows]
      .map((row) =>
        row
          .map((cell) => `"${String(cell ?? "").replace(/"/g, '""')}"`)
          .join(","),
      )
      .join("\r\n")
  );
}
