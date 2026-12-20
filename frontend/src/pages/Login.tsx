import { useState, type FormEvent } from "react";
import { ApiError, errorMessage } from "../api/client";
import { Strata } from "../components/CoverArt";
import { Spinner } from "../components/Icons";
import { button, textInput } from "../components/ui";
import { useAuth } from "../context/AuthContext";
import { useDocumentTitle } from "../lib/useDocumentTitle";

export function LoginPage() {
  const { login } = useAuth();
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useDocumentTitle("Log in");

  async function onSubmit(event: FormEvent) {
    event.preventDefault();
    if (submitting || password === "") return;
    setSubmitting(true);
    setError(null);
    try {
      await login(password); // on success the app replaces this page
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 401 ? "Wrong password. Try again." : errorMessage(err),
      );
      setSubmitting(false);
    }
  }

  return (
    <main className="grid min-h-dvh place-items-center pt-[var(--safe-top)] pr-[max(1.5rem,var(--safe-right))] pb-[20dvh] pl-[max(1.5rem,var(--safe-left))]">
      <form onSubmit={onSubmit} className="w-full max-w-xs" noValidate>
        <div className="mb-8 flex items-center gap-3.5">
          <Strata seed="cave" className="size-12 rounded-md" />
          <h1 className="text-4xl font-bold tracking-tight font-stretch-condensed">Cave</h1>
        </div>

        {/* Lets password managers file the single password under a name. */}
        <input
          type="text"
          name="username"
          autoComplete="username"
          value="cave"
          readOnly
          hidden
          tabIndex={-1}
          aria-hidden="true"
        />

        <label htmlFor="password" className="mb-1.5 block text-sm font-medium text-muted">
          Password
        </label>
        <input
          id="password"
          name="password"
          type="password"
          autoComplete="current-password"
          autoFocus
          required
          value={password}
          onChange={(event) => {
            setPassword(event.currentTarget.value);
            setError(null);
          }}
          aria-invalid={error !== null}
          aria-describedby={error ? "login-error" : undefined}
          className={`${textInput} ${error ? "border-danger focus:border-danger" : ""}`}
        />
        {error && (
          <p id="login-error" role="alert" className="mt-2 text-sm text-danger">
            {error}
          </p>
        )}

        <button type="submit" disabled={submitting || password === ""} className={`${button.primary} mt-5 w-full`}>
          {submitting && <Spinner size={18} />}
          Log in
        </button>
      </form>
    </main>
  );
}
