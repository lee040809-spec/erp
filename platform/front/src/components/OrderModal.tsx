import { markModeOnly } from "../features/orders/orderSubmission";
import BulkPartMode from "../features/orders/BulkPartMode";
import { isWhole, lockReason, setWhole } from "../features/orders/partProgress";
import { readScoped, writeScoped } from "../utils/scopedStorage";
import {
  changeOrderDate,
  copyOrder,
  copyPart,
} from "../features/orders/orderEditing";
import { useOrderDraft } from "../features/orders/useOrderDraft";
import { focusInvalidField } from "../utils/formFeedback";
import DrawingButton from "../features/drawings/DrawingButton";
import DeliveryBatchEditor, {
  invalidDeliveryPlan,
} from "./DeliveryBatchEditor";
import { formatAmount } from "../utils/money";
import { calculateOrderAmounts } from "../utils/orderAmounts";
import React, { useMemo, useEffect, useState, useRef } from "react";

import { X, Plus, Trash2 } from "lucide-react";
import { Order, Customer, OrderItem } from "../types";
import {
  submissionID,
  trackEdits,
  withDelivery,
} from "../features/orders/orderSubmission";
import ProcessCell from "./ProcessCell";
import ProcessTimelineModal from "./ProcessTimelineModal";
import ExistingOrderNotice from "../features/orders/ExistingOrderNotice";
import OrderProcessDates, {
  invalidOrderProcessDates,
} from "./OrderProcessDates";
import { formatDate, StatusBadge } from "./shared";
import { useDraftGuard } from "../hooks/useDraftGuard";
export interface FormErrors {
  items?: string;
  customer?: string;
  orderDate?: string;
  deliveryDate?: string;
}
interface OrderModalProps {
  show: boolean;
  onClose: () => void;
  onRouteSaved?: () => void;
  duplicateNumber?: string;
  newOrder: Partial<Order>;
  setNewOrder: (order: Partial<Order>) => void;
  customers: Customer[];
  customerSearch: string;
  setCustomerSearch: (search: string) => void;
  showCustomerDropdown: boolean;
  setShowCustomerDropdown: (show: boolean) => void;
  customerDropdownRef: React.RefObject<HTMLDivElement>;
  formErrors: FormErrors;
  setFormErrors: (errors: FormErrors) => void;
  onSubmit: (e: React.FormEvent, onSaved?: () => void) => void | Promise<void>;
  isSaving: boolean;
  hideCostFields?: boolean; // 生产成本和外协费用
  hidePriceFields?: boolean; // 订单价格按订单管理权限独立控制
}
const OrderModal: React.FC<OrderModalProps> = (p) => {
  const {
    show,
    onClose,
    newOrder,
    setNewOrder,
    customers,
    customerSearch,
    setCustomerSearch,
    showCustomerDropdown,
    setShowCustomerDropdown,
    customerDropdownRef,
    formErrors,
    setFormErrors,
    onSubmit,
    isSaving,
    hideCostFields = false,
    hidePriceFields = false,
  } = p;
  const guard = useDraftGuard(show, newOrder.id || "new", isSaving);
  const pageSize = 10;
  const [partPage, setPartPage] = useState(0);
  const [target, setTarget] = useState<number | null>(null);
  const locate = (index: number) => {
    setPartPage(Math.floor(index / pageSize));
    setTarget(index);
  };
  useEffect(() => {
    if (target === null || typeof document === "undefined") return;
    const part = document.querySelector<HTMLElement>(
      '[data-order-part="' + target + '"]',
    );
    part?.scrollIntoView?.({ block: "center" });
    part
      ?.querySelector<HTMLElement>(
        "[data-part-error],.erp-order-item-name input",
      )
      ?.focus();
    setTarget(null);
  }, [target, partPage]);
  const errorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (show && Object.values(formErrors).some(Boolean)) {
      const index = formErrors.items?.match(/^第(\d+)项/);
      if (index && typeof document !== "undefined") {
        locate(Number(index[1]) - 1);
        const part = document.querySelector<HTMLElement>(
          `[data-order-part="${Number(index[1]) - 1}"]`,
        );
        if (part) {
          const fields = part.querySelector("details");
          if (fields) fields.open = true;
          part.querySelector<HTMLElement>("[data-part-error]")?.focus();
          part.scrollIntoView?.({ block: "center" });
          return;
        }
      }
      errorRef.current?.focus();
      errorRef.current?.scrollIntoView?.({ block: "center" });
    }
  }, [show, formErrors]);
  const draft = useOrderDraft(show, newOrder);
  const close = () => {
    if (guard.confirmDiscard()) onClose();
  };
  const [manual, setManual] = useState(false);
  const [originals] = useState(
    () => new Map((newOrder.items || []).map((i) => [i.id, i])),
  );
  const updateOrder = (next: Partial<Order>) => {
    const order = trackEdits(newOrder, next);
    guard.markChanged();
    draft.markChanged(order);
    setNewOrder(order);
  };
  const lastCustomer = readScoped<{ id?: number }>("last-order-customer", {});
  const recentCustomer = customers.find((c) => c.id === lastCustomer.id);
  const selectCustomer = (c: Customer) => {
    updateOrder({
      ...newOrder,
      customer_id: c.id,
      customer_name: c.name,
      customer_short_name: c.short_name,
      contact_name: c.contacts?.length === 1 ? c.contacts[0].name : undefined,
    });
    writeScoped("last-order-customer", { id: c.id });
    setCustomerSearch("");
    setShowCustomerDropdown(false);
    setFormErrors({ ...formErrors, customer: "" });
  };
  const items = newOrder.items || [];
  const page = Math.min(
    partPage,
    Math.max(0, Math.ceil(items.length / pageSize) - 1),
  );
  function applyMode(indices: number[], enabled: boolean) {
    const targets = new Set(indices);
    const replacing = indices.filter(
      (i) =>
        enabled &&
        !isWhole(items[i].processes) &&
        items[i].processes?.some((p) => p.name !== "送货"),
    );
    if (
      replacing.length &&
      !window.confirm(
        "其中 " +
          replacing.length +
          " 项已有待加工工序。改为全工序外协会移除这些工序及排期，保留送货和图纸。确认继续？",
      )
    )
      return false;
    const next = items.map((item, index) => {
      if (!targets.has(index)) return item;
      const updated = setWhole(item, enabled);
      if (enabled && updated !== item) {
        if (item.id && newOrder.unchanged_item_ids?.includes(item.id))
          markModeOnly(updated);
      }
      return updated;
    });
    updateOrder({ ...newOrder, items: next });
    return true;
  }
  const routeSaved = useRef(false);
  const [routeItem, setRouteItem] = useState<number | null>(null);
  useEffect(() => setRouteItem(null), [show, newOrder.id]);
  const amounts = useMemo(() => calculateOrderAmounts(items), [items]);
  const total = amounts.total;
  useEffect(() => {
    if (
      show &&
      !hidePriceFields &&
      Number.isFinite(total) &&
      total !== newOrder.total_amount
    )
      setNewOrder({ ...newOrder, total_amount: total });
  }, [show, hidePriceFields, total, newOrder, setNewOrder]);
  const itemUpdate = (index: number, changes: Partial<OrderItem>) => {
    const updated = items.map((item, n) =>
      n === index ? { ...item, ...changes } : item,
    );
    if (hidePriceFields) {
      updateOrder({ ...newOrder, items: updated });
      return;
    }
    const calculated = calculateOrderAmounts(updated);
    updateOrder({
      ...newOrder,
      total_amount: Number.isFinite(calculated.total)
        ? calculated.total
        : undefined,
      items: updated.map((item, n) =>
        n !== index
          ? item
          : {
              ...item,
              total_price: Number.isFinite(calculated.itemTotals[n])
                ? calculated.itemTotals[n]
                : undefined,
            },
      ),
    });
  };
  const selectedCustomer = customers.find(
    (c) => Number(c.id) === Number(newOrder.customer_id),
  );
  const matches = customers.filter((c) =>
    [c.short_name, c.name].some((name) =>
      String(name || "")
        .toLowerCase()
        .includes(customerSearch.trim().toLowerCase()),
    ),
  );
  const add = () => {
    locate(items.length);
    updateOrder({
      ...newOrder,
      items: [
        ...items,
        {
          part_name: "",
          quantity: 1,
          production_quantity: 1,
          unit_price: 0,
          total_price: 0,
          status: "pending",
          start_date: newOrder.start_date,
          due_date: newOrder.due_date,
          supply_mode: "self_purchased",
          currency: "CNY",
          tax_inclusive: false,
          processes: [],
        },
      ],
    });
  };
  const removeItem = (index: number) => {
    const item = items[index];
    if (!item) return;
    if (
      (item.id ||
        item.part_name ||
        item.part_number ||
        item.processes?.length ||
        item.drawing_ids?.length) &&
      !window.confirm(
        `确定从订单表单中移除“${item.part_name || `零件 ${index + 1}`}”吗？保存订单后才会生效，已有业务记录仍受系统保护。`,
      )
    )
      return;
    updateOrder({
      ...newOrder,
      items: items.filter((_, n) => n !== index),
      removed_item_ids: item.id
        ? [...(newOrder.removed_item_ids || []), item.id]
        : newOrder.removed_item_ids,
    });
  };
  if (!show) return null;
  return (
    <div
      data-escape-dialog
      data-escape-blocked={isSaving}
      className="erp-overlay z-[100]"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="order-dialog-title"
        className="erp-dialog erp-order-dialog flex flex-col overflow-hidden"
      >
        <header className="erp-order-dialog-header border-b border-slate-100 flex items-center justify-between">
          <div>
            <h3 id="order-dialog-title" className="text-xl font-bold">
              {newOrder.id ? "编辑订单" : "新建订单"}
            </h3>
            <p className="text-xs text-slate-400 mt-1">
              {newOrder.order_number || "填写基本信息，再添加零件与生产安排"}
            </p>
          </div>
          <button
            data-escape-close
            aria-label="关闭订单编辑"
            type="button"
            disabled={isSaving}
            onClick={close}
            className="erp-btn"
          >
            <X size={18} />
          </button>
        </header>
        <form
          onInvalid={(e) => focusInvalidField(e.currentTarget)}
          onSubmit={(e) => {
            e.preventDefault();
            for (const [index, item] of items.entries()) {
              const report = (message: string) =>
                setFormErrors({
                  items: `第${index + 1}项 · ${item.part_name || "零件"} · ${message}`,
                });
              if (!item.part_name?.trim() || !item.due_date)
                return report("请填写零件名称与客户交期");
              const production = item.production_quantity ?? item.quantity;
              if (
                !Number.isInteger(item.quantity) ||
                item.quantity <= 0 ||
                !Number.isInteger(production) ||
                production < item.quantity
              )
                return report(
                  "订单数量须为正整数，投产数量须为不小于订单数量的整数",
                );
              if (
                invalidDeliveryPlan(
                  item.delivery_plan || [],
                  item.quantity,
                  production,
                  item.due_date || "",
                  item.start_date || newOrder.start_date,
                )
              )
                return report("请核对分批名称、数量合计和交期范围");
              const steps = item.processes || [];
              if (
                steps.some((s) => !s.name.trim() || s.name.trim().length > 100)
              )
                return report("工序名称须填写，最多100个字");
              if (steps.filter((s) => s.name.trim() === "送货").length > 1)
                return report("送货工序重复，请保留末尾的送货节点");
              if (invalidOrderProcessDates(steps))
                return report("计划结束不能早于计划开始，不确定的日期可留空");
            }
            if (!hidePriceFields && amounts.error) {
              setFormErrors({ items: amounts.error });
              return;
            }
            if (
              !hidePriceFields &&
              items.some(
                (i) =>
                  i.id &&
                  (originals.get(i.id)?.unit_price || 0) > 0 &&
                  i.unit_price !== originals.get(i.id)?.unit_price,
              ) &&
              !window.confirm(
                "修改已有单价将影响后续送货对账，已确认的历史金额保留。确定继续吗？",
              )
            )
              return;
            void onSubmit(e, draft.captureSubmission());
          }}
          className="min-h-0 flex flex-col"
        >
          <fieldset disabled={isSaving} className="contents">
            <div className="erp-order-dialog-body overflow-y-auto">
              {!!p.duplicateNumber &&
                p.duplicateNumber === newOrder.order_number?.trim() && (
                  <ExistingOrderNotice number={p.duplicateNumber} />
                )}
              {draft.available && (
                <aside className="erp-card p-3 bg-blue-50">
                  <p>
                    发现本账号未提交的订单草稿。恢复前请核对单据和价格是否仍有效。
                  </p>
                  <button
                    type="button"
                    className="erp-btn"
                    onClick={() => {
                      const saved = draft.restore();
                      if (saved) {
                        guard.markChanged();
                        setManual(!!saved.order_number);
                        setNewOrder(
                          saved.id || saved.request_id
                            ? saved
                            : { ...saved, request_id: submissionID() },
                        );
                        setCustomerSearch("");
                      }
                    }}
                  >
                    恢复草稿
                  </button>
                  <button
                    type="button"
                    className="erp-btn"
                    onClick={draft.forget}
                  >
                    删除草稿
                  </button>
                </aside>
              )}
              {newOrder.id && (
                <button
                  type="button"
                  className="erp-btn"
                  onClick={() => {
                    if (
                      window.confirm(
                        "复制为新订单，只带客户、零件、报价和工艺，不复制实际加工、交货、费用及图纸。继续吗？",
                      )
                    ) {
                      setManual(false);
                      updateOrder({
                        ...copyOrder(newOrder),
                        request_id: submissionID(),
                      });
                      setCustomerSearch("");
                    }
                  }}
                >
                  复制为新订单
                </button>
              )}
              {Object.values(formErrors).some(Boolean) && (
                <div
                  role="alert"
                  ref={errorRef}
                  tabIndex={-1}
                  className="text-sm text-rose-600 bg-rose-50 rounded-xl p-3"
                >
                  {Object.values(formErrors).filter(Boolean).join("；")}
                </div>
              )}
              {!newOrder.id && !newOrder.customer_id && recentCustomer && (
                <button
                  type="button"
                  className="erp-btn text-sm"
                  onClick={() => selectCustomer(recentCustomer)}
                >
                  使用上次客户：
                  {recentCustomer.short_name || recentCustomer.name}
                </button>
              )}
              <section className="erp-card erp-order-header-card bg-slate-50/50">
                <h4 className="font-semibold text-sm mb-2">订单信息</h4>
                <div className="erp-order-form-fields erp-order-header-fields">
                  <div
                    className="relative erp-order-header-customer"
                    ref={customerDropdownRef}
                  >
                    <label className="erp-label">
                      客户 *
                      <input
                        aria-label="选择客户"
                        className="erp-input"
                        placeholder="搜索并选择客户"
                        value={
                          customerSearch ||
                          selectedCustomer?.short_name ||
                          selectedCustomer?.name ||
                          ""
                        }
                        onFocus={() => setShowCustomerDropdown(true)}
                        onChange={(e) => {
                          setCustomerSearch(e.target.value);
                          setShowCustomerDropdown(true);
                          updateOrder({
                            ...newOrder,
                            customer_id: undefined,
                            customer_name: undefined,
                            customer_short_name: undefined,
                            contact_name: undefined,
                          });
                        }}
                      />
                    </label>
                    {showCustomerDropdown && (
                      <div className="absolute top-full w-full z-20 bg-white shadow-xl border border-slate-200 rounded-xl max-h-48 overflow-auto mt-1">
                        {matches.map((c) => (
                          <button
                            key={c.id}
                            type="button"
                            className="block w-full text-left px-3 py-2.5 text-sm hover:bg-blue-50"
                            onClick={() => {
                              selectCustomer(c);
                            }}
                          >
                            {c.short_name || c.name}
                          </button>
                        ))}
                        {!matches.length && (
                          <p className="text-xs p-3 text-slate-400">
                            没有匹配的客户
                          </p>
                        )}
                      </div>
                    )}
                  </div>
                  <label className="erp-label erp-order-header-contact">
                    联系人
                    <select
                      className="erp-input"
                      disabled={!newOrder.customer_id}
                      value={newOrder.contact_name || ""}
                      onChange={(e) =>
                        updateOrder({
                          ...newOrder,
                          contact_name: e.target.value || undefined,
                        })
                      }
                    >
                      <option value="">选择联系人</option>
                      {selectedCustomer?.contacts?.map((c) => (
                        <option key={c.id || c.name} value={c.name}>
                          {c.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="erp-label erp-order-header-date">
                    订单日期 *
                    <input
                      type="date"
                      required
                      className="erp-input"
                      value={newOrder.start_date || ""}
                      onChange={(e) => {
                        updateOrder(changeOrderDate(newOrder, e.target.value));
                        setFormErrors({ ...formErrors, orderDate: "" });
                      }}
                    />
                  </label>
                  <label className="erp-label erp-order-header-priority">
                    优先级
                    <select
                      className="erp-input"
                      value={newOrder.priority || "medium"}
                      onChange={(e) =>
                        updateOrder({
                          ...newOrder,
                          priority: e.target.value as Order["priority"],
                        })
                      }
                    >
                      <option value="low">较低</option>
                      <option value="medium">普通</option>
                      <option value="high">紧急</option>
                    </select>
                  </label>
                  <div className="erp-label erp-order-header-number">
                    {newOrder.id ? (
                      "订单号"
                    ) : (
                      <label className="flex gap-1 items-center">
                        <input
                          type="checkbox"
                          checked={manual}
                          onChange={(e) => {
                            setManual(e.target.checked);
                            if (!e.target.checked)
                              updateOrder({ ...newOrder, order_number: "" });
                          }}
                        />
                        手工编号
                      </label>
                    )}
                    <input
                      className="erp-input"
                      aria-label="订单号"
                      required={!!newOrder.id || manual}
                      pattern=".*\S.*"
                      disabled={!newOrder.id && !manual}
                      placeholder={
                        newOrder.id || manual
                          ? "请输入订单号"
                          : "保存时自动编号"
                      }
                      value={newOrder.order_number || ""}
                      onChange={(e) =>
                        updateOrder({
                          ...newOrder,
                          order_number: e.target.value,
                        })
                      }
                    />
                  </div>
                  <details className="col-span-full">
                    <summary className="text-sm cursor-pointer text-slate-500">
                      订单名称与备注（选填）
                    </summary>
                    <div className="grid gap-2 sm:grid-cols-2 pt-2">
                      {" "}
                      <label className="erp-label erp-order-header-name">
                        订单名称
                        <input
                          className="erp-input"
                          value={newOrder.order_name || ""}
                          onChange={(e) =>
                            updateOrder({
                              ...newOrder,
                              order_name: e.target.value,
                            })
                          }
                        />
                      </label>
                      <label className="erp-label erp-order-header-notes">
                        订单备注
                        <input
                          className="erp-input"
                          value={newOrder.notes || ""}
                          onChange={(e) =>
                            updateOrder({ ...newOrder, notes: e.target.value })
                          }
                        />
                      </label>
                    </div>
                  </details>
                </div>
              </section>
              {hidePriceFields && (
                <p className="text-xs text-slate-500">
                  当前账号无订单价格维护权限，单价与金额需由有订单管理权限的人员填写。
                </p>
              )}
              <div className="flex justify-between items-center">
                <div>
                  <h4 className="font-semibold">零件与生产</h4>
                  <p className="text-xs text-slate-400 mt-1">
                    投产可多于订单，超出合格件作为备用件、不计产值
                  </p>
                </div>
                <button
                  type="button"
                  onClick={add}
                  className="erp-btn erp-primary"
                >
                  <Plus size={15} />
                  添加零件
                </button>
              </div>
              {!newOrder.id && (
                <p className="erp-order-create-hint text-xs text-slate-500 bg-blue-50 rounded-xl">
                  新建时填写订单数量、投产数量与客户交期；报废、已交货数量和实际完工日期在后续生产、完工与交货时记录。
                </p>
              )}
              {!items.length && (
                <button
                  type="button"
                  onClick={add}
                  className="erp-card w-full py-10 text-sm text-blue-600 border-dashed"
                >
                  ＋ 添加第一个零件
                </button>
              )}
              {items.length > 1 && (
                <BulkPartMode
                  key={items.length}
                  items={items}
                  disabled={isSaving}
                  apply={applyMode}
                  locate={locate}
                />
              )}
              {items.length > pageSize && (
                <div className="pp-tools">
                  <span>
                    本页第 {page * pageSize + 1}–
                    {Math.min(items.length, (page + 1) * pageSize)} 项
                  </span>
                  <button
                    type="button"
                    disabled={page === 0}
                    onClick={() => setPartPage(page - 1)}
                  >
                    上一页
                  </button>
                  <select
                    aria-label="选择零件页"
                    value={page}
                    onChange={(e) => setPartPage(Number(e.target.value))}
                  >
                    {Array.from(
                      { length: Math.ceil(items.length / pageSize) },
                      (_, i) => (
                        <option key={i} value={i}>
                          第 {i + 1} 页
                        </option>
                      ),
                    )}
                  </select>
                  <button
                    type="button"
                    disabled={(page + 1) * pageSize >= items.length}
                    onClick={() => setPartPage(page + 1)}
                  >
                    下一页
                  </button>
                </div>
              )}
              {items.map(
                (item, index) =>
                  Math.floor(index / pageSize) === page && (
                    <section
                      data-order-part={index}
                      key={item.id || "new-" + index}
                      className="erp-card erp-order-part-card"
                    >
                      <div className="flex justify-between items-center flex-wrap gap-1">
                        <span className="text-sm font-semibold text-slate-600">
                          {item.id &&
                            originals.get(item.id)?.status === "delivered" &&
                            item.quantity >
                              (originals.get(item.id)?.quantity || 0) && (
                              <span className="text-amber-700 mr-2">
                                已交 {item.delivered_quantity || 0}{" "}
                                件，追加后还需交{" "}
                                {Math.max(
                                  0,
                                  item.quantity -
                                    (item.delivered_quantity || 0),
                                )}{" "}
                                件
                              </span>
                            )}
                          零件 {index + 1}{" "}
                          {item.part_name && `· ${item.part_name}`}
                        </span>
                        <div className="flex gap-2 items-center">
                          <StatusBadge status={item.status} />
                          <label
                            className="inline-flex items-center gap-1 text-sm font-semibold text-violet-800"
                            title={
                              lockReason(item) ||
                              "由供应商交付成品，无需填写工序或排期"
                            }
                          >
                            <input
                              type="checkbox"
                              checked={isWhole(item.processes)}
                              aria-label={"零件" + (index + 1) + "全工序外协"}
                              disabled={!!lockReason(item) || isSaving}
                              onChange={(e) =>
                                applyMode([index], e.target.checked)
                              }
                            />
                            全工序外协
                          </label>
                          <button
                            type="button"
                            className="erp-btn"
                            onClick={() => {
                              locate(items.length);
                              updateOrder({
                                ...newOrder,
                                items: [
                                  ...items,
                                  copyPart(
                                    item,
                                    newOrder.start_date || "",
                                    item.due_date || "",
                                  ),
                                ],
                              });
                            }}
                          >
                            复制零件
                          </button>
                          <DrawingButton
                            itemId={item.id}
                            partName={item.part_name}
                            partNumber={item.part_number}
                            customerId={newOrder.customer_id}
                            count={
                              item.drawing_count || (item.has_drawing ? 1 : 0)
                            }
                            drafts={item.drawing_drafts}
                            disabled={isSaving}
                            onDraftChange={(drawing_drafts) =>
                              itemUpdate(index, {
                                drawing_drafts,
                                drawing_ids: drawing_drafts.map((d) => d.id),
                              })
                            }
                          />
                          <button
                            type="button"
                            aria-label={`删除零件${index + 1}`}
                            className="erp-btn text-rose-500 py-1 min-h-8"
                            onClick={() => removeItem(index)}
                          >
                            <Trash2 size={14} />
                          </button>
                        </div>
                      </div>
                      {formErrors.items?.startsWith(`第${index + 1}项`) && (
                        <p
                          data-part-error
                          role="alert"
                          tabIndex={-1}
                          className="text-rose-700 text-sm"
                        >
                          {formErrors.items}
                        </p>
                      )}
                      <details open className="erp-order-part-fields">
                        <summary className="cursor-pointer text-xs text-slate-500 py-2">
                          数量 {item.quantity || 0}
                          {!hidePriceFields && (
                            <>
                              {" "}
                              · 单价 {formatAmount(item.unit_price)} · 总额{" "}
                              {formatAmount(item.quantity * item.unit_price)}
                            </>
                          )}{" "}
                          · 展开 / 收起填写内容
                        </summary>{" "}
                        <div
                          className={`erp-order-form-fields erp-order-item-fields ${!hidePriceFields ? "has-prices" : ""} ${!hideCostFields ? "has-material" : ""}`}
                        >
                          <label className="erp-label erp-order-item-name">
                            零件名称 *
                            <input
                              required
                              className="erp-input"
                              value={item.part_name || ""}
                              onChange={(e) =>
                                itemUpdate(index, { part_name: e.target.value })
                              }
                            />
                          </label>
                          <label className="erp-label erp-order-item-number">
                            零件号 / 图号
                            <input
                              className="erp-input"
                              value={item.part_number || ""}
                              onChange={(e) =>
                                itemUpdate(index, {
                                  part_number: e.target.value,
                                })
                              }
                            />
                          </label>
                          <label className="erp-label erp-order-item-quantity">
                            订单数量 *
                            <input
                              required
                              type="number"
                              min="1"
                              max={2147483647}
                              step="1"
                              className="erp-input"
                              value={item.quantity || ""}
                              onChange={(e) => {
                                const qty = Number(e.target.value);
                                itemUpdate(index, {
                                  quantity: qty,
                                  production_quantity: Math.max(
                                    qty,
                                    item.production_quantity ||
                                      item.quantity ||
                                      qty,
                                  ),
                                });
                              }}
                            />
                          </label>
                          <label className="erp-label erp-order-item-production">
                            投产数量 *
                            <input
                              required
                              type="number"
                              min={item.quantity || 1}
                              max={2147483647}
                              step="1"
                              className="erp-input"
                              value={
                                item.production_quantity ?? item.quantity ?? ""
                              }
                              onChange={(e) =>
                                itemUpdate(index, {
                                  production_quantity: Number(e.target.value),
                                })
                              }
                            />
                          </label>
                          <label className="erp-label erp-order-item-due">
                            客户交期 *
                            <input
                              required
                              type="date"
                              className="erp-input"
                              value={item.due_date || ""}
                              onChange={(e) => {
                                itemUpdate(index, { due_date: e.target.value });
                                setFormErrors({
                                  ...formErrors,
                                  deliveryDate: "",
                                });
                              }}
                            />
                          </label>
                          <div className="erp-order-item-process">
                            {isWhole(item.processes) ? (
                              <div className="text-xs rounded-lg bg-violet-50 text-violet-800 p-2">
                                整件交给供应商，保存后从“办理零件”下单、发出和登记回厂，无需排工序。
                              </div>
                            ) : (
                              <>
                                <span className="erp-label">工序流程</span>
                                <ProcessCell
                                  autoDelivery
                                  processes={
                                    (item.processes || []).filter(
                                      (p) => p.name.trim() === "送货",
                                    ).length > 1
                                      ? item.processes!
                                      : withDelivery(item.processes)
                                  }
                                  onUpdate={(processes) =>
                                    itemUpdate(index, { processes })
                                  }
                                  hideCostFields={hideCostFields}
                                  routeOnly={!!item.id}
                                  onManageProcessed={
                                    item.id && !isSaving
                                      ? () => {
                                          if (guard.hasChanges()) {
                                            setFormErrors({
                                              items:
                                                "工艺变更会单独保存，请先保存当前订单修改，再打开已加工工序。",
                                            });
                                            return;
                                          }
                                          routeSaved.current = false;
                                          setRouteItem(index);
                                        }
                                      : undefined
                                  }
                                />
                              </>
                            )}
                          </div>
                          {!hidePriceFields && (
                            <>
                              <label className="erp-label erp-order-item-price">
                                零件单价
                                <input
                                  aria-label={"零件" + (index + 1) + "单价"}
                                  type="number"
                                  min="0"
                                  max="99999999.99"
                                  step="0.01"
                                  required
                                  className="erp-input"
                                  value={item.unit_price ?? 0}
                                  onChange={(e) =>
                                    itemUpdate(index, {
                                      unit_price: Number(e.target.value),
                                    })
                                  }
                                />
                              </label>
                              <label className="erp-label erp-order-item-total">
                                零件总额
                                <input
                                  aria-label={"零件" + (index + 1) + "总额"}
                                  readOnly
                                  className="erp-input bg-slate-50"
                                  value={formatAmount(
                                    amounts.itemTotals[index],
                                  )}
                                />
                              </label>
                            </>
                          )}
                          {!hideCostFields && (
                            <div className="erp-order-item-material">
                              <div className="erp-order-material-heading">
                                <label
                                  className="erp-label"
                                  htmlFor={"order-item-material-" + index}
                                >
                                  材料来源
                                </label>
                                <label className="erp-order-tax">
                                  <input
                                    type="checkbox"
                                    checked={item.tax_inclusive || false}
                                    onChange={(e) =>
                                      itemUpdate(index, {
                                        tax_inclusive: e.target.checked,
                                      })
                                    }
                                  />
                                  单价含税
                                </label>
                              </div>
                              <select
                                id={"order-item-material-" + index}
                                className="erp-input"
                                value={item.supply_mode || "self_purchased"}
                                onChange={(e) =>
                                  itemUpdate(index, {
                                    supply_mode: e.target
                                      .value as OrderItem["supply_mode"],
                                  })
                                }
                              >
                                <option value="self_purchased">自购材料</option>
                                <option value="customer_supplied">
                                  客户来料
                                </option>
                              </select>
                            </div>
                          )}
                        </div>
                        {!item.id && (
                          <DeliveryBatchEditor
                            plans={item.delivery_plan || []}
                            quantity={item.quantity}
                            production={
                              item.production_quantity || item.quantity
                            }
                            dueDate={item.due_date || ""}
                            startDate={item.start_date || newOrder.start_date}
                            disabled={isSaving}
                            onChange={(delivery_plan) =>
                              itemUpdate(index, { delivery_plan })
                            }
                          />
                        )}
                        {item.id &&
                          item.flow_tracking &&
                          !isWhole(item.processes) && (
                            <p className="text-xs text-blue-700">
                              已启用数量跟踪，工序数量和交货批次请在订单列表的“分批生产”维护；此处可编辑工序计划日期。
                            </p>
                          )}
                        {!isWhole(item.processes) && (
                          <OrderProcessDates
                            processes={item.processes || []}
                            itemIndex={index}
                            disabled={isSaving}
                            onUpdate={(processes) =>
                              itemUpdate(index, { processes })
                            }
                          />
                        )}
                        <details className="rounded-xl bg-slate-50/70 border border-slate-100">
                          <summary className="text-xs text-slate-500 p-3 cursor-pointer">
                            {newOrder.id
                              ? "报废、交货与补充信息"
                              : "零件备注与补充信息"}
                            {!hideCostFields ? " / 费用" : ""}
                          </summary>
                          <div className="p-3 pt-0 grid grid-cols-2 lg:grid-cols-4 gap-4">
                            <label className="erp-label">
                              零件下单日期（可独立设置）
                              <input
                                type="date"
                                className="erp-input"
                                value={
                                  item.start_date || newOrder.start_date || ""
                                }
                                onChange={(e) =>
                                  itemUpdate(index, {
                                    start_date: e.target.value,
                                  })
                                }
                              />
                            </label>
                            {newOrder.id && (
                              <>
                                <div className="erp-label">
                                  累计报废
                                  <p className="erp-input bg-slate-50">
                                    {item.scrap_quantity || 0}
                                  </p>
                                </div>
                                <div className="erp-label">
                                  累计已交货
                                  <p className="erp-input bg-slate-50">
                                    {item.delivered_quantity || 0}
                                  </p>
                                </div>
                                <div className="erp-label">
                                  订单数量完成日期
                                  <p className="erp-input bg-slate-50">
                                    {item.completion_date
                                      ? formatDate(item.completion_date)
                                      : "待报工"}
                                  </p>
                                </div>
                                <p className="col-span-2 lg:col-span-4 text-xs text-slate-500">
                                  以上信息由业务记录汇总；完工、报废、交货或异常请从订单的“办理零件”入口操作。
                                </p>
                              </>
                            )}
                            <label className="erp-label">
                              零件备注
                              <input
                                className="erp-input"
                                value={item.item_notes || ""}
                                onChange={(e) =>
                                  itemUpdate(index, {
                                    item_notes: e.target.value,
                                  })
                                }
                              />
                            </label>
                            {!hideCostFields && (
                              <>
                                {(
                                  [
                                    "tool_cost",
                                    "fixture_cost",
                                    "material_cost",
                                    "other_cost",
                                  ] as const
                                ).map((key, i) => (
                                  <label key={key} className="erp-label">
                                    {
                                      [
                                        "刀具费用",
                                        "工装费用",
                                        "材料费用",
                                        "其它费用",
                                      ][i]
                                    }
                                    <input
                                      type="number"
                                      min="0"
                                      step="0.01"
                                      className="erp-input"
                                      value={item[key] ?? 0}
                                      onChange={(e) =>
                                        itemUpdate(index, {
                                          [key]: Number(e.target.value),
                                        })
                                      }
                                    />
                                  </label>
                                ))}
                                <p className="col-span-2 text-xs text-slate-400">
                                  外协共计{" "}
                                  {formatAmount(
                                    (item.processes || []).reduce(
                                      (n, i) =>
                                        n + Number(i.outsourcing_fee || 0),
                                      0,
                                    ),
                                  )}{" "}
                                  ·{" "}
                                  {isWhole(item.processes)
                                    ? "实际费用在外协对账维护"
                                    : "在工序管理中维护"}
                                </p>
                              </>
                            )}
                          </div>
                        </details>
                      </details>
                    </section>
                  ),
              )}
            </div>
            <footer className="erp-order-dialog-footer border-t border-slate-100 flex justify-between items-center gap-3 bg-white">
              <p className="text-xs text-slate-400">
                {draft.message && (
                  <span role="status" className="block text-blue-600 mb-1">
                    {draft.message}
                  </span>
                )}
                {items.length} 项零件
                {!hidePriceFields && (
                  <span className="ml-3 text-slate-700 text-sm font-semibold">
                    订单总金额 {formatAmount(total)}
                  </span>
                )}
              </p>
              <div className="flex gap-2">
                <button
                  data-escape-close
                  type="button"
                  onClick={close}
                  disabled={isSaving}
                  className="erp-btn"
                >
                  取消
                </button>
                <button
                  type="submit"
                  disabled={isSaving}
                  className="erp-btn erp-primary"
                >
                  {isSaving ? "保存中…" : "保存订单"}
                </button>
              </div>
            </footer>
          </fieldset>
        </form>
      </div>
      {routeItem !== null && items[routeItem]?.id && (
        <ProcessTimelineModal
          itemId={items[routeItem].id!}
          partName={items[routeItem].part_name}
          orderNumber={newOrder.order_number}
          initialMode="route"
          onClose={() => {
            setRouteItem(null);
            // This dialog commits independently. Re-open from the refreshed list
            // rather than attaching a new revision to an old form.
            if (routeSaved.current) onClose();
          }}
          onChanged={async () => {
            routeSaved.current = true;
            p.onRouteSaved?.();
          }}
        />
      )}
    </div>
  );
};
export default OrderModal;
