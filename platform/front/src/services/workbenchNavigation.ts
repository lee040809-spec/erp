export type WorkbenchView = 'ready' | 'surplus' | 'review' | 'dispatch' | 'quality' | 'legacy_outsource' | 'needs_order' | 'settlement' | 'settled' | 'unfinished' | 'week' | 'all' | 'unassigned' | 'today' | 'overdue' | 'blocked' | 'outsourced';

export interface WorkbenchState {
    view: WorkbenchView;
    search: string;
    query: string;
    page: number;
    size: number;
    density: 'comfortable' | 'compact';
    chartMode?: boolean;
    route?: "" | "full" | "workshop";
    overview?: boolean;
}

export interface WorkbenchOrderTarget {
    orderId: number;
    itemId: number;
    orderNumber: string;
    partName: string;
    sourceTab?: 'dashboard' | 'production_dashboard';
    state: WorkbenchState;
}

export const workbenchViewDescriptions: Record<WorkbenchView, string> = {
    unfinished: '只看仍未完成全部合格确认的投产任务，保留当前关键词。',
    week: '显示本周剩余日期内需要交货的零件或分批任务。',
    all: '按零件下单日期从新到旧排列；未填时沿用订单日期。点击“办理零件”在同一窗口完成生产与交货登记。',
    unassigned: '生产安排尚未填写负责人的零件。',
    today: '计划完工日期为今天的零件；未排计划时优先按未交完批次交期，其次按零件交期判断。',
    overdue: '尚未交完的最早批次交期，或未设批次时的零件交期，早于今天的任务。',
    blocked: '生产安排填写了受阻原因的零件。问题解决后，在任务上点击“解除”或清空受阻原因。',
    outsourced: '仅统计已实际发出、尚未回厂及返工在外的零件。待处理不合格件单列。',
    ready: '已确认合格且仍有可交数量。分批交货时请按批次办理。',
    surplus: '已达到订单合格数量，仍有余量待报工。超出部分确认合格后作为备用件。',
    review: '完成或交货状态与现有记录不完整匹配。请核对原单后办理，不自动补交或计产值。',
    dispatch: '供应商已接单，尚有未发出的工序数量。',
    quality: '回厂检验不合格，等待返工、让步接收或报废处理。',
    legacy_outsource: '工艺已标外协，未启用数量跟踪，且未找到有效下单或发出记录。请核实实物流转。',
    needs_order: '全工序外协或已启用数量跟踪的外协任务，尚无有效外协单或发出记录。',
    settlement: '已回厂，尚未完成对账入账的发出记录。',
    settled: '有已完成对账入账记录的零件，可在办理零件的外协页查看各笔记录。'
};
