import { ChangeEvent, FormEvent, useEffect, useState } from "react";
import { api, ApiError, BranchTheme, FieldErrors, ThemeInput } from "../api";
import { useAuth } from "../auth/AuthContext";
import { useLayout } from "../layout/AppLayout";
import { contrast, DEFAULT_THEME, mix } from "../theme";

type Row = { kode: string; nama: string; theme: BranchTheme | null };

const MAX_LOGO_BYTES = 200 * 1024;
const LOGO_TYPES = ["image/png", "image/jpeg", "image/webp"];

type ColorKey = "primaryColor" | "accentColor" | "sidebarBg" | "sidebarText";
const COLORS: { key: ColorKey; label: string; hint: string }[] = [
  { key: "primaryColor", label: "Warna utama", hint: "Tombol, link, dan kotak isian yang aktif" },
  { key: "accentColor", label: "Warna aksen", hint: "Menu yang sedang dibuka dan judul bagian" },
  { key: "sidebarBg", label: "Latar sidebar", hint: "Latar menu di sebelah kiri" },
  { key: "sidebarText", label: "Teks sidebar", hint: "Tulisan menu di sebelah kiri" },
];

/** The same readability rules as the API (backend/internal/theme/validate.go). */
function checkColors(t: ThemeInput): FieldErrors {
  const errs: FieldErrors = {};
  if (contrast(t.primaryColor, "#ffffff") < 4.5) errs.primaryColor = "Terlalu terang: teks putih di tombol sulit dibaca. Pilih warna lebih gelap.";
  if (contrast(t.accentColor, "#ffffff") < 4) errs.accentColor = "Terlalu terang: teks putih di menu aktif sulit dibaca. Pilih warna lebih gelap.";
  else if (contrast(t.accentColor, t.sidebarBg) < 3) errs.accentColor = "Terlalu mirip dengan latar sidebar.";
  if (contrast(t.sidebarText, t.sidebarBg) < 4.5) errs.sidebarText = "Terlalu mirip dengan latar sidebar: menu sulit dibaca.";
  return errs;
}

function toInput(t: BranchTheme | null): ThemeInput {
  if (!t) return { ...DEFAULT_THEME };
  const { displayName, primaryColor, accentColor, sidebarBg, sidebarText, logo } = t;
  return { displayName, primaryColor, accentColor, sidebarBg, sidebarText, logo };
}

/** Setting > Tampilan: the Owner sets the look of each of their branches. */
export default function TampilanPage() {
  const { token, logout } = useAuth();
  const { refreshTheme } = useLayout();
  const [rows, setRows] = useState<Row[] | null>(null);
  const [kode, setKode] = useState("");
  const [form, setForm] = useState<ThemeInput>({ ...DEFAULT_THEME });
  const [errors, setErrors] = useState<FieldErrors>({});
  const [loadError, setLoadError] = useState("");
  const [formError, setFormError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const expired = () => logout("Your session has expired. Please log in again.");

  useEffect(() => {
    if (!token) return;
    api
      .branchThemes(token)
      .then((res) => {
        setRows(res.branches);
        if (res.branches.length > 0) {
          setKode(res.branches[0].kode);
          setForm(toInput(res.branches[0].theme));
        }
      })
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) expired();
        else setLoadError(err instanceof Error ? err.message : "Failed to load");
      });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const row = rows?.find((r) => r.kode === kode) ?? null;

  const pickBranch = (k: string) => {
    setKode(k);
    setForm(toInput(rows?.find((r) => r.kode === k)?.theme ?? null));
    setErrors({});
    setFormError("");
    setNotice("");
  };

  const set = <K extends keyof ThemeInput>(key: K, value: ThemeInput[K]) => {
    setForm((f) => ({ ...f, [key]: value }));
    setErrors(({ [key]: _, ...rest }) => rest);
    setNotice("");
  };

  const pickLogo = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    if (!LOGO_TYPES.includes(file.type)) {
      setErrors((x) => ({ ...x, logo: "Logo harus berupa gambar PNG, JPG atau WebP." }));
      return;
    }
    if (file.size > MAX_LOGO_BYTES) {
      setErrors((x) => ({ ...x, logo: "Logo maksimal 200 KB." }));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => set("logo", String(reader.result));
    reader.readAsDataURL(file);
  };

  const live = checkColors(form);
  const shown: FieldErrors = { ...live, ...errors };

  const replaceRow = (theme: BranchTheme | null) =>
    setRows((list) => (list ?? []).map((r) => (r.kode === kode ? { ...r, theme } : r)));

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!token || !row) return;
    setFormError("");
    if (Object.keys(live).length) return;
    setBusy(true);
    try {
      const saved = await api.saveBranchTheme(token, kode, { ...form, displayName: form.displayName.trim() });
      replaceRow(saved);
      setForm(toInput(saved));
      setNotice(`Tampilan ${row.nama || kode} disimpan.`);
      await refreshTheme();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) expired();
      else if (err instanceof ApiError && Object.keys(err.fieldErrors).length) setErrors(err.fieldErrors);
      else setFormError(err instanceof Error ? err.message : "Failed to save");
    } finally {
      setBusy(false);
    }
  }

  async function reset() {
    if (!token || !row) return;
    if (!window.confirm(`Kembalikan tampilan ${row.nama || kode} ke bawaan aplikasi?`)) return;
    setFormError("");
    setBusy(true);
    try {
      await api.resetBranchTheme(token, kode);
      replaceRow(null);
      setForm({ ...DEFAULT_THEME });
      setErrors({});
      setNotice(`Tampilan ${row.nama || kode} kembali ke bawaan.`);
      await refreshTheme();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) expired();
      else setFormError(err instanceof Error ? err.message : "Failed to reset");
    } finally {
      setBusy(false);
    }
  }

  if (loadError)
    return (
      <section className="panel">
        <h1>Tampilan</h1>
        <p className="alert error" role="alert">
          {loadError}
        </p>
      </section>
    );
  if (!rows)
    return (
      <section className="panel">
        <h1>Tampilan</h1>
        <p className="muted">Loading…</p>
      </section>
    );
  if (rows.length === 0)
    return (
      <section className="panel">
        <h1>Tampilan</h1>
        <p className="muted">Anda belum terhubung ke cabang mana pun.</p>
      </section>
    );

  const brandName = form.displayName.trim() || row?.nama || kode;

  return (
    <section className="panel">
      <div className="page-head">
        <h1>Tampilan</h1>
      </div>
      <p className="muted">
        Atur warna, logo, dan nama klinik. Tampilan ini dipakai semua pengguna yang klinik default-nya cabang ini. Warna utama dan aksen
        hanya berlaku di mode terang; warna sidebar berlaku di mode terang dan gelap.
      </p>
      {notice && (
        <p className="alert success" role="status">
          {notice}
        </p>
      )}

      <form onSubmit={save} noValidate>
        {rows.length > 1 && (
          <div className="field">
            <label htmlFor="theme-branch">Cabang</label>
            <select id="theme-branch" className="select" value={kode} onChange={(e) => pickBranch(e.target.value)}>
              {rows.map((r) => (
                <option key={r.kode} value={r.kode}>
                  {r.kode} – {r.nama}
                  {r.theme ? "" : " (bawaan)"}
                </option>
              ))}
            </select>
          </div>
        )}

        <fieldset className="form-section">
          <legend>Identitas</legend>
          <div className="field">
            <label htmlFor="theme-name">Nama tampilan</label>
            <input
              id="theme-name"
              value={form.displayName}
              maxLength={50}
              placeholder={row?.nama || kode}
              aria-invalid={shown.displayName ? "true" : undefined}
              aria-describedby="theme-name-hint"
              onChange={(e) => set("displayName", e.target.value)}
            />
            <span id="theme-name-hint" className={shown.displayName ? "field-error" : "field-hint"}>
              {shown.displayName ?? "Tampil di bawah tulisan RME di sidebar. Kosongkan untuk memakai nama cabang."}
            </span>
          </div>
          <div className="field">
            <span id="theme-logo-label">Logo</span>
            <div className="theme-logo-row">
              {form.logo && <img src={form.logo} alt="Logo klinik" />}
              <label className="btn-small">
                {form.logo ? "Ganti logo" : "Pilih logo"}
                <input type="file" accept={LOGO_TYPES.join(",")} hidden aria-labelledby="theme-logo-label" onChange={pickLogo} />
              </label>
              {form.logo && (
                <button type="button" className="btn-small" onClick={() => set("logo", "")}>
                  Hapus logo
                </button>
              )}
            </div>
            <span className={shown.logo ? "field-error" : "field-hint"}>{shown.logo ?? "PNG, JPG atau WebP, maksimal 200 KB."}</span>
          </div>
        </fieldset>

        <fieldset className="form-section">
          <legend>Warna</legend>
          <div className="theme-colors">
            {COLORS.map((c) => (
              <div key={c.key} className="field color-field">
                <label htmlFor={`theme-${c.key}`}>{c.label}</label>
                <div className="color-row">
                  <input
                    id={`theme-${c.key}`}
                    type="color"
                    value={form[c.key]}
                    aria-invalid={shown[c.key] ? "true" : undefined}
                    aria-describedby={`theme-${c.key}-hint`}
                    onChange={(e) => set(c.key, e.target.value)}
                  />
                  <code>{form[c.key]}</code>
                </div>
                <span id={`theme-${c.key}-hint`} className={shown[c.key] ? "field-error" : "field-hint"}>
                  {shown[c.key] ?? c.hint}
                </span>
              </div>
            ))}
          </div>
        </fieldset>

        <fieldset className="form-section">
          <legend>Pratinjau</legend>
          <div className="theme-preview" aria-hidden="true">
            <div className="theme-preview-side" style={{ background: form.sidebarBg, color: form.sidebarText }}>
              <div className="theme-preview-brand">
                {form.logo && <img src={form.logo} alt="" />}
                <span>
                  RME
                  <small style={{ color: form.accentColor }}>{brandName}</small>
                </span>
              </div>
              <span className="theme-preview-item" style={{ background: form.accentColor, color: "#fff" }}>
                Menu aktif
              </span>
              <span className="theme-preview-item" style={{ background: mix(form.sidebarBg, form.sidebarText, 0.1) }}>
                Menu disorot
              </span>
              <span className="theme-preview-item">Menu lain</span>
            </div>
            <div className="theme-preview-main">
              <strong style={{ color: form.accentColor }}>JUDUL BAGIAN</strong>
              <span className="fake-btn" style={{ background: form.primaryColor }}>
                Tombol
              </span>
              <span style={{ color: form.primaryColor, textDecoration: "underline" }}>Link</span>
            </div>
          </div>
        </fieldset>

        {formError && (
          <p className="alert error" role="alert">
            {formError}
          </p>
        )}
        {row?.theme && (
          <p className="muted">
            Terakhir diubah {new Date(row.theme.updatedAt).toLocaleString("id-ID")} oleh {row.theme.updatedBy || "-"}.
          </p>
        )}
        <div className="modal-foot">
          {row?.theme && (
            <button type="button" className="btn-small" onClick={reset} disabled={busy}>
              Kembalikan ke bawaan
            </button>
          )}
          <button type="submit" className="btn-small btn-primary" disabled={busy || Object.keys(live).length > 0}>
            {busy ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </section>
  );
}
