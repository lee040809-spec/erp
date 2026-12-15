import { useCallback } from "react";
import { fetchOrdersApi } from "../../services/api";
import { useAsyncResource } from "../../hooks/useAsyncResource";

export default function ExistingOrderNotice({ number }: { number: string }) {
  const lookup = useCallback(
    () => fetchOrdersApi(undefined, 1, 100, undefined, { orderNumber: number }),
    [number],
  );
  const { data, error, loading, reload } = useAsyncResource(lookup, {
    data: [],
    total: 0,
  });
  const exact = data.data.filter(
    (o) => o.order_number?.trim().toLowerCase() === number.toLowerCase(),
  );
  return (
    <aside className="erp-card p-3 bg-amber-50 text-sm" role="alert">
      <strong>
        订单号 {number} 已存在，请核对原单或更换编号。当前填写内容已保留。
      </strong>
      {loading ? (
        <p>正在核对已有订单…</p>
      ) : error ? (
        <button type="button" className="erp-btn" onClick={reload}>
          重新核对
        </button>
      ) : exact.length ? (
        exact.map((o) => (
          <details key={o.id} className="mt-1">
            <summary className="cursor-pointer">
              查看已有订单 · {o.customer_short_name || o.customer_name} ·{" "}
              {o.start_date?.slice(0, 10)} · {o.items?.length} 项零件
            </summary>
            {o.items?.map((i) => (
              <p key={i.id}>
                {i.part_name} {i.part_number} · {i.quantity} 件 · 交期{" "}
                {i.due_date?.slice(0, 10) || "待确认"}
              </p>
            ))}
          </details>
        ))
      ) : (
        <p>请在订单管理按订单号查询原单。</p>
      )}
    </aside>
  );
}
