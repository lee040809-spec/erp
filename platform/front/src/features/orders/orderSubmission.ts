import type { Order, OrderProcess, OrderItem } from "../../types";

export function submissionID() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
}

export function withDelivery(steps: OrderProcess[] = []): OrderProcess[] {
  const delivery = steps.filter((p) => p.name.trim() === "送货");
  if (delivery.length > 1) throw new Error("送货工序重复，请保留一个送货节点");
  return [
    ...steps.filter((p) => p.name.trim() !== "送货"),
    delivery[0] || {
      name: "送货",
      is_outsourced: false,
      outsourcing_fee: 0,
      status: "pending" as const,
    },
  ].map((step, i) => ({ ...step, sort_order: i }));
}

// Only untouched existing lines can use the small, ID-only mode change.
// Another edit or a restored draft uses normal line validation and saving.
const modeOnly = new WeakSet<OrderItem>();
export function markModeOnly(part: OrderItem) {
  modeOnly.add(part);
}

// A draft carries its original revision. Never silently attach a fresh revision
// to a restored snapshot, including when another user has added a part.
export function trackEdits(
  before: Partial<Order>,
  next: Partial<Order>,
): Partial<Order> {
  if (!next.id || !next.unchanged_item_ids || next.items === before.items)
    return next;
  const retained = new Set(next.items);
  const unchanged = new Set(next.unchanged_item_ids);
  return {
    ...next,
    unchanged_item_ids: (before.items || []).flatMap((item) =>
      item.id && unchanged.has(item.id) && retained.has(item) ? [item.id] : [],
    ),
  };
}

export function buildOrderSubmission(order: Partial<Order>) {
  const parts = order.items || [];
  if (order.id && !order.edit_token)
    throw new Error("此草稿缺少原始订单版本，请保留草稿内容并重新打开订单核对");
  if (!order.id && !order.request_id)
    throw new Error("缺少本次提交标识，请重新打开新建订单");
  const skip = new Set(order.id ? order.unchanged_item_ids : []);
  const whole = order.id
    ? parts.flatMap((p) =>
        p.id && !skip.has(p.id) && modeOnly.has(p) ? [p.id] : [],
      )
    : [];
  for (const id of whole) skip.add(id);
  return {
    ...order,
    whole_part_ids: whole,
    order_number: order.order_number?.trim() || "",
    start_date: order.start_date || parts.find((p) => p.start_date)?.start_date,
    due_date: order.due_date || parts.find((p) => p.due_date)?.due_date,
    items: parts
      .filter((p) => !p.id || !skip.has(p.id))
      .map((part) => ({
        ...part,
        processes: withDelivery(part.processes),
      })),
  };
}
