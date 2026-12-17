import { businessToday } from "../../utils/businessDate";
import { useState, type ReactNode, type Ref } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import type { OrderItem } from "../../types";
import type { ProductionTask } from "../../types/productionWorkbench";
import type { WorkflowStep } from "../../utils/partWorkflow";
import DrawingButton from "../drawings/DrawingButton";
import { progress } from "./partProgress";
import "./part-progress.css";

export default function PartProgressRow({
  part,
  customerId,
  number,
  selected,
  onSelect,
  onOrder,
  onOpen,
  sourceRef,
  children,
  disabled,
}: {
  part: OrderItem | ProductionTask;
  customerId?: number;
  number?: number;
  selected?: boolean;
  onSelect?: (checked: boolean) => void;
  onOrder?: () => void;
  onOpen: (step?: WorkflowStep) => void;
  sourceRef?: Ref<HTMLDivElement>;
  children?: () => ReactNode;
  disabled?: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const summary = progress(part);
  const task = "item_id" in part;
  const id = task ? part.item_id : part.id;
  const { ordered, delivered, qualified, due, expected, full, step } = summary;
  const detail = summary.blocked || summary.detail;
  const percent = (n: number) =>
    Math.min(100, Math.round((100 * n) / Math.max(1, ordered))) + "%";
  const caption =
    step === "outsourcing"
      ? "办外协"
      : step === "delivery"
        ? "交货"
        : step === "completion"
          ? "确认合格"
          : step === "records"
            ? "看记录"
            : "办理";
  return (
    <div
      ref={sourceRef}
      data-workbench-source={sourceRef ? "true" : undefined}
      className="pp-line"
    >
      <div className="pp-row">
        <div className="pp-name">
          {onSelect && (
            <input
              type="checkbox"
              checked={selected}
              onChange={(e) => onSelect(e.target.checked)}
              aria-label={"选择" + part.part_name}
            />
          )}
          <button
            type="button"
            aria-expanded={children ? expanded : undefined}
            aria-label={(children ? "查看详情" : "办理零件") + part.part_name}
            onClick={() => (children ? setExpanded(!expanded) : onOpen())}
          >
            {children &&
              (expanded ? (
                <ChevronDown size={15} />
              ) : (
                <ChevronRight size={15} />
              ))}
            {number !== undefined && <small>{number}</small>}
            <span>
              <strong title={part.part_name}>{part.part_name}</strong>
              <small>
                {part.part_number || "无图号"}
                {task ? " · " + part.customer_name : ""}
              </small>
            </span>
          </button>
        </div>
        <div className="pp-origin">
          <span className={full ? "pp-tag violet" : "pp-tag slate"}>
            {full
              ? "全工序外协"
              : part.processes?.some(
                    (s) => s.name !== "送货" && s.is_outsourced,
                  )
                ? "部分外协"
                : "厂内"}
          </span>
          {task && (
            <button type="button" title={part.order_number} onClick={onOrder}>
              {part.order_number} ↗
            </button>
          )}
        </div>
        <div className="pp-stage">
          <button
            type="button"
            className={"pp-tag " + summary.tone}
            disabled={disabled}
            title={summary.label}
            onClick={() => onOpen(step)}
          >
            {summary.label}
          </button>
          <small title={detail}>{detail}</small>
        </div>
        <div
          className="pp-numbers"
          title={
            "订单 " +
            ordered +
            " 件，合格 " +
            qualified +
            " 件，已交 " +
            delivered +
            " 件"
          }
        >
          <span>
            订单 <b>{ordered}</b> · 合格 <b>{qualified}</b> · 已交{" "}
            <b>{delivered}</b>
          </span>
          <span className="pp-meter">
            <i style={{ width: percent(qualified) }} />
            <i style={{ width: percent(delivered) }} />
          </span>
        </div>
        <div className="pp-due">
          <span className={part.delivery_overdue ? "pp-late" : ""}>
            {part.delivery_overdue
              ? "逾期"
              : (task ? part.flow?.next_due_date : part.next_batch_due_date)
                ? "下批"
                : "交期"}{" "}
            {due || "未填"}
          </span>
          {expected && (
            <small className={expected < businessToday() ? "pp-late" : ""}>
              {expected < businessToday() ? "回厂逾期" : "回厂"} {expected}
            </small>
          )}
        </div>
        <div className="pp-actions">
          {id && (
            <DrawingButton
              itemId={id}
              partName={part.part_name}
              partNumber={part.part_number}
              customerId={customerId}
              count={part.drawing_count || (part.has_drawing ? 1 : 0)}
            />
          )}
          <button
            type="button"
            disabled={disabled || !id}
            className="erp-btn erp-primary"
            aria-label={caption + " · " + part.part_name}
            onClick={() => onOpen(step)}
          >
            {caption}
          </button>
        </div>
      </div>
      {expanded && children?.()}
    </div>
  );
}
