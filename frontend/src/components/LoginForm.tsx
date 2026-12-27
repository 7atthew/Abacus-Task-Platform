"use client";

import { useState } from "react";
import { User } from "@/types";
import { api, errorMessage } from "@/lib/api";
import { Field, FormError } from "./Field";

export default function LoginForm({ onLogin }: { onLogin: (user: User) => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      onLogin(await api<User>("POST", "/login", { email, password }));
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  };

  return (
    <main className="flex min-h-screen items-center justify-center p-4">
      <form onSubmit={submit} className="flex w-full max-w-sm flex-col gap-4 rounded-xl border border-slate-800 bg-slate-900 p-6">
        <div>
          <h1 className="text-xl font-bold tracking-tight">ABACUS Committee Tasks</h1>
          <p className="mt-1 text-sm text-slate-400">Log in with your committee account.</p>
        </div>
        <Field label="Email">
          <input type="email" required autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} className="field" />
        </Field>
        <Field label="Password">
          <input type="password" required autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} className="field" />
        </Field>
        <FormError message={error} />
        <button disabled={busy} className="button button-primary">
          {busy ? "Logging in..." : "Log in"}
        </button>
      </form>
    </main>
  );
}
