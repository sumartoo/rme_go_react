import { useCallback, useRef, useState } from "react";
import { CalendarDays } from "lucide-react";
import { api, ApiError, LoginLog, LoginLogQuery } from "../api";
import { useAuth } from "../auth/AuthContext";
import DataTable, { Column, RemoteQuery } from "../components/DataTable";
import { addDays, fmtDate, today } from "../components/dates";

const EXPORT_LIMIT = 5000;

const columns: Column<LoginLog>[] = [
  { key: "id", header: "ID", value: (r) => String(r.id), sortable: false },
  { key: "loginAt", header: "Waktu Login", value: (r) => `${fmtDate(r.loginAt)} ${r.loginAt.slice(11)}` },
  { key: "userId", header: "User ID", value: (r) => r.userId, sortable: false },
  { key: "email", header: "Email", value: (r) => r.email || "(akun sudah dihapus)" },
  { key: "ipAddress", header: "IP Address", value: (r) => r.ipAddress || "-" },
  { key: "browser", header: "Browser", value: (r) => r.browser || "-" },
  {
    key: "userAgent",
    header: "User Agent",
    value: (r) => r.userAgent || "-",
    render: (r) => (
      <span className="dt-clip" title={r.userAgent || undefined}>
        {r.userAgent || "-"}
      </span>
    ),
    sortable: false,
  },
];

/** Audit Trail > Riwayat Login: the successful logins in the period, newest first. */
export default function RiwayatLoginPage() {
  const { token, logout } = useAuth();
  const [from, setFrom] = useState(() => addDays(today(), -29));
  const [to, setTo] = useState(today);
  const [page, setPage] = useState<{ rows: LoginLog[]; total: number; unfilteredTotal: number } | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");
  const seq = useRef(0);

  const params = (q: RemoteQuery, size = q.pageSize, pageNo = q.page): LoginLogQuery => ({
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
      api
        .loginLogs(token, params(q))
        .then((res) => mine === seq.current && setPage(res))
        .catch((err) => {
          if (mine !== seq.current) return;
          if (err instanceof ApiError && err.status === 401) logout("Your session has expired. Please log in again.");
          else setError(err instanceof ApiError ? Object.values(err.fieldErrors)[0] ?? err.message : "Gagal memuat riwayat login");
        })
        .finally(() => mine === seq.current && setLoading(false));
    },
    [token, from, to], // eslint-disable-line react-hooks/exhaustive-deps
  );

  const fetchAll = async (q: RemoteQuery): Promise<LoginLog[]> => {
    if (!token) return [];
    const res = await api.loginLogs(token, params(q, EXPORT_LIMIT, 1));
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
        <h1>Riwayat Login</h1>
        <div className="head-tools">
          <label className="date-range" title="Tanggal login">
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
        title={`Riwayat Login ${from}${to !== from ? " - " + to : ""}`}
        columns={columns}
        rows={page?.rows ?? []}
        rowKey={(r) => r.id}
        initialSort={{ key: "loginAt", dir: "desc" }}
        remote={{ total: page?.total ?? 0, unfilteredTotal: page?.unfilteredTotal ?? 0, loading: loading || (!page && !error), onQuery: fetchPage, fetchAll }}
      />
    </section>
  );
}
