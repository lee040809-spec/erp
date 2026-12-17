import type { OrderItem, OrderProcess } from "../../types";
import type { ProductionTask } from "../../types/productionWorkbench";
import type { WorkflowStep } from "../../utils/partWorkflow";

// Same reserved name as models.WholePartStep. One supplier handoff, no internal schedule.
export const wholeStep = "全工序外协（成品）";
export function isWhole(
  steps?: Pick<OrderProcess, "name" | "is_outsourced">[],
) {
  return !!steps?.some((s) => s.name === wholeStep && s.is_outsourced);
}

export function lockReason(part: OrderItem) {
  if (part.flow_tracking || part.outside?.length || part.open_outsourcing)
    return "已有数量跟踪或外协记录";
  if (
    part.status !== "pending" ||
    part.qualified_quantity ||
    part.scrap_quantity ||
    part.delivered_quantity ||
    part.completion_date
  )
    return "已有生产或交货进度";
  if (
    part.processes?.some(
      (p) =>
        p.name !== "送货" &&
        (p.status !== "pending" ||
          p.actual_start_at ||
          p.actual_end_at ||
          p.outsourcing_fee),
    )
  )
    return "已有实际工序进度或费用";
  return "";
}

// Keep the original route only for the lifetime of an unsaved replacement.
// Editing a price or a quantity replaces the part object but retains its route.
const replacedRoutes = new WeakMap<OrderProcess[], OrderProcess[]>();
export function setWhole(part: OrderItem, enabled: boolean): OrderItem {
  if (isWhole(part.processes) === enabled || lockReason(part)) return part;
  const delivery = (part.processes || []).filter((s) => s.name === "送货");
  const step: OrderProcess = {
    name: wholeStep,
    is_outsourced: true,
    status: "pending",
    outsourcing_fee: 0,
  };
  const original = part.processes || [];
  const next = enabled
    ? [step, ...delivery]
    : replacedRoutes.get(original) || delivery;
  if (enabled) replacedRoutes.set(next, original);
  return { ...part, processes: next };
}

type Part = OrderItem | ProductionTask;
export function progress(p: Part) {
  const task = "item_id" in p;
  const due = (task ? p.next_due : p.next_batch_due_date) || p.due_date || "";
  const ordered = Number(p.quantity) || 0,
    qualified = Number(p.qualified_quantity) || 0;
  const delivered = task
    ? Math.max(0, ordered - p.delivery_gap)
    : Number(p.delivered_quantity) || 0;
  const ready = Math.max(0, Math.min(ordered, qualified) - delivered);
  const full = isWhole(p.processes),
    steps = (p.processes || []).filter((s) => s.name !== "送货");
  const current =
    steps.find((s) => s.status === "processing") ||
    steps.find((s) => s.status !== "completed");
  const outside = p.outside || [];
  let sent = 0,
    pending = 0,
    waiting = 0,
    accepted = 0;
  for (const o of outside) {
    sent += o.qty || 0;
    accepted += o.accepted || 0;
    if (o.stage === "pending") pending += o.waiting || 0;
    else waiting += o.waiting || 0;
  }
  const unpaid = outside.some((o) => o.stage === "returned");
  const received = full ? Math.max(0, accepted - qualified) : 0;
  const deliveredAll = ordered > 0 && delivered >= ordered;
  const blocked = task ? p.blocked_reason : "";
  const action = (label: string, tone: string, step?: WorkflowStep) => ({
    label,
    tone,
    step,
  });
  function status() {
    if (p.delivery_review) return action("交付待核对", "amber", "records");
    if (waiting) return action("不合格待处理", "red", "outsourcing");
    if (blocked) return action("生产受阻", "red");
    if (received) return action("待确认合格", "blue", "completion");
    if (ready) return action("可交 " + ready + " 件", "green", "delivery");
    if (deliveredAll)
      return unpaid
        ? action("已交齐 · 待对账", "amber", "outsourcing")
        : action("已交齐", "green", "records");
    if (sent) return action("待回厂", "violet", "outsourcing");
    if (pending) return action("待发出", "amber", "outsourcing");
    if (full)
      return unpaid
        ? action("待对账", "amber", "outsourcing")
        : action("待下单", "violet", "outsourcing");
    if (!steps.length) return action("待安排", "slate", "process");
    if (!current) return action("待确认合格", "blue", "completion");
    return action(
      current.name +
        " · " +
        (current.status === "processing" ? "加工中" : "待开始"),
      "blue",
    );
  }
  const suppliers = Array.from(
    new Set(outside.map((s) => s.supplier).filter(Boolean)),
  ).join("、");
  const expected = outside
    .filter((o) => o.qty > 0 || o.stage === "pending")
    .map((o) => o.expected)
    .filter(Boolean)
    .sort()[0];
  const labels = [
    pending && "待发 " + pending,
    sent && "在外 " + sent,
    waiting && "异常 " + waiting,
    received && "待确认 " + received,
    unpaid && "待对账",
  ].filter(Boolean);
  const detail =
    full || outside.length
      ? [suppliers, ...labels].filter(Boolean).join(" · ") || "待选供应商"
      : steps.length
        ? "工序 " +
          steps.filter((s) => s.status === "completed").length +
          "/" +
          steps.length
        : "未设置工序";
  return {
    ordered,
    qualified,
    delivered,
    ready,
    deliveredAll,
    due: due.slice(0, 10),
    full,
    sent,
    pending,
    waiting,
    received,
    expected,
    detail,
    blocked,
    suppliers,
    ...status(),
  };
}
export function matchPart(p: OrderItem, query: string) {
  const keyword = query.trim().toLowerCase();
  return (
    !keyword ||
    [
      p.part_name,
      p.part_number,
      ...(p.outside || []).map((o) => o.supplier),
    ].some((v) => v?.toLowerCase().includes(keyword))
  );
}
