import { FormEvent, useEffect, useState } from "react";
import { api, ApiError, BranchContact, BranchProfile, FieldErrors } from "../api";
import { useAuth } from "../auth/AuthContext";

type Key = keyof BranchContact;

const FIELDS: { key: Key; label: string; max: number; type?: string; hint?: string; multiline?: boolean }[] = [
  { key: "alamat", label: "Alamat", max: 200, multiline: true, hint: "Dicetak di nota." },
  { key: "telp", label: "No HP", max: 200, type: "tel", hint: "Dicetak di nota. Boleh lebih dari satu, pisahkan dengan /" },
  { key: "noWa", label: "No WA", max: 20, type: "tel", hint: "Satu nomor WhatsApp, contoh: 081234567890" },
  { key: "contactPerson", label: "Contact Person", max: 100 },
  { key: "email", label: "Email", max: 254, type: "email" },
  { key: "website", label: "Website", max: 200, type: "url", hint: "Contoh: www.klinik.com" },
];

const pick = (p: BranchProfile): BranchContact => ({
  alamat: p.alamat,
  telp: p.telp,
  noWa: p.noWa,
  contactPerson: p.contactPerson,
  email: p.email,
  website: p.website,
});

/** Setting > Profil Klinik: the Owner sets the contact of each of their branches. */
export default function ProfilKlinikPage() {
  const { token, logout } = useAuth();
  const [rows, setRows] = useState<BranchProfile[] | null>(null);
  const [kode, setKode] = useState("");
  const [form, setForm] = useState<BranchContact | null>(null);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [loadError, setLoadError] = useState("");
  const [formError, setFormError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const expired = () => logout("Your session has expired. Please log in again.");

  useEffect(() => {
    if (!token) return;
    api
      .branchProfiles(token)
      .then((res) => {
        setRows(res.branches);
        if (res.branches.length > 0) {
          setKode(res.branches[0].kode);
          setForm(pick(res.branches[0]));
        }
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) expired();
        else setLoadError(err instanceof Error ? err.message : "Failed to load");
      });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const row = rows?.find((r) => r.kode === kode) ?? null;

  const pickBranch = (k: string) => {
    const r = rows?.find((x) => x.kode === k);
    if (!r) return;
    setKode(k);
    setForm(pick(r));
    setErrors({});
    setFormError("");
    setNotice("");
  };

  const set = (key: Key, value: string) => {
    setForm((f) => (f ? { ...f, [key]: value } : f));
    setErrors(({ [key]: _, ...rest }) => rest);
    setNotice("");
  };

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!token || !form || !row) return;
    setBusy(true);
    setFormError("");
    try {
      const saved = await api.saveBranchProfile(token, kode, form);
      setRows((list) => (list ?? []).map((r) => (r.kode === kode ? saved : r)));
      setForm(pick(saved));
      setNotice(`Profil ${saved.nama || kode} disimpan.`);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) expired();
      else if (err instanceof ApiError && Object.keys(err.fieldErrors).length) setErrors(err.fieldErrors);
      else setFormError(err instanceof Error ? err.message : "Failed to save");
    } finally {
      setBusy(false);
    }
  }

  let content;
  if (loadError)
    content = (
      <p className="alert error" role="alert">
        {loadError}
      </p>
    );
  else if (!rows) content = <p className="muted">Loading…</p>;
  else if (rows.length === 0 || !form || !row) content = <p className="muted">Anda belum terhubung ke cabang mana pun.</p>;
  else
    content = (
      <form onSubmit={save} noValidate>
        {notice && (
          <p className="alert success" role="status">
            {notice}
          </p>
        )}
        {rows.length > 1 && (
          <div className="field">
            <label htmlFor="profil-branch">Cabang</label>
            <select id="profil-branch" className="select" value={kode} onChange={(e) => pickBranch(e.target.value)}>
              {rows.map((r) => (
                <option key={r.kode} value={r.kode}>
                  {r.kode} – {r.nama}
                </option>
              ))}
            </select>
          </div>
        )}

        <fieldset className="form-section">
          <legend>
            {row.nama || row.kode} · {row.jenisKlinik}
          </legend>
          <div className="form-grid">
            {FIELDS.map((f) => {
              const id = `profil-${f.key}`;
              const common = {
                id,
                value: form[f.key],
                maxLength: f.max,
                autoComplete: "off",
                "aria-invalid": errors[f.key] ? ("true" as const) : undefined,
                "aria-describedby": errors[f.key] || f.hint ? `${id}-hint` : undefined,
              };
              return (
                <div key={f.key} className={f.multiline ? "field wide" : "field"}>
                  <label htmlFor={id}>{f.label}</label>
                  {f.multiline ? (
                    <textarea rows={3} {...common} onChange={(e) => set(f.key, e.target.value)} />
                  ) : (
                    <input type={f.type ?? "text"} {...common} onChange={(e) => set(f.key, e.target.value)} />
                  )}
                  {(errors[f.key] || f.hint) && (
                    <span id={`${id}-hint`} className={errors[f.key] ? "field-error" : "field-hint"}>
                      {errors[f.key] ?? f.hint}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
        </fieldset>

        {formError && (
          <p className="alert error" role="alert">
            {formError}
          </p>
        )}
        <div className="modal-foot">
          <button type="submit" className="btn-small btn-primary" disabled={busy}>
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    );

  return (
    <section className="panel">
      <div className="page-head">
        <h1>Profil Klinik</h1>
      </div>
      <p className="muted">Kontak klinik untuk pasien. Kode, nama, dan jenis klinik diatur oleh pengelola aplikasi.</p>
      {content}
    </section>
  );
}
