import type { Order } from "../../types";
import { authFetch } from "../../components/shared";
import { buildOrderSubmission } from "./orderSubmission";
import type { FormErrors } from "../../components/OrderModal";

export function validateHeader(newOrder: Partial<Order>) {
  const errors: FormErrors = {};
  const hasOrderDate =
    newOrder.start_date ||
    (newOrder.items && newOrder.items.some((item) => item.start_date));
  const hasDueDate =
    newOrder.due_date ||
    (newOrder.items && newOrder.items.some((item) => item.due_date));
  if (!newOrder.customer_id) {
    errors.customer = "请选择客户";
  }
  if (!hasOrderDate) {
    errors.orderDate = "订单日期不能为空";
  }
  if (!hasDueDate) {
    errors.deliveryDate = "订单交期不能为空";
  }
  if (!newOrder.items || newOrder.items.length === 0) {
    errors.items = "请添加至少一个零件";
  }

  return errors;
}

export async function saveOrder(order: Partial<Order>) {
  const payload = buildOrderSubmission(order);
  const url = order.id
    ? `/api/platform/orders/${order.id}`
    : "/api/platform/orders";
  const response = await authFetch(url, {
    method: order.id ? "PATCH" : "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  const result = await response.json().catch(() => null);
  if (!response.ok) {
    if (result?.code === "duplicate_order_number" && payload.order_number)
      return { duplicate: true, number: payload.order_number };
    throw new Error(result?.error || result?.message || "请检查订单信息后重试");
  }
  if (!order.id && !result?.id)
    throw new Error(
      "本次保存结果未返回，请保留表单并原样重试，系统将核对提交记录。",
    );
  return {
    duplicate: false,
    number: result?.order_number || payload.order_number,
  };
}
