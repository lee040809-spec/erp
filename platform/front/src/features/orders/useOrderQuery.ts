import { useRef, useState } from "react";
import { fetchOrdersApi } from "../../services/api";
import type { OrderFilters } from "../../services/orderService";
import type { Order } from "../../types";

export function useOrderQuery(
  setOrders: (orders: Order[]) => void,
  setOrderTotal: (n: number) => void,
) {
  const [listError, setListError] = useState("");
  const version = useRef(0);
  const invalidateOrderQuery = () => {
    ++version.current;
    setListError("");
  };
  const fetchOrdersWithFilters = async (
    filters: OrderFilters,
    page?: number,
    pageSize?: number,
    dateType?: string,
  ) => {
    const request = ++version.current;
    setListError("");
    try {
      const result = await fetchOrdersApi(
        dateType,
        page,
        pageSize,
        filters.status,
        filters,
      );
      if (request === version.current) {
        setOrders(result.data);
        setOrderTotal(result.total);
      }
    } catch (e) {
      if (request !== version.current) return;
      setListError(e instanceof Error ? e.message : "读取订单失败");
      throw e;
    }
  };
  return { listError, invalidateOrderQuery, fetchOrdersWithFilters };
}
