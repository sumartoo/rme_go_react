import { FormEvent, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { api, ApiError, FieldErrors, JENIS_KLINIK, JenisKlinik } from "../api";
import { Field } from "../components";

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const BRANCH_CODE_RE = /^[A-Z0-9_-]+$/;

function validate(
  email: string,
  password: string,
  confirmPassword: string,
  branchCode: string,
  branchName: string,
  jenisKlinik: string,
): FieldErrors {
  const errors: FieldErrors = {};
  const code = branchCode.trim().toUpperCase();
  if (!code) errors.branchCode = "Kode Klinik is required";
  else if (!BRANCH_CODE_RE.test(code)) errors.branchCode = "Use only letters, numbers, - and _";
  else if (code.length > 3) errors.branchCode = "Kode Klinik must be at most 3 characters";
  const name = branchName.trim();
  if (!name) errors.branchName = "Nama Klinik is required";
  else if ([...name].length > 50) errors.branchName = "Nama Klinik must be at most 50 characters";
  if (!jenisKlinik) errors.jenisKlinik = "Jenis Klinik is required";
  if (!email.trim()) errors.email = "Email is required";
  else if (!EMAIL_RE.test(email.trim())) errors.email = "Email is not valid";
  if (!password) errors.password = "Password is required";
  else if (password.length < 8) errors.password = "Password must be at least 8 characters";
  else if (password.length > 72) errors.password = "Password must be at most 72 characters";
  if (!confirmPassword) errors.confirmPassword = "Please confirm your password";
  else if (confirmPassword !== password) errors.confirmPassword = "Passwords do not match";
  return errors;
}

export default function Register() {
  const navigate = useNavigate();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [branchCode, setBranchCode] = useState("");
  const [branchName, setBranchName] = useState("");
  const [jenisKlinik, setJenisKlinik] = useState<JenisKlinik | "">("");
  const [errors, setErrors] = useState<FieldErrors>({});
  const [formError, setFormError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError("");
    const clientErrors = validate(email, password, confirmPassword, branchCode, branchName, jenisKlinik);
    setErrors(clientErrors);
    if (Object.keys(clientErrors).length > 0) return;

    setSubmitting(true);
    try {
      await api.register({
        email: email.trim(),
        password,
        confirmPassword,
        branchCode: branchCode.trim().toUpperCase(),
        branchName: branchName.trim(),
        jenisKlinik,
      });
      navigate("/login", { replace: true, state: { registered: email.trim() } });
    } catch (err) {
      if (err instanceof ApiError && Object.keys(err.fieldErrors).length > 0) setErrors(err.fieldErrors);
      else setFormError(err instanceof Error ? err.message : "Registration failed");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="card">
      <h1>Create account</h1>
      <form onSubmit={onSubmit} noValidate>
        <Field
          label="Kode Klinik"
          type="text"
          value={branchCode}
          onChange={(v) => setBranchCode(v.toUpperCase())}
          error={errors.branchCode}
          autoComplete="off"
          maxLength={3}
          hint="Maksimal 3 karakter (huruf, angka, - atau _), contoh: KMX"
        />
        <Field label="Nama Klinik" type="text" value={branchName} onChange={setBranchName} error={errors.branchName} autoComplete="organization" />
        <div className="field">
          <label htmlFor="register-jenis-klinik">Jenis Klinik</label>
          <select
            id="register-jenis-klinik"
            className="select"
            value={jenisKlinik}
            aria-invalid={!!errors.jenisKlinik}
            aria-describedby={errors.jenisKlinik ? "register-jenis-klinik-error" : undefined}
            onChange={(e) => setJenisKlinik(e.target.value as JenisKlinik | "")}
          >
            <option value="">Pilih jenis klinik</option>
            {JENIS_KLINIK.map((j) => (
              <option key={j} value={j}>
                {j}
              </option>
            ))}
          </select>
          {errors.jenisKlinik && (
            <span id="register-jenis-klinik-error" className="field-error">
              {errors.jenisKlinik}
            </span>
          )}
        </div>
        <Field label="Email" type="email" value={email} onChange={setEmail} error={errors.email} autoComplete="email" />
        <Field label="Password" type="password" value={password} onChange={setPassword} error={errors.password} autoComplete="new-password" />
        <Field
          label="Confirm password"
          type="password"
          value={confirmPassword}
          onChange={setConfirmPassword}
          error={errors.confirmPassword}
          autoComplete="new-password"
        />
        {formError && <p className="alert error">{formError}</p>}
        <button type="submit" disabled={submitting}>
          {submitting ? "Creating account…" : "Register"}
        </button>
      </form>
      <p className="muted">
        Already have an account? <Link to="/login">Log in</Link>
      </p>
    </main>
  );
}
