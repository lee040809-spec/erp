import { useState, type ReactNode, type Ref } from "react";
import type { Order, OrderItem } from "../../types";
import type { WorkflowStep } from "../../utils/partWorkflow";
import PartProgressRow from "./PartProgressRow";
import { matchPart, progress } from "./partProgress";

export function OrderRollup({ items }: { items: OrderItem[] }) {
  const rows = items.map(progress);
  const full = rows.filter((r) => r.full).length;
  const delivered = rows.filter((r) => r.deliveredAll).length;
  const ready = rows.filter(
    (r, i) => r.ready > 0 && !items[i].delivery_review,
  ).length;
  const overdue = items.filter((i) => i.delivery_overdue).length;
  if (!items.length) return null;
  return (
    <span className="pp-rollup">
      <span className="pp-meter">
        <i style={{ width: (100 * delivered) / items.length + "%" }} />
      </span>
      已交齐 {delivered}/{items.length} 项{!!full && <b>全工序外协 {full}</b>}
      {!!ready && <em>可交 {ready}</em>}
      {!!overdue && <strong>逾期 {overdue}</strong>}
    </span>
  );
}

export default function OrderPartsBrowser({
  order,
  items,
  focus,
  focusRef,
  onOpen,
  render,
}: {
  order: Order;
  items: OrderItem[];
  focus?: number;
  focusRef: Ref<HTMLDivElement>;
  onOpen: (id: number, step?: WorkflowStep) => void;
  render: (item: OrderItem, index: number) => ReactNode;
}) {
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("全部");
  const size = 20;
  const [page, setPage] = useState(() =>
    Math.max(0, Math.floor(items.findIndex((i) => i.id === focus) / size)),
  );
  const rows = items
    .map((item, index) => ({ item, index, s: progress(item) }))
    .filter((r) => matchPart(r.item, query));
  const groups: Record<string, (r: (typeof rows)[number]) => boolean> = {
    全部: () => true,
    厂内加工: (r) => !r.s.full,
    全工序外协: (r) => r.s.full,
    待回厂: (r) => r.s.sent > 0,
    可交货: (r) => r.s.ready > 0 && !r.item.delivery_review,
    已交齐: (r) => r.s.deliveredAll,
    逾期: (r) => !!r.item.delivery_overdue,
  };
  const filtered = rows.filter(groups[filter]);
  const last = Math.max(0, Math.ceil(filtered.length / size) - 1),
    current = Math.min(last, page);
  return (
    <section
      className="pp-browser"
      aria-label={"订单零件 " + order.order_number}
    >
      <div className="pp-tools">
        <input
          type="search"
          placeholder="本单零件名 / 图号 / 供应商"
          aria-label="本单查找零件"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value);
            setPage(0);
          }}
        />
        {Object.entries(groups).map(([key, fn]) => (
          <button
            key={key}
            type="button"
            aria-pressed={filter === key}
            onClick={() => {
              setFilter(key);
              setPage(0);
            }}
          >
            {key} <b>{rows.filter(fn).length}</b>
          </button>
        ))}
        {last > 0 && (
          <span className="pp-pages">
            <button
              type="button"
              disabled={!current}
              onClick={() => setPage(current - 1)}
            >
              上一页
            </button>
            {current + 1}/{last + 1}
            <button
              type="button"
              disabled={current === last}
              onClick={() => setPage(current + 1)}
            >
              下一页
            </button>
          </span>
        )}
      </div>
      {filtered
        .slice(current * size, (current + 1) * size)
        .map(({ item, index }) => (
          <PartProgressRow
            key={item.id || index}
            part={item}
            number={index + 1}
            customerId={order.customer_id}
            sourceRef={focus && item.id === focus ? focusRef : undefined}
            onOpen={(step) => item.id && onOpen(item.id, step)}
          >
            {() => render(item, index)}
          </PartProgressRow>
        ))}
      {!filtered.length && (
        <div className="pp-tools">
          没有匹配的零件
          <button
            type="button"
            onClick={() => {
              setFilter("全部");
              setQuery("");
              setPage(0);
            }}
          >
            查看全部
          </button>
        </div>
      )}
    </section>
  );
}
