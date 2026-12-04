import { useCallback, useRef, useState } from "react";
import { CalendarDays } from "lucide-react";
import { ApiError, AuditLogQuery } from "../api";
import { useAuth } from "../auth/AuthContext";
import DataTable, { Column, RemoteQuery } from "./DataTable";
import { addDays, today } from "./dates";

const EXPORT_LIMIT = 5000;

interface LogPage<T> {
  rows: T[];
  total: number;
  unfilteredTotal: number;
}

interface Props<T> {
  title: string;
  columns: Column<T>[];
  /** Key of the time column; the table starts with the newest first. */
  timeKey: string;
  load: (token: string, params: AuditLogQuery) => Promise<LogPage<T>>;
}

/** A read-only Audit Trail page: a date range (default the last 30 days) and a server-side table. */
export default function AuditLog<T extends { id: number }>({ title, columns, timeKey, load }: Props<T>) {
  const { token, logout } = useAuth();
  const [from, setFrom] = useState(() => addDays(today(), -29));
  const [to, setTo] = useState(today);
  const [page, setPage] = useState<LogPage<T> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const seq = useRef(0);

  const params = (q: RemoteQuery, size = q.pageSize, pageNo = q.page): AuditLogQuery => ({
    from,
    to,
    page: pageNo,
    size,
    q: q.search,
    sort: q.sort?.key,
    dir: q.sort?.dir,
  });

  const fetchPage = useCallback(
    (q: RemoteQuery) => {
      if (!token) return;
      const mine = ++seq.current;
      setLoading(true);
      setError("");
      setInfo("");
      load(token, params(q))
        .then((res) => mine === seq.current && setPage(res))
        .catch((err) => {
          if (mine !== seq.current) return;
          if (err instanceof ApiError && err.status === 401) logout("Your session has expired. Please log in again.");
          else setError(err instanceof ApiError ? Object.values(err.fieldErrors)[0] ?? err.message : `Gagal memuat ${title}`);
        })
        .finally(() => mine === seq.current && setLoading(false));
    },
    [token, from, to], // eslint-disable-line react-hooks/exhaustive-deps
  );

  const fetchAll = async (q: RemoteQuery): Promise<T[]> => {
    if (!token) return [];
    const res = await load(token, params(q, EXPORT_LIMIT, 1));
    if (res.total > EXPORT_LIMIT) {
      setInfo(
        `Export berisi ${EXPORT_LIMIT.toLocaleString("id-ID")} dari ${res.total.toLocaleString("id-ID")} baris. Persempit periode untuk sisanya.`,
      );
    }
    return res.rows;
  };

  return (
    <section className="panel">
      <div className="page-head">
        <h1>{title}</h1>
        <div className="head-tools">
          <label className="date-range" title="Periode">
            <CalendarDays aria-hidden="true" />
            <input type="date" aria-label="Dari tanggal" required value={from} max={to} onChange={(e) => e.target.value && setFrom(e.target.value)} />
            <span aria-hidden="true">–</span>
            <input type="date" aria-label="Sampai tanggal" required value={to} min={from} onChange={(e) => e.target.value && setTo(e.target.value)} />
          </label>
        </div>
      </div>
      {error && (
        <p className="alert error" role="alert">
          {error}
        </p>
      )}
      {info && (
        <p className="alert info" role="status">
          {info}
        </p>
      )}
      <DataTable
        key={`${from}|${to}`} // a new period starts again from page 1
        title={`${title} ${from}${to !== from ? " - " + to : ""}`}
        columns={columns}
        rows={page?.rows ?? []}
        rowKey={(r) => r.id}
        initialSort={{ key: timeKey, dir: "desc" }}
        remote={{ total: page?.total ?? 0, unfilteredTotal: page?.unfilteredTotal ?? 0, loading: loading || (!page && !error), onQuery: fetchPage, fetchAll }}
      />
    </section>
  );
}
