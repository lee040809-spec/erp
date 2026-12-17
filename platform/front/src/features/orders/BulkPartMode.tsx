import { useState } from "react";
import type { OrderItem } from "../../types";
import { isWhole, lockReason, matchPart } from "./partProgress";
import "./part-progress.css";

export default function BulkPartMode({
  items,
  apply,
  disabled,
  locate,
}: {
  items: OrderItem[];
  apply: (indices: number[], enabled: boolean) => boolean;
  disabled: boolean;
  locate: (n: number) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [selected, setSelected] = useState<number[]>([]);
  const [onlyFree, setFree] = useState(false);
  const [note, setNote] = useState("");
  const rows = items.map((part, index) => ({
    part,
    index,
    lock: lockReason(part),
    full: isWhole(part.processes),
  }));
  const found = rows.filter(
    (r) => matchPart(r.part, query) && (!onlyFree || !r.lock),
  );
  const available = found.filter((r) => !r.lock).map((r) => r.index);
  const checked = new Set(selected);
  const togglePage = (all: boolean) => {
    for (const index of available)
      all ? checked.add(index) : checked.delete(index);
    setSelected([...checked]);
  };
  function change(enabled: boolean) {
    const targets = rows
      .filter((r) => checked.has(r.index) && !r.lock && enabled !== r.full)
      .map((r) => r.index);
    if (!targets.length) {
      setNote("选中的零件无需变更");
      return;
    }
    if (apply(targets, enabled)) {
      setSelected([]);
      setNote("已调整 " + targets.length + " 项，保存订单后生效");
    }
  }
  return (
    <section className="pp-bulk">
      <div className="pp-tools">
        <button
          type="button"
          aria-expanded={open}
          aria-pressed={open}
          onClick={() => setOpen(!open)}
        >
          批量设置加工方式
        </button>
        <span>
          共 {items.length} 项 · 全工序外协 {rows.filter((r) => r.full).length}{" "}
          项
        </span>
        <span role="status" className="text-emerald-700">
          {note}
        </span>
      </div>
      {open && (
        <div className="border rounded-lg border-slate-200 mb-2">
          <div className="pp-tools">
            <input
              type="search"
              placeholder="查找零件名 / 图号"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") e.preventDefault();
              }}
            />
            <label>
              <input
                type="checkbox"
                checked={onlyFree}
                onChange={(e) => setFree(e.target.checked)}
              />{" "}
              只看可修改
            </label>
            <button type="button" onClick={() => togglePage(true)}>
              选中可修改的 {available.length} 项
            </button>
            <button type="button" onClick={() => setSelected([])}>
              清空
            </button>
          </div>
          <div className="overflow-auto max-h-72 divide-y divide-slate-100">
            {found.map(({ part, index, lock, full }) => (
              <div
                key={index}
                className="flex gap-3 px-3 py-1.5 items-center text-sm"
              >
                <label className="flex gap-2 flex-1 items-center cursor-pointer">
                  <input
                    type="checkbox"
                    disabled={!!lock || disabled}
                    checked={checked.has(index) && !lock}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked
                          ? [...selected, index]
                          : selected.filter((i) => i !== index),
                      )
                    }
                  />
                  {index + 1} · {part.part_name || "未命名"} {part.part_number}{" "}
                  <span className="text-slate-500">{part.quantity} 件</span>
                </label>
                <span className={full ? "text-violet-700" : "text-slate-600"}>
                  {full ? "全工序外协" : "按工序"}
                  {lock ? " · " + lock : ""}
                </span>
                <button
                  type="button"
                  className="text-blue-700"
                  onClick={() => locate(index)}
                >
                  定位
                </button>
              </div>
            ))}
            {!found.length && <p className="text-sm p-3">暂无匹配零件</p>}
          </div>
          <div className="pp-tools">
            <span>已选 {selected.length} 项（含筛选外）</span>
            <button
              type="button"
              className="erp-btn erp-primary"
              disabled={disabled || !selected.length}
              onClick={() => change(true)}
            >
              设为全工序外协
            </button>
            <button
              type="button"
              className="erp-btn"
              disabled={disabled || !selected.length}
              onClick={() => change(false)}
            >
              改回按工序
            </button>
          </div>
        </div>
      )}
    </section>
  );
}
