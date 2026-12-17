import type { WorkflowStep } from "../../utils/partWorkflow";
const main: [WorkflowStep, string][] = [
  ["process", "1 安排与加工"],
  ["completion", "2 确认合格"],
  ["delivery", "3 登记交货"],
];
const more: [WorkflowStep, string][] = [
  ["batches", "分批计划"],
  ["outsourcing", "外协"],
  ["records", "报废 / 异常 / 记录"],
];
export default function WorkflowTabs({
  step,
  busy,
  navigate,
  whole = false,
}: {
  whole?: boolean;
  step: WorkflowStep;
  busy: boolean;
  navigate: (step: WorkflowStep) => void;
}) {
  const render = ([key, label]: [WorkflowStep, string]) => (
    <button
      key={key}
      type="button"
      aria-current={step === key ? "step" : undefined}
      disabled={busy}
      className={`erp-btn ${step === key ? "erp-primary" : ""}`}
      onClick={() => navigate(key)}
    >
      {label}
    </button>
  );
  const secondary = whole
    ? more.filter(([key]) => key !== "outsourcing")
    : more;
  return (
    <nav
      aria-label="零件操作流程"
      className={whole ? "erp-workflow-tabs pp-whole" : "erp-workflow-tabs"}
    >
      {whole ? (
        <>
          {render(["outsourcing", "1 外协下单与回厂"])}
          {main.slice(1).map(render)}
        </>
      ) : (
        main.map(render)
      )}
      <details
        open={secondary.some(([key]) => key === step)}
        className="flex-1"
      >
        <summary className="erp-btn cursor-pointer w-fit">更多业务</summary>
        <div className="flex flex-wrap gap-2 mt-2">{secondary.map(render)}</div>
      </details>
    </nav>
  );
}
