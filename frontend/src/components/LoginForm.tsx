"use client";

import Image from "next/image";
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
    <main className="relative flex min-h-screen flex-col items-center justify-center overflow-hidden p-6">
      <Image src="/cloud.svg" alt="" width={400} height={247} unoptimized className="pointer-events-none absolute -right-[26rem] -bottom-[14%] w-[70rem] max-w-none opacity-[0.045]" />
      <Image src="/logo.svg" alt="ABACUS" width={260} height={214} unoptimized priority className="relative mb-8 w-56" />
      <form onSubmit={submit} className="relative flex w-full max-w-sm flex-col gap-4 rounded-3xl bg-white p-7 shadow-card">
        <h1 className="text-xl font-semibold tracking-tight">Log in with your committee account</h1>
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
